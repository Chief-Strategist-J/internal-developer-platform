/*
ALGORITHM & ARCHITECTURE BLUEPRINT: GITHUB WORKFLOW LOG DOWNLOAD & ZIP-BOMB GUARD (I-146, I-147)

 1. Role:
    - Safely fetches workflow run zip archives and job logs, handling GitHub 302 redirects without leaking credentials and enforcing strict zip bounds.
 2. Invariants:
    - Redirect targets must pass CDN/blob host allowlists and SSRF IP blocking; secondary fetches strip Authorization, Cookie, and X-API-Key headers.
    - Zip archives enforce entry count, single-entry bytes, compression ratio, total uncompressed bytes, and path-traversal guards. Zero inline comments below this header.
*/
package github

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"path/filepath"
	"strings"

	"internal-developer-platform/src/infra/observability/instrument"
)

const (
	maxZipCompressionRatio = 100
	spanLogDownload        = "github.logs.download"
)

func (c *Client) GetWorkflowRunLogs(ctx context.Context, opts RequestOptions, repo RepoRef, runID string) (LogArchiveResult, error) {
	path := "/repos/" + url.PathEscape(repo.Owner) + "/" + url.PathEscape(repo.Name) + "/actions/runs/" + url.PathEscape(runID) + "/logs"
	raw, err := c.downloadWithSafeRedirect(ctx, opts, path, c.cfg.LogDownload.MaxArchiveBytes)
	if err != nil {
		return LogArchiveResult{}, err
	}
	return parseLogZip(raw, c.cfg.LogDownload)
}

func (c *Client) GetWorkflowJobLogs(ctx context.Context, opts RequestOptions, repo RepoRef, jobID string) (string, error) {
	path := "/repos/" + url.PathEscape(repo.Owner) + "/" + url.PathEscape(repo.Name) + "/actions/jobs/" + url.PathEscape(jobID) + "/logs"
	raw, err := c.downloadWithSafeRedirect(ctx, opts, path, c.cfg.LogDownload.MaxLogBytes)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

func (c *Client) downloadWithSafeRedirect(ctx context.Context, opts RequestOptions, path string, maxBytes int) ([]byte, error) {
	return instrument.SpanResult(ctx, spanLogDownload, func(ctx context.Context) ([]byte, error) {
		return c.followLogRedirect(ctx, opts, path, maxBytes)
	})
}

func (c *Client) followLogRedirect(ctx context.Context, opts RequestOptions, path string, maxBytes int) ([]byte, error) {
	rep, err := c.doProbeRaw(ctx, rawCall{opts: opts, method: http.MethodGet, path: path, maxBytes: maxBytes})
	if err != nil {
		return nil, err
	}
	if !isRedirectStatus(rep.status) {
		return rep.body, nil
	}
	loc := strings.TrimSpace(rep.header.Get("Location"))
	if err := c.validateDownloadURL(loc, opts.AllowedHosts); err != nil {
		return nil, err
	}
	unauthOpts := RequestOptions{TenantID: opts.TenantID, CAPEM: opts.CAPEM}
	dl, err := c.doRaw(ctx, rawCall{opts: unauthOpts, method: http.MethodGet, rawFullURL: loc, maxBytes: maxBytes, unauth: true})
	if err != nil {
		return nil, err
	}
	return dl.body, nil
}

func isRedirectStatus(status int) bool {
	return status == http.StatusMovedPermanently || status == http.StatusFound || status == http.StatusTemporaryRedirect || status == http.StatusPermanentRedirect
}

func (c *Client) validateDownloadURL(raw string, tenantAllowed []string) error {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Host == "" || parsed.User != nil || parsed.Fragment != "" {
		return &APIError{StatusCode: http.StatusForbidden, Kind: ErrKindHostBlocked}
	}
	if parsed.Scheme != "https" && !(parsed.Scheme == "http" && c.cfg.AllowInsecureLoopback) {
		return &APIError{StatusCode: http.StatusForbidden, Kind: ErrKindHostBlocked}
	}
	if !matchAllowedDownloadHost(parsed.Hostname(), c.cfg.LogDownload.AllowedHosts, tenantAllowed) {
		return &APIError{StatusCode: http.StatusForbidden, Kind: ErrKindHostBlocked}
	}
	if addr, perr := netip.ParseAddr(parsed.Hostname()); perr == nil && isBlockedAddr(addr, c.cfg.AllowInsecureLoopback) {
		return &APIError{StatusCode: http.StatusForbidden, Kind: ErrKindHostBlocked}
	}
	return nil
}

func matchAllowedDownloadHost(host string, cdnAllowed, tenantAllowed []string) bool {
	lower := strings.ToLower(strings.TrimSpace(host))
	for _, entry := range cdnAllowed {
		e := strings.ToLower(strings.TrimSpace(entry))
		if e != "" && (lower == e || (strings.HasPrefix(e, ".") && strings.HasSuffix(lower, e))) {
			return true
		}
	}
	for _, entry := range tenantAllowed {
		if strings.EqualFold(strings.TrimSpace(entry), host) {
			return true
		}
	}
	return false
}

func parseLogZip(raw []byte, lc LogDownloadConfig) (LogArchiveResult, error) {
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return LogArchiveResult{}, &APIError{StatusCode: http.StatusBadGateway, Kind: ErrKindInvalid}
	}
	if len(zr.File) > lc.MaxArchiveEntries {
		return LogArchiveResult{}, &APIError{StatusCode: http.StatusBadGateway, Kind: ErrKindTooLarge}
	}
	return extractZipEntries(zr.File, lc)
}

