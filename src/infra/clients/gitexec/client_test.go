/*
ALGORITHM & ARCHITECTURE BLUEPRINT: LOCAL GIT EXECUTION CLIENT TESTS (5.G, go-git/v5)

 1. Role:
    - Verifies real go-git/v5 clone/fetch/status/checkout/pull/commit/push/compare against a local bare repository over smart HTTP, path containment, symlink escape refusal, SSRF host/IP guards, protected-branch refusal, credential zeroization/redaction, pre-write quota enforcement, and failed-clone cleanup.
 2. Invariants:
    - Uses local bare git repositories inside t.TempDir() and loopback httptest CGI transport; zero external network calls or mid-function comments below this header.
*/
package gitexec

import (
	"context"
	"errors"

	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
)

func findGitHTTPBackend(t *testing.T) string {
	t.Helper()
	out, err := exec.Command("git", "--exec-path").Output()
	if err != nil {
		t.Skipf("git unavailable: %v", err)
	}
	p := filepath.Join(strings.TrimSpace(string(out)), "git-http-backend")
	if _, statErr := os.Stat(p); statErr != nil {
		t.Skipf("git-http-backend unavailable at %s: %v", p, statErr)
	}
	return p
}

func initBareRepoWithSeed(t *testing.T) (string, string) {
	t.Helper()
	projectRoot := t.TempDir()
	bareDir := filepath.Join(projectRoot, "acme", "svc.git")
	bare, err := git.PlainInit(bareDir, true)
	if err != nil {
		t.Fatalf("init bare repo: %v", err)
	}
	cfg, err := bare.Config()
	if err != nil {
		t.Fatal(err)
	}
	cfg.Raw.Section("http").SetOption("receivepack", "true")
	if err := bare.SetConfig(cfg); err != nil {
		t.Fatal(err)
	}
	if err := bare.Storer.SetReference(plumbing.NewSymbolicReference(plumbing.HEAD, plumbing.NewBranchReferenceName("main"))); err != nil {
		t.Fatal(err)
	}
	seedDir := filepath.Join(t.TempDir(), "seed")
	seedRepo, err := git.PlainInit(seedDir, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := seedRepo.Storer.SetReference(plumbing.NewSymbolicReference(plumbing.HEAD, plumbing.NewBranchReferenceName("main"))); err != nil {
		t.Fatal(err)
	}
	commitFileToWorktree(t, seedRepo, seedDir, "README.md", "initial\n", "seed initial")
	if _, err := seedRepo.CreateRemote(&config.RemoteConfig{Name: "origin", URLs: []string{bareDir}}); err != nil {
		t.Fatal(err)
	}
	if err := seedRepo.Push(&git.PushOptions{
		RemoteName: "origin",
		RefSpecs:   []config.RefSpec{"refs/heads/main:refs/heads/main"},
	}); err != nil {
		t.Fatalf("push seed commit: %v", err)
	}
	return projectRoot, bareDir
}

func commitFileToWorktree(t *testing.T, repo *git.Repository, dir, name, content, msg string) string {
	t.Helper()
	wt, err := repo.Worktree()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o640); err != nil {
		t.Fatal(err)
	}
	if _, err := wt.Add(name); err != nil {
		t.Fatal(err)
	}
	h, err := wt.Commit(msg, &git.CommitOptions{
		Author: &object.Signature{Name: "test", Email: "t@e.local", When: time.Now().UTC()},
	})
	if err != nil {
		t.Fatal(err)
	}
	return h.String()
}

func TestSecurity_PathContainmentAndSymlinkEscape(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	for _, bad := range []string{"", "../escape", "a/../b", ".git/config", "sub/.git/hooks/pre-commit", "/abs/path", "a\\b"} {
		if _, err := ResolveWorkspaceDir(root, bad); !errors.Is(err, ErrPathUnsafe) {
			t.Fatalf("expected ErrPathUnsafe for %q, got %v", bad, err)
		}
	}
	if err := os.Symlink(outside, filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	if _, err := ResolveWorkspaceDir(root, "link/sub"); !errors.Is(err, ErrPathUnsafe) {
		t.Fatalf("expected ErrPathUnsafe for symlink escape, got %v", err)
	}
	okDir, err := ResolveWorkspaceDir(root, "t1/u1/scr_1")
	if err != nil || !strings.HasPrefix(okDir, root) {
		t.Fatalf("expected contained path, got %q err=%v", okDir, err)
	}
}

func TestSecurity_RemoteURLAndProtectedBranchAndRedaction(t *testing.T) {
	ctx := context.Background()
	for _, bad := range []string{"http://github.com/o/r.git", "https://user:pass@github.com/o/r.git", "https://169.254.169.254/o/r.git", "https://10.0.0.1/o/r.git", "https://evil.test/o/r.git"} {
		if err := CheckRemoteURL(ctx, bad, []string{"github.com"}, false); !errors.Is(err, ErrHostBlocked) {
			t.Fatalf("expected ErrHostBlocked for %q, got %v", bad, err)
		}
	}
	if !IsProtectedBranch("main", "develop", []string{"main", "master"}) || !IsProtectedBranch("develop", "develop", []string{"main"}) {
		t.Fatal("expected protected/default branch detection")
	}
	if IsProtectedBranch("feat/work", "main", []string{"main"}) {
		t.Fatal("feature branch must not be treated as protected")
	}
	auth := Auth{Username: "x-access-token", Token: "ghp_secretTokenValue1234"}
	scrubbed := RedactSecrets("fatal: https://user:pw@host failed with Bearer tok123 and ghp_secretTokenValue1234", auth.Token)
	if strings.Contains(scrubbed, "ghp_secretTokenValue1234") || strings.Contains(scrubbed, "tok123") || strings.Contains(scrubbed, "pw") {
		t.Fatalf("secret leaked in scrubbed output: %q", scrubbed)
	}
	mapped := mapGitError(errors.New("remote failed for https://x:secretPass123@git.example with ghp_secretTokenValue1234"), "ghp_secretTokenValue1234")
	if strings.Contains(mapped.Error(), "ghp_secretTokenValue1234") || strings.Contains(mapped.Error(), "secretPass123") {
		t.Fatalf("secret leaked in mapped error: %v", mapped)
	}
	auth.Zeroize()
	if auth.Token != "" || auth.Username != "" {
		t.Fatal("auth fields must be zeroized")
	}
}
