/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SAFE TAR.GZ EXTRACTION (SV-58, I-147, SV-87)

 1. Role:
    - Extracts an untrusted GitHub tarball into a fresh private temp directory under hard limits.
 2. Invariants:
    - Rejects absolute paths, parent segments, links, device nodes, setuid/setgid bits, over-long or over-deep paths.
    - Caps entry count and total uncompressed bytes (archive-bomb guard). Zero inline comments below this header.
*/
package imagebuild

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

const setIDBits = 0o6000

type extractState struct {
	root  *os.Root
	limit ExtractLimits
	bytes int64
	files int
}

func ExtractTarGz(src io.Reader, parentDir string, limits ExtractLimits) (string, error) {
	dir, err := os.MkdirTemp(parentDir, "idp-src-")
	if err != nil {
		return "", err
	}
	if err := extractInto(src, dir, limits); err != nil {
		_ = os.RemoveAll(dir)
		return "", err
	}
	return dir, nil
}

func extractInto(src io.Reader, dir string, limits ExtractLimits) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	gz, err := gzip.NewReader(src)
	if err != nil {
		return err
	}
	defer func() { _ = gz.Close() }()
	st := &extractState{root: root, limit: limits}
	tr := tar.NewReader(gz)
	for {
		hdr, nextErr := tr.Next()
		if errors.Is(nextErr, io.EOF) {
			return nil
		}
		if nextErr != nil {
			return nextErr
		}
		if err := st.entry(hdr, tr); err != nil {
			return err
		}
	}
}

func (s *extractState) entry(hdr *tar.Header, tr io.Reader) error {
	name, ok := s.cleanName(hdr.Name)
	if !ok {
		return ErrUnsafeEntry
	}
	if name == "" {
		return nil
	}
	s.files++
	if s.files > s.limit.MaxFiles {
		return ErrLimitReached
	}
	if hdr.Mode&setIDBits != 0 {
		return ErrUnsafeEntry
	}
	switch hdr.Typeflag {
	case tar.TypeDir:
		return s.root.MkdirAll(name, os.FileMode(s.limit.DirMode))
	case tar.TypeReg:
		return s.writeFile(name, tr)
	case tar.TypeXGlobalHeader, tar.TypeXHeader:
		return nil
	}
	return ErrUnsafeEntry
}

func (s *extractState) cleanName(raw string) (string, bool) {
	if raw == "" || len(raw) > s.limit.MaxPathLen || strings.HasPrefix(raw, pathSeparator) || strings.ContainsAny(raw, "\\\x00") {
		return "", false
	}
	cleaned := path.Clean(raw)
	if cleaned == "." {
		return "", true
	}
	parts := strings.Split(cleaned, pathSeparator)
	if len(parts) > s.limit.MaxDepth {
		return "", false
	}
	for _, p := range parts {
		if p == parentSegment {
			return "", false
		}
	}
	if len(parts) <= s.limit.StripLeading {
		return "", true
	}
	return path.Join(parts[s.limit.StripLeading:]...), true
}

func (s *extractState) writeFile(name string, tr io.Reader) error {
	if err := s.root.MkdirAll(filepath.Dir(name), os.FileMode(s.limit.DirMode)); err != nil {
		return err
	}
	f, err := s.root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, os.FileMode(s.limit.DirMode)&0o600)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	remaining := s.limit.MaxTotalBytes - s.bytes
	n, err := io.Copy(f, io.LimitReader(tr, remaining+1))
	s.bytes += n
	if err != nil {
		return err
	}
	if n > remaining {
		return ErrLimitReached
	}
	return nil
}
