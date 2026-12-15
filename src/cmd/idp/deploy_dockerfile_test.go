package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFiles(t *testing.T, root string, names ...string) {
	t.Helper()
	for _, n := range names {
		full := filepath.Join(root, n)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("FROM alpine\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestResolveDockerfileSelection(t *testing.T) {
	single := t.TempDir()
	writeFiles(t, single, "svc/Dockerfile.prod", "node_modules/x/Dockerfile", "vendor/y/Dockerfile")
	multi := t.TempDir()
	writeFiles(t, multi, "a/Dockerfile", "b/app.Dockerfile")
	root := t.TempDir()
	writeFiles(t, root, "Dockerfile", "b/Dockerfile")
	cases := []struct {
		name, dir, explicit, want, errPart string
	}{
		{"one nested skips vendor dirs", single, "", "svc/Dockerfile.prod", ""},
		{"several fail with list", multi, "", "", "a/Dockerfile"},
		{"root keeps today's behaviour", root, "", "Dockerfile", ""},
		{"explicit wins", multi, "b/app.Dockerfile", "b/app.Dockerfile", ""},
		{"explicit missing", multi, "nope/Dockerfile", "", "does not exist"},
		{"explicit escaping the directory", multi, "../a/Dockerfile", "", "relative path"},
		{"explicit absolute", multi, "/etc/Dockerfile", "", "relative path"},
		{"none found", t.TempDir(), "", "", ""},
	}
	for _, c := range cases {
		got, err := resolveDockerfile(c.dir, c.explicit)
		if (err == nil) != (c.errPart == "") || (err != nil && !strings.Contains(err.Error(), c.errPart)) {
			t.Errorf("%s: err = %v, want containing %q", c.name, err, c.errPart)
		}
		if got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestValidateBuildMode(t *testing.T) {
	if err := validateBuildMode(buildModeLocal); err != nil {
		t.Fatal(err)
	}
	if err := validateBuildMode(buildModeCI); err == nil || !strings.Contains(err.Error(), "premium") {
		t.Errorf("ci err = %v, want premium message", err)
	}
	if err := validateBuildMode("x"); err == nil {
		t.Error("unknown mode accepted")
	}
}

func TestDockerBuildArgsPassDockerfile(t *testing.T) {
	got := strings.Join(dockerBuildArgs("img:latest", "svc/Dockerfile.prod", "/abs"), " ")
	if got != "build -t img:latest -f /abs/svc/Dockerfile.prod /abs" {
		t.Errorf("args = %q", got)
	}
	if got := strings.Join(dockerBuildArgs("img:latest", "", "/abs"), " "); got != "build -t img:latest /abs" {
		t.Errorf("args = %q", got)
	}
}

func TestRepoRootRelativePinsDockerfileMeaning(t *testing.T) {
	cases := []struct{ prefix, dockerfile, want string }{
		{"services/api/", "Dockerfile", "services/api/Dockerfile"},
		{"services/api/", "build/Dockerfile.prod", "services/api/build/Dockerfile.prod"},
		{"", "Dockerfile", "Dockerfile"},
		{"services/api/", "", ""},
	}
	for _, c := range cases {
		if got := repoRootRelative(c.prefix, c.dockerfile); got != c.want {
			t.Errorf("repoRootRelative(%q, %q) = %q, want %q", c.prefix, c.dockerfile, got, c.want)
		}
	}
}

func TestFindDockerfilesBoundsAndIgnores(t *testing.T) {
	root := t.TempDir()
	deep := strings.Repeat("d/", maxDockerfileScanDepth+2)
	writeFiles(t, root, "a/b/c/Dockerfile", "dist/x/Dockerfile", ".terraform/m/Dockerfile", deep+"Dockerfile")
	if err := os.Symlink(root, filepath.Join(root, "a", "loop")); err != nil {
		t.Skip("symlinks unavailable")
	}
	found, err := findDockerfiles(root)
	if err != nil || len(found) != 1 || found[0] != "a/b/c/Dockerfile" {
		t.Fatalf("found = %v err = %v", found, err)
	}
}
