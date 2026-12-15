/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IMAGE BUILD CLIENT TESTS (SV-58, SV-40, I-147, SV-87)

 1. Role:
    - Table tests for tar extraction hardening, argv construction without a shell, digest parsing and a fuzz harness for the extractor.
 2. Invariants:
    - Written but not run in the authoring session; zero inline comments below this header.
*/
package imagebuild

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type tarEntry struct {
	name string
	typ  byte
	body string
	link string
	mode int64
}

func makeTarGz(t testing.TB, entries []tarEntry) *bytes.Reader {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, e := range entries {
		hdr := &tar.Header{Name: e.name, Typeflag: e.typ, Mode: e.mode, Linkname: e.link, Size: int64(len(e.body))}
		if e.typ != tar.TypeReg {
			hdr.Size = 0
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if e.typ == tar.TypeReg {
			_, _ = tw.Write([]byte(e.body))
		}
	}
	_ = tw.Close()
	_ = gz.Close()
	return bytes.NewReader(buf.Bytes())
}

func testLimits() ExtractLimits {
	return ExtractLimits{MaxTotalBytes: 64, MaxFiles: 4, MaxDepth: 4, MaxPathLen: 64, DirMode: 0o700, StripLeading: 1}
}

func TestExtractRejectsUnsafeEntriesSV_58(t *testing.T) {
	cases := map[string][]tarEntry{
		"traversal":     {{name: "top/../../evil", typ: tar.TypeReg, body: "x", mode: 0o644}},
		"absolute":      {{name: "/etc/passwd", typ: tar.TypeReg, body: "x", mode: 0o644}},
		"symlink":       {{name: "top/l", typ: tar.TypeSymlink, link: "/etc", mode: 0o777}},
		"hardlink":      {{name: "top/h", typ: tar.TypeLink, link: "top/a", mode: 0o644}},
		"device":        {{name: "top/dev", typ: tar.TypeChar, mode: 0o644}},
		"setuid":        {{name: "top/s", typ: tar.TypeReg, body: "x", mode: 0o4755}},
		"backslash":     {{name: "top\\x", typ: tar.TypeReg, body: "x", mode: 0o644}},
		"too deep":      {{name: "top/a/b/c/d/e/f", typ: tar.TypeReg, body: "x", mode: 0o644}},
		"path too long": {{name: "top/" + strings.Repeat("a", 80), typ: tar.TypeReg, body: "x", mode: 0o644}},
	}
	for name, entries := range cases {
		dir, err := ExtractTarGz(makeTarGz(t, entries), t.TempDir(), testLimits())
		if err == nil || !errors.Is(err, ErrUnsafeEntry) {
			t.Fatalf("%s: err = %v dir = %q", name, err, dir)
		}
	}
}

func TestExtractCapsFilesAndBytesSV_58(t *testing.T) {
	var many []tarEntry
	for _, n := range []string{"a", "b", "c", "d", "e"} {
		many = append(many, tarEntry{name: "top/" + n, typ: tar.TypeReg, body: "x", mode: 0o644})
	}
	if _, err := ExtractTarGz(makeTarGz(t, many), t.TempDir(), testLimits()); !errors.Is(err, ErrLimitReached) {
		t.Fatalf("file cap: %v", err)
	}
	big := []tarEntry{{name: "top/big", typ: tar.TypeReg, body: strings.Repeat("x", 65), mode: 0o644}}
	if _, err := ExtractTarGz(makeTarGz(t, big), t.TempDir(), testLimits()); !errors.Is(err, ErrLimitReached) {
		t.Fatalf("byte cap: %v", err)
	}
}

func TestExtractFailureRemovesTempDirTS_31(t *testing.T) {
	parent := t.TempDir()
	_, err := ExtractTarGz(makeTarGz(t, []tarEntry{{name: "top/s", typ: tar.TypeSymlink, link: "/etc", mode: 0o777}}), parent, testLimits())
	if err == nil {
		t.Fatal("expected failure")
	}
	left, _ := os.ReadDir(parent)
	if len(left) != 0 {
		t.Fatalf("temp dir left behind: %v", left)
	}
}

func TestExtractStripsLeadingDirectory(t *testing.T) {
	dir, err := ExtractTarGz(makeTarGz(t, []tarEntry{
		{name: "owner-repo-sha/", typ: tar.TypeDir, mode: 0o755},
		{name: "owner-repo-sha/app/Dockerfile", typ: tar.TypeReg, body: "FROM scratch", mode: 0o644},
	}), t.TempDir(), testLimits())
	if err != nil {
		t.Fatal(err)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "app", "Dockerfile")); statErr != nil {
		t.Fatalf("missing stripped file: %v", statErr)
	}
}

