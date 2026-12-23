/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL LOCAL GIT, 9-EVENT WEBHOOK & DLQ HARDENING TESTS (5.G, I-53, H-78)

 1. Role:
    - Verifies all 10 /local/* REST endpoints, RBAC ActionRead vs ActionExecute, Idempotency-Key enforcement, LocalGitWorkerLifecycle with real go-git/v5 + secret-scrubbed execution_logs, stale RUNNING job recovery, all 9 GitHub webhook events, I-53 stale push rejection, 5-attempt DLQ + replay, cross-tenant/user/workspace isolation, and failed-action audit trail completeness.
 2. Invariants:
    - Uses the Postgres adapter + local bare git repo + loopback httptest servers; zero external network calls or mid-function comments below this header.
*/
package tests

import (
	"encoding/json"

	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"

	"strings"

	"testing"
	"time"

	"github.com/go-git/go-git/v5"
	gitconfig "github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
)

func findLocalGitHTTPBackend(t *testing.T) string {
	t.Helper()
	out, err := exec.Command("git", "--exec-path").Output()
	if err != nil {
		t.Skipf("git unavailable: %v", err)
	}
	p := filepath.Join(strings.TrimSpace(string(out)), "git-http-backend")
	if _, statErr := os.Stat(p); statErr != nil {
		t.Skipf("git-http-backend unavailable: %v", statErr)
	}
	return p
}

func initLocalBareRepo(t *testing.T) (string, string, string) {
	t.Helper()
	projectRoot := t.TempDir()
	bareDir := filepath.Join(projectRoot, "acme", "svc.git")
	bare, err := git.PlainInit(bareDir, true)
	if err != nil {
		t.Fatal(err)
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
	wt, err := seedRepo.Worktree()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(seedDir, "README.md"), []byte("hello\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	if _, err := wt.Add("README.md"); err != nil {
		t.Fatal(err)
	}
	h, err := wt.Commit("initial", &git.CommitOptions{Author: &object.Signature{Name: "alice", Email: "alice@example.com", When: time.Now().UTC()}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := seedRepo.CreateRemote(&gitconfig.RemoteConfig{Name: "origin", URLs: []string{bareDir}}); err != nil {
		t.Fatal(err)
	}
	if err := seedRepo.Push(&git.PushOptions{RemoteName: "origin", RefSpecs: []gitconfig.RefSpec{"refs/heads/main:refs/heads/main"}}); err != nil {
		t.Fatal(err)
	}
	return projectRoot, bareDir, h.String()
}

func decodeJobID(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var env struct {
		Data contracts.LocalGitJobView `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode job envelope: %v body=%s", err, rec.Body.String())
	}
	return env.Data.JobID
}
