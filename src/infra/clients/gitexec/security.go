/*
ALGORITHM & ARCHITECTURE BLUEPRINT: LOCAL GIT SECURITY & CONTAINMENT GUARDS (5.G, SEC-SSRF, I-147)

 1. Role:
    - Enforces path containment without symlink escape, SSRF remote URL validation, protected-branch write refusal, workspace byte quotas, and secret scrubbing.
 2. Invariants:
    - Rejects .., .git/, backslashes, NUL bytes, and symlinks pointing outside WorkspaceRoot before filesystem mutation. Zero inline comments below this header.
*/
package gitexec

import (
	"context"
	"fmt"
	"io/fs"
	"net"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

var (
	ghPatPattern   = regexp.MustCompile(`\b(?:ghp|gho|ghs|ghr|github_pat)_[A-Za-z0-9_]{6,}\b`)
	bearerPattern  = regexp.MustCompile(`(?i)\bBearer\s+[A-Za-z0-9._~+/-]+=*`)
	basicPattern   = regexp.MustCompile(`(?i)\bBasic\s+[A-Za-z0-9+/=]+`)
	pemPattern     = regexp.MustCompile(`(?s)-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----.*?-----END [A-Z0-9 ]*PRIVATE KEY-----`)
	urlAuthPattern = regexp.MustCompile(`https?://[^/\s:@]+:[^/\s@]+@`)
	cgnatPrefix    = netip.MustParsePrefix("100.64.0.0/10")
)

func ValidateRelativePath(rel string, allowGit bool) (string, error) {
	trimmed := strings.TrimSpace(rel)
	if trimmed == "" || strings.ContainsRune(trimmed, 0) || strings.Contains(trimmed, "\\") {
		return "", ErrPathUnsafe
	}
	if strings.HasPrefix(trimmed, "/") || filepath.IsAbs(trimmed) {
		return "", ErrPathUnsafe
	}
	parts := strings.Split(trimmed, "/")
	for _, part := range parts {
		if part == "" || part == "." || part == ".." || (!allowGit && part == ".git") {
			return "", ErrPathUnsafe
		}
	}
	cleaned := filepath.Clean(filepath.FromSlash(trimmed))
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, ".."+string(filepath.Separator)) {
		return "", ErrPathUnsafe
	}
	return cleaned, nil
}

func ResolveWorkspaceDir(root, rel string) (string, error) {
	if strings.TrimSpace(root) == "" {
		return "", ErrInvalid
	}
	cleanRel, err := ValidateRelativePath(rel, false)
	if err != nil {
		return "", err
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return "", ErrPathUnsafe
	}
	if resolvedRoot, sErr := filepath.EvalSymlinks(absRoot); sErr == nil {
		absRoot = resolvedRoot
	}
	target := filepath.Join(absRoot, cleanRel)
	if err := ensureContained(absRoot, target); err != nil {
		return "", err
	}
	return target, nil
}

func ensureContained(absRoot, target string) error {
	rel, err := filepath.Rel(absRoot, target)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return ErrPathUnsafe
	}
	cur := absRoot
	for _, seg := range strings.Split(rel, string(filepath.Separator)) {
		cur = filepath.Join(cur, seg)
		info, lErr := os.Lstat(cur)
		if lErr != nil {
			if os.IsNotExist(lErr) {
				continue
			}
			return ErrPathUnsafe
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return ErrPathUnsafe
		}
	}
	return nil
}

func CheckRemoteURL(ctx context.Context, rawURL string, allowedHosts []string, allowLoopback bool) error {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return ErrHostBlocked
	}
	if parsed.Scheme != "https" && !(parsed.Scheme == "http" && allowLoopback) {
		return ErrHostBlocked
	}
	host := strings.ToLower(parsed.Hostname())
	if !hostAllowed(host, allowedHosts) {
		return ErrHostBlocked
	}
	return checkHostIPs(ctx, host, allowLoopback)
}