func FuzzExtractTarGzSV_87(f *testing.F) {
	f.Add([]byte("not a tarball"))
	f.Fuzz(func(t *testing.T, data []byte) {
		dir, err := ExtractTarGz(bytes.NewReader(data), t.TempDir(), testLimits())
		if err == nil {
			_ = os.RemoveAll(dir)
		}
	})
}

func TestBuildArgsUseArgvWithoutShellSV_40(t *testing.T) {
	work := t.TempDir()
	if err := os.MkdirAll(filepath.Join(work, "svc"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(work, "svc", "Dockerfile"), []byte("FROM scratch"), 0o600); err != nil {
		t.Fatal(err)
	}
	args, err := BuildArgs(BuildSpec{WorkDir: work, ContextDir: "svc", Dockerfile: "svc/Dockerfile", Target: "prod", Tag: "reg/app:drun_1"})
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(args, " ")
	if args[0] != "build" || !strings.Contains(joined, "--target prod") || !strings.Contains(joined, "--pull=false") || strings.Contains(joined, "--build-arg") {
		t.Fatalf("args = %v", args)
	}
}

func TestBuildArgsRejectInjectionSV_40(t *testing.T) {
	work := t.TempDir()
	bad := []BuildSpec{
		{WorkDir: work, ContextDir: ".", Dockerfile: "-f", Tag: "reg/app:t"},
		{WorkDir: work, ContextDir: "../x", Dockerfile: "Dockerfile", Tag: "reg/app:t"},
		{WorkDir: work, ContextDir: ".", Dockerfile: "Dockerfile", Tag: "--rm"},
		{WorkDir: work, ContextDir: ".", Dockerfile: "Dockerfile", Tag: "reg/app:t", Target: "--output=x"},
	}
	for i, spec := range bad {
		if _, err := BuildArgs(spec); err == nil {
			t.Fatalf("case %d accepted", i)
		}
	}
}

func TestBuildArgsRejectSymlinkEscapeSV_58(t *testing.T) {
	work := t.TempDir()
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(work, "ctx")); err != nil {
		t.Skip("symlink unsupported")
	}
	if _, err := BuildArgs(BuildSpec{WorkDir: work, ContextDir: "ctx", Dockerfile: "ctx", Tag: "reg/app:t"}); err == nil {
		t.Fatal("symlink escape accepted")
	}
}

func TestParseDigestSV_12(t *testing.T) {
	good := "sha256:" + strings.Repeat("a", 64)
	if d, err := ParseDigest(good + "\n"); err != nil || d != good {
		t.Fatalf("good digest: %q %v", d, err)
	}
	for _, bad := range []string{"", "latest", "sha256:abc", "sha256:" + strings.Repeat("G", 64)} {
		if _, err := ParseDigest(bad); !errors.Is(err, ErrBadDigest) {
			t.Fatalf("%q accepted", bad)
		}
	}
}

func TestRedactMasksSecretsOB_80(t *testing.T) {
	if out := redact("step ok token=abc123 done"); strings.Contains(out, "abc123") {
		t.Fatalf("not redacted: %s", out)
	}
}
