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
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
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

func startBareGitHTTPServer(t *testing.T, projectRoot string) string {
	t.Helper()
	backend := findGitHTTPBackend(t)
	handler := &cgi.Handler{
		Path: backend,
		Env: []string{
			"GIT_PROJECT_ROOT=" + projectRoot,
			"GIT_HTTP_EXPORT_ALL=1",
		},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handler.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv.URL + "/acme/svc.git"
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

func TestClient_CloneFetchPullCheckoutCommitPushCompareAgainstBareRepo(t *testing.T) {
	projectRoot, bareDir := initBareRepoWithSeed(t)
	remoteURL := startBareGitHTTPServer(t, projectRoot)
	root := t.TempDir()
	client := NewClient(Config{
		WorkspaceRoot: root, MaxWorkspaceBytes: 10 << 20, Timeout: 15 * time.Second, MaxLogBytes: 65536, AllowInsecureLoopback: true,
	})
	repoRef := RepoRef{
		TenantID: "tenant-a", UserID: "user-1", RepositoryID: "scr_1",
		WorkspaceRelPath: "tenant-a/user-1/scr_1", RemoteURL: remoteURL, AllowedHosts: []string{"127.0.0.1"},
	}
	ctx := context.Background()
	cloned, err := client.Clone(ctx, OperationRequest{
		Repo: repoRef, Auth: Auth{Username: "x-access-token", Token: "ghp_secretCloneToken999"}, Branch: "main",
	})
	if err != nil || cloned.Branch != "main" || cloned.CommitSHA == "" {
		t.Fatalf("clone failed: %+v err=%v", cloned, err)
	}
	peerDir := filepath.Join(t.TempDir(), "peer")
	peerRepo, err := git.PlainClone(peerDir, false, &git.CloneOptions{URL: bareDir, ReferenceName: plumbing.NewBranchReferenceName("main")})
	if err != nil {
		t.Fatal(err)
	}
	upstreamSHA := commitFileToWorktree(t, peerRepo, peerDir, "CHANGELOG.md", "v2\n", "upstream update")
	if err := peerRepo.Push(&git.PushOptions{RemoteName: "origin", RefSpecs: []config.RefSpec{"refs/heads/main:refs/heads/main"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Fetch(ctx, OperationRequest{Repo: repoRef}); err != nil {
		t.Fatalf("fetch failed: %v", err)
	}
	pulled, err := client.Pull(ctx, OperationRequest{Repo: repoRef, Branch: "main"})
	if err != nil || pulled.CommitSHA != upstreamSHA {
		t.Fatalf("pull expected %s, got %+v err=%v", upstreamSHA, pulled, err)
	}
	if _, err := client.Commit(ctx, OperationRequest{
		Repo: repoRef, ProtectedBranches: []string{"main", "master"}, DefaultBranch: "main",
		Files: []FileWrite{{Path: "blocked.txt", Content: "no"}}, Message: "blocked",
	}); !errors.Is(err, ErrProtectedBranch) {
		t.Fatalf("expected ErrProtectedBranch on Commit to main, got %v", err)
	}
	if _, err := client.Push(ctx, OperationRequest{
		Repo: repoRef, ProtectedBranches: []string{"main", "master"}, DefaultBranch: "main", Branch: "main",
	}); !errors.Is(err, ErrProtectedBranch) {
		t.Fatalf("expected ErrProtectedBranch on Push to main, got %v", err)
	}
	if _, err := client.Checkout(ctx, OperationRequest{Repo: repoRef, Branch: "feat/local-git-flow", CreateBranch: true}); err != nil {
		t.Fatalf("checkout failed: %v", err)
	}
	if _, err := client.Commit(ctx, OperationRequest{
		Repo: repoRef, ProtectedBranches: []string{"main", "master"}, DefaultBranch: "main",
		Files: []FileWrite{{Path: "../evil.txt", Content: "no"}}, Message: "bad path",
	}); !errors.Is(err, ErrPathUnsafe) {
		t.Fatalf("expected ErrPathUnsafe on ../ path, got %v", err)
	}
	committed, err := client.Commit(ctx, OperationRequest{
		Repo: repoRef, ProtectedBranches: []string{"main", "master"}, DefaultBranch: "main",
		Files: []FileWrite{{Path: "app/service.txt", Content: "hello\n"}}, Message: "add service.txt",
	})
	if err != nil || committed.Branch != "feat/local-git-flow" || committed.CommitSHA == "" {
		t.Fatalf("commit failed: %+v err=%v", committed, err)
	}
	pushed, err := client.Push(ctx, OperationRequest{
		Repo: repoRef, ProtectedBranches: []string{"main", "master"}, DefaultBranch: "main", Branch: "feat/local-git-flow",
	})
	if err != nil || pushed.CommitSHA != committed.CommitSHA {
		t.Fatalf("push failed: %+v err=%v", pushed, err)
	}
	bareOpened, err := git.PlainOpen(bareDir)
	if err != nil {
		t.Fatal(err)
	}
	ref, err := bareOpened.Reference(plumbing.NewBranchReferenceName("feat/local-git-flow"), true)
	if err != nil || ref.Hash().String() != committed.CommitSHA {
		t.Fatalf("bare repo missing pushed branch commit %s: ref=%v err=%v", committed.CommitSHA, ref, err)
	}
	st, err := client.Status(ctx, OperationRequest{Repo: repoRef})
	if err != nil || !st.Clean || st.Branch != "feat/local-git-flow" {
		t.Fatalf("status unexpected: %+v err=%v", st, err)
	}
	cmp, err := client.Compare(ctx, OperationRequest{Repo: repoRef, BaseBranch: "main", HeadBranch: "feat/local-git-flow"})
	if err != nil || cmp.Compare.FilesChanged != 1 || !strings.Contains(cmp.Compare.Patch, "app/service.txt") {
		t.Fatalf("compare unexpected: %+v err=%v", cmp, err)
	}
}

func TestClient_QuotaEnforcementAndFailedCloneCleanup(t *testing.T) {
	projectRoot, _ := initBareRepoWithSeed(t)
	remoteURL := startBareGitHTTPServer(t, projectRoot)
	root := t.TempDir()
	client := NewClient(Config{
		WorkspaceRoot: root, MaxWorkspaceBytes: 8192, Timeout: 5 * time.Second, MaxLogBytes: 4096, AllowInsecureLoopback: true,
	})
	badRepo := RepoRef{
		TenantID: "tenant-a", UserID: "user-1", RepositoryID: "scr_missing",
		WorkspaceRelPath: "tenant-a/user-1/scr_missing", RemoteURL: remoteURL + "-missing", AllowedHosts: []string{"127.0.0.1"},
	}
	if _, err := client.Clone(context.Background(), OperationRequest{Repo: badRepo}); err == nil {
		t.Fatal("expected clone error for missing repo")
	}
	if _, statErr := os.Stat(filepath.Join(root, badRepo.WorkspaceRelPath)); !os.IsNotExist(statErr) {
		t.Fatalf("expected failed clone directory cleaned up, statErr=%v", statErr)
	}
	rel := "tenant-a/user-1/scr_quota"
	dir := filepath.Join(root, rel)
	repo, err := git.PlainInit(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	commitFileToWorktree(t, repo, dir, "README.md", "ok\n", "init")
	wtRepo := RepoRef{TenantID: "tenant-a", UserID: "user-1", RepositoryID: "scr_quota", WorkspaceRelPath: rel}
	if _, err := client.Checkout(context.Background(), OperationRequest{Repo: wtRepo, Branch: "feat/q", CreateBranch: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Commit(context.Background(), OperationRequest{
		Repo: wtRepo, ProtectedBranches: []string{"main", "master"}, DefaultBranch: "main",
		Files: []FileWrite{{Path: "big.txt", Content: strings.Repeat("X", 16384)}}, Message: "too big",
	}); !errors.Is(err, ErrQuotaExceeded) {
		t.Fatalf("expected ErrQuotaExceeded before write, got %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "big.txt")); !os.IsNotExist(statErr) {
		t.Fatalf("expected big.txt never written on quota error, statErr=%v", statErr)
	}
}