func hostAllowed(host string, allowed []string) bool {
	for _, entry := range allowed {
		e := strings.ToLower(strings.TrimSpace(entry))
		if e != "" && (host == e || (strings.HasPrefix(e, ".") && strings.HasSuffix(host, e))) {
			return true
		}
	}
	return false
}

func checkHostIPs(ctx context.Context, host string, allowLoopback bool) error {
	if addr, err := netip.ParseAddr(host); err == nil {
		if isBlockedAddr(addr, allowLoopback) {
			return ErrHostBlocked
		}
		return nil
	}
	addrs, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil || len(addrs) == 0 {
		return ErrHostBlocked
	}
	for _, ip := range addrs {
		addr, ok := netip.AddrFromSlice(ip.IP)
		if !ok || isBlockedAddr(addr.Unmap(), allowLoopback) {
			return ErrHostBlocked
		}
	}
	return nil
}

func isBlockedAddr(addr netip.Addr, allowLoopback bool) bool {
	if !addr.IsValid() || addr.IsUnspecified() || addr.IsMulticast() || addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() {
		return true
	}
	if addr.IsLoopback() {
		return !allowLoopback
	}
	return addr.IsPrivate() || cgnatPrefix.Contains(addr)
}

func IsProtectedBranch(branch, defaultBranch string, protected []string) bool {
	trimmed := strings.TrimSpace(branch)
	if trimmed == "" {
		return true
	}
	if defaultBranch != "" && trimmed == defaultBranch {
		return true
	}
	return slices.Contains(protected, trimmed)
}

func CheckWorkspaceQuota(dir string, maxBytes int64) error {
	_, err := workspaceSize(dir, maxBytes)
	return err
}

func CheckWriteQuota(dir string, files []FileWrite, maxBytes int64) error {
	if maxBytes <= 0 {
		return nil
	}
	used, err := workspaceSize(dir, maxBytes)
	if err != nil {
		return err
	}
	var incoming int64
	for _, f := range files {
		incoming += int64(len(f.Content))
		if used+incoming > maxBytes {
			return ErrQuotaExceeded
		}
	}
	return nil
}

func workspaceSize(dir string, maxBytes int64) (int64, error) {
	if maxBytes <= 0 {
		return 0, nil
	}
	var total int64
	err := filepath.WalkDir(dir, func(_ string, d fs.DirEntry, wErr error) error {
		if wErr != nil || d.IsDir() {
			return wErr
		}
		info, iErr := d.Info()
		if iErr != nil {
			return iErr
		}
		total += info.Size()
		if total > maxBytes {
			return ErrQuotaExceeded
		}
		return nil
	})
	return total, err
}

func RedactSecrets(raw string, secrets ...string) string {
	out := pemPattern.ReplaceAllString(raw, redactedMarker)
	out = ghPatPattern.ReplaceAllString(out, redactedMarker)
	out = bearerPattern.ReplaceAllString(out, "Bearer "+redactedMarker)
	out = basicPattern.ReplaceAllString(out, "Basic "+redactedMarker)
	out = urlAuthPattern.ReplaceAllString(out, "https://"+redactedMarker+"@")
	for _, s := range secrets {
		if len(s) >= 4 {
			out = strings.ReplaceAll(out, s, redactedMarker)
		}
	}
	return out
}

func BoundLogs(entries []LogEntry, maxBytes int, secrets ...string) []LogEntry {
	if maxBytes <= 0 {
		maxBytes = 1048576
	}
	used := 0
	out := make([]LogEntry, 0, len(entries))
	for _, e := range entries {
		clean := RedactSecrets(e.Chunk, secrets...)
		if used+len(clean) > maxBytes {
			rem := max(0, maxBytes-used)
			clean = clean[:rem] + fmt.Sprintf("\n[truncated at %d bytes]", maxBytes)
			out = append(out, LogEntry{Stream: e.Stream, Chunk: clean})
			break
		}
		used += len(clean)
		out = append(out, LogEntry{Stream: e.Stream, Chunk: clean})
	}
	return out
}