func extractZipEntries(files []*zip.File, lc LogDownloadConfig) (LogArchiveResult, error) {
	out := LogArchiveResult{Entries: make([]LogEntry, 0, len(files))}
	var declaredTotal, actualTotal uint64
	for _, f := range files {
		if err := validateZipEntry(f, lc, &declaredTotal); err != nil {
			return LogArchiveResult{}, err
		}
		if f.FileInfo().IsDir() {
			continue
		}
		capBytes := min(lc.MaxLogBytes, int(uint64(lc.MaxUncompressedBytes)-actualTotal))
		text, err := readZipEntry(f, capBytes)
		if err != nil {
			return LogArchiveResult{}, err
		}
		actualTotal += uint64(len(text))
		out.Entries = append(out.Entries, LogEntry{Name: f.Name, Content: text})
	}
	return out, nil
}

func validateZipEntry(f *zip.File, lc LogDownloadConfig, total *uint64) error {
	if isUnsafeZipPath(f.Name) {
		return &APIError{StatusCode: http.StatusBadGateway, Kind: ErrKindInvalid}
	}
	if f.FileInfo().IsDir() {
		return nil
	}
	if f.UncompressedSize64 > uint64(lc.MaxLogBytes) {
		return &APIError{StatusCode: http.StatusBadGateway, Kind: ErrKindTooLarge}
	}
	if f.CompressedSize64 > 0 && f.UncompressedSize64/f.CompressedSize64 > maxZipCompressionRatio {
		return &APIError{StatusCode: http.StatusBadGateway, Kind: ErrKindTooLarge}
	}
	*total += f.UncompressedSize64
	if *total > uint64(lc.MaxUncompressedBytes) {
		return &APIError{StatusCode: http.StatusBadGateway, Kind: ErrKindTooLarge}
	}
	return nil
}

func isUnsafeZipPath(name string) bool {
	return name == "" || strings.HasPrefix(name, "/") || strings.Contains(name, "..") || strings.Contains(name, "\\") || filepath.IsAbs(name)
}

func readZipEntry(f *zip.File, maxEntry int) (string, error) {
	rc, err := f.Open()
	if err != nil {
		return "", &APIError{StatusCode: http.StatusBadGateway, Kind: ErrKindUnavailable}
	}
	defer rc.Close()
	data, err := io.ReadAll(io.LimitReader(rc, int64(maxEntry)+1))
	if err != nil {
		return "", &APIError{StatusCode: http.StatusBadGateway, Kind: ErrKindUnavailable}
	}
	if len(data) > maxEntry {
		return "", &APIError{StatusCode: http.StatusBadGateway, Kind: ErrKindTooLarge}
	}
	return string(data), nil
}
