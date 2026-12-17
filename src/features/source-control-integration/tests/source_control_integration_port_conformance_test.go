/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL PORT CONFORMANCE TESTS (V.3, I-43, I-91)

 1. Role:
    - Verifies Postgres adapter persistence conformance and GitHubAdapter / RegistryAdapter HTTP wire conformance over httptest.
 2. Invariants:
    - All outbound calls target an ephemeral httptest.Server; zero external network access. Zero inline comments below this header.
*/
package tests

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
	"internal-developer-platform/src/features/source-control-integration/internal/infrastructure/adapters"
	githubclient "internal-developer-platform/src/infra/clients/github"
)

type memSecretStore struct {
	mu   sync.Mutex
	data map[string]string
}

func newMemSecretStore() *memSecretStore {
	return &memSecretStore{data: map[string]string{}}
}

func (m *memSecretStore) Resolve(_ context.Context, tenantID, ref string) (contracts.Credential, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	v, ok := m.data[tenantID+"|"+ref]
	if !ok {
		return contracts.Credential{}, contracts.ErrSecretUnresolved
	}
	return contracts.NewCredential(v), nil
}

func (m *memSecretStore) Store(_ context.Context, tenantID, name string, val contracts.Credential) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	ref := "sec_" + name
	m.data[tenantID+"|"+ref] = val.Reveal()
	return ref, nil
}

func newMockGitHubServer(t *testing.T, rejectAuth bool) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/user", func(w http.ResponseWriter, r *http.Request) {
		if rejectAuth || !strings.Contains(r.Header.Get("Authorization"), "valid") {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("X-OAuth-Scopes", "repo, admin:repo_hook")
		_ = json.NewEncoder(w).Encode(map[string]string{"login": "octocat"})
	})
	mux.HandleFunc("/user/orgs", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode([]map[string]any{{"login": "acme-org", "id": 42, "description": "Acme"}})
	})
	mux.HandleFunc("/orgs/acme-org/repos", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode([]map[string]any{{"name": "svc", "default_branch": "main", "private": true, "owner": map[string]string{"login": "acme-org"}}})
	})
	mux.HandleFunc("/repos/acme-org/svc", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"name": "svc", "default_branch": "main", "private": true, "owner": map[string]string{"login": "acme-org"}})
	})
	mux.HandleFunc("/repos/acme-org/svc/branches", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode([]map[string]any{{"name": "main", "protected": true, "commit": map[string]string{"sha": "abc1234"}}})
	})
	mux.HandleFunc("/repos/acme-org/svc/branches/main", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"name": "main", "protected": true, "commit": map[string]string{"sha": "abc1234"}})
	})
	mux.HandleFunc("/repos/acme-org/svc/branches/main/protection", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"enforce_admins": map[string]bool{"enabled": true}})
	})
	mux.HandleFunc("/repos/acme-org/svc/commits", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode([]map[string]any{{"sha": "abc1234", "commit": map[string]any{"message": "init", "author": map[string]string{"name": "dev", "date": "2026-01-01T00:00:00Z"}}}})
	})
	mux.HandleFunc("/repos/acme-org/svc/compare/main...feat", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "ahead", "ahead_by": 1, "total_commits": 1})
	})
	mux.HandleFunc("/login/oauth/access_token", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]string{"access_token": "valid-oauth-tok", "scope": "repo"})
	})
	return httptest.NewServer(mux)
}

func testHostConfig(t *testing.T, rawURL, tenant string) (contracts.Config, string) {
	t.Helper()
	parsed, err := url.Parse(rawURL)
	if err != nil {
		t.Fatal(err)
	}
	cfg := fullValidConfig()
	cfg.AllowInsecureLoopback = true
	cfg.OAuthClientID = "cid"
	cfg.OAuthClientSecret = "csec"
	cfg.TenantAllowedHosts = map[string][]string{tenant: {parsed.Hostname()}}
	return cfg, parsed.Hostname()
}

func TestPort_PostgresAdapterUnitOfWorkAndExternalID(t *testing.T) {
	repo := adapters.NewPostgresAdapter(sciOpenReady(t))
	ctx := context.Background()
	now := time.Now().UTC()
	tenant := sciUniqueTenant(t, "sci-port")
	id, pub := sciNewPrefixed(t, contracts.IDPrefixConnection)
	extID, _ := sciNewPrefixed(t, contracts.IDPrefixConnection)
	conn := contracts.Connection{ID: id, PublicID: pub, TenantID: tenant, Provider: "github", Name: "corp-" + pub[len(pub)-8:], BaseURL: "https://api.github.com", AuthScheme: "token", CredentialRefs: map[string]string{"token": "sec_1"}, State: contracts.ConnectionActive, Version: 1, CreatedAt: now, UpdatedAt: now}
	errRollback := repo.RunTenant(ctx, tenant, func(ctx context.Context) error {
		if err := repo.InsertConnection(ctx, conn); err != nil {
			return err
		}
		return errors.New("force rollback")
	})
	if errRollback == nil {
		t.Fatal("expected rollback error")
	}
	if err := repo.RunTenant(ctx, tenant, func(ctx context.Context) error {
		if _, err := repo.GetConnection(ctx, tenant, pub); !errors.Is(err, contracts.ErrNotFound) {
			t.Fatalf("expected rollback to clear connection, got %v", err)
		}
		return repo.InsertConnection(ctx, conn)
	}); err != nil {
		t.Fatalf("InsertConnection after rollback: %v", err)
	}
	externalID := "99-" + tenant
	if err := repo.RunTenant(ctx, tenant, func(ctx context.Context) error {
		return repo.PutExternalID(ctx, contracts.ExternalID{ID: extID, TenantID: tenant, OwnerKind: contracts.OwnerConnection, OwnerID: pub, System: "github", Kind: contracts.ExternalInstall, ExternalID: externalID, CreatedAt: now})
	}); err != nil {
		t.Fatalf("PutExternalID: %v", err)
	}
	if err := repo.RunRelay(ctx, func(ctx context.Context) error {
		ext, err := repo.FindExternalOwnerRelay(ctx, contracts.ExternalInstall, externalID)
		if err != nil || ext.TenantID != tenant || ext.OwnerID != pub {
			t.Fatalf("unexpected FindExternalOwnerRelay: %+v err=%v", ext, err)
		}
		return nil
	}); err != nil {
		t.Fatalf("RunRelay: %v", err)
	}
}

func TestPort_GitHubAdapterAndRegistry(t *testing.T) {
	srv := newMockGitHubServer(t, false)
	defer srv.Close()
	cfg, host := testHostConfig(t, srv.URL, "tenant-a")
	gh := adapters.NewGitHubAdapter(cfg, githubclient.NewClient(githubclient.Config{AllowInsecureLoopback: true, Timeout: 5 * time.Second}))
	reg := adapters.NewRegistryAdapter(cfg, gh)
	if _, ok := reg.Provider("github"); !ok {
		t.Fatal("expected github provider in registry")
	}
	if _, ok := reg.CI("github-actions", contracts.CISpec{}); !ok {
		t.Fatal("expected github-actions runner in registry")
	}
	target := contracts.ProviderTarget{
		BaseURL: srv.URL, Hosts: []string{host}, TenantID: "tenant-a", AuthScheme: "token",
		Credentials: map[string]contracts.Credential{"token": contracts.NewCredential("valid-token")},
	}
	id, err := gh.Verify(context.Background(), target)
	if err != nil || id.Login != "octocat" {
		t.Fatalf("Verify failed: %+v err=%v", id, err)
	}
	orgs, err := gh.ListOrganizations(context.Background(), target)
	if err != nil || len(orgs) != 1 || orgs[0].Login != "acme-org" {
		t.Fatalf("ListOrganizations failed: %+v err=%v", orgs, err)
	}
	branches, err := gh.ListBranches(context.Background(), target, "acme-org", "svc", contracts.ExplorerPage{Page: 1, PerPage: 10})
	if err != nil || len(branches) != 1 || branches[0].Name != "main" {
		t.Fatalf("ListBranches failed: %+v err=%v", branches, err)
	}
	cmp, err := gh.CompareRefs(context.Background(), target, contracts.CompareQuery{Base: "main", Head: "feat"}, "acme-org", "svc")
	if err != nil || cmp.AheadBy != 1 {
		t.Fatalf("CompareRefs failed: %+v err=%v", cmp, err)
	}
	prot, err := gh.GetBranchProtection(context.Background(), target, "acme-org", "svc", "main")
	if err != nil || !prot.EnforceAdmins {
		t.Fatalf("GetBranchProtection failed: %+v err=%v", prot, err)
	}
	tok, oauthID, err := gh.ExchangeOAuth(context.Background(), contracts.ExchangeOAuthCommand{TenantID: "tenant-a", Code: "c1", BaseURL: srv.URL, SecretName: "s1"})
	if err != nil || tok != "valid-oauth-tok" || oauthID.Login != "octocat" {
		t.Fatalf("ExchangeOAuth failed: tok=%q id=%+v err=%v", tok, oauthID, err)
	}
}

func TestPort_GitHubAdapterRejectsVendor401(t *testing.T) {
	srv := newMockGitHubServer(t, true)
	defer srv.Close()
	cfg, host := testHostConfig(t, srv.URL, "tenant-a")
	gh := adapters.NewGitHubAdapter(cfg, githubclient.NewClient(githubclient.Config{AllowInsecureLoopback: true, Timeout: 5 * time.Second}))
	target := contracts.ProviderTarget{
		BaseURL: srv.URL, Hosts: []string{host}, TenantID: "tenant-a", AuthScheme: "token",
		Credentials: map[string]contracts.Credential{"token": contracts.NewCredential("bad-token")},
	}
	if _, err := gh.Verify(context.Background(), target); !errors.Is(err, contracts.ErrCredentialRejected) {
		t.Fatalf("expected ErrCredentialRejected, got %v", err)
	}
}

func TestPort_GitHubAdapterExplorerAndActions(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/repos/acme-org/svc/commits", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("author") != "alice" || r.URL.Query().Get("per_page") != "5" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_ = json.NewEncoder(w).Encode([]map[string]any{{"sha": "abcdef1", "commit": map[string]any{"message": "feat", "author": map[string]string{"name": "alice", "date": "2026-01-01T00:00:00Z"}}}})
	})
	mux.HandleFunc("/repos/acme-org/svc/commits/abcdef1", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Accept") == "application/vnd.github.diff" {
			_, _ = w.Write([]byte("diff --git a/x b/x\n+ok\n"))
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"sha": "abcdef1", "stats": map[string]int{"additions": 1, "deletions": 0, "total": 1},
			"parents": []map[string]string{{"sha": "0000001"}},
			"files":   []map[string]any{{"sha": "f1", "filename": "x.go", "status": "modified", "additions": 1, "changes": 1}},
			"commit":  map[string]any{"message": "feat", "author": map[string]string{"name": "alice", "date": "2026-01-01T00:00:00Z"}},
		})
	})
	mux.HandleFunc("/repos/acme-org/svc/commits/abcdef1/pulls", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode([]map[string]any{{"id": 9007199254740993, "number": 7, "title": "PR 7", "state": "open"}})
	})
	mux.HandleFunc("/repos/acme-org/svc/actions/workflows", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"workflows": []map[string]any{{"id": 9007199254740995, "name": "CI", "path": ".github/workflows/ci.yml", "state": "active"}}})
	})
	mux.HandleFunc("/repos/acme-org/svc/actions/runs", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"workflow_runs": []map[string]any{{"id": 9007199254740999, "workflow_id": 9007199254740995, "status": "completed", "conclusion": "success", "head_sha": "abcdef1", "run_number": 12, "run_attempt": 1}}})
	})
	mux.HandleFunc("/repos/acme-org/svc/actions/runs/9007199254740999/jobs", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"jobs": []map[string]any{{"id": 88, "run_id": 9007199254740999, "name": "build", "status": "completed", "steps": []map[string]any{{"name": "test", "number": 1, "status": "completed"}}}}})
	})
	mux.HandleFunc("/repos/acme-org/svc/actions/runs/9007199254740999/artifacts", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"artifacts": []map[string]any{{"id": 77, "name": "bin", "size_in_bytes": 1024}}})
	})
	mux.HandleFunc("/repos/acme-org/svc/actions/jobs/88/logs", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("running with ghp_1234567890abcdef"))
	})
	mux.HandleFunc("/repos/acme-org/svc/actions/runs/9007199254740999/cancel", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		w.WriteHeader(http.StatusAccepted)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	cfg, host := testHostConfig(t, srv.URL, "tenant-a")
	gh := adapters.NewGitHubAdapter(cfg, githubclient.NewClient(githubclient.Config{AllowInsecureLoopback: true, Timeout: 5 * time.Second}))
	reg := adapters.NewRegistryAdapter(cfg, gh)
	if _, ok := reg.CommitExplorer("github"); !ok {
		t.Fatal("expected CommitExplorer in registry")
	}
	if _, ok := reg.CIExplorer("github"); !ok {
		t.Fatal("expected CIExplorer in registry")
	}
	if _, ok := reg.CIActionRunner("github"); !ok {
		t.Fatal("expected CIActionRunner in registry")
	}
	target := contracts.ProviderTarget{
		BaseURL: srv.URL, Hosts: []string{host}, TenantID: "tenant-a", AuthScheme: "token",
		Credentials: map[string]contracts.Credential{"token": contracts.NewCredential("valid-token")},
	}
	repo := contracts.Repository{Owner: "acme-org", Name: "svc"}
	commits, err := gh.ListCommitsPage(context.Background(), target, repo, contracts.CommitQuery{Author: "alice", Page: contracts.ExplorerPage{Page: 1, PerPage: 5}})
	if err != nil || len(commits) != 1 {
		t.Fatalf("ListCommitsPage failed: %+v err=%v", commits, err)
	}
	detail, err := gh.GetCommit(context.Background(), target, repo, "abcdef1")
	if err != nil || len(detail.Files) != 1 || detail.Stats.Total != 1 {
		t.Fatalf("GetCommit failed: %+v err=%v", detail, err)
	}
	diff, err := gh.GetCommitDiff(context.Background(), target, repo, "abcdef1")
	if err != nil || !strings.Contains(diff.Diff, "+ok") {
		t.Fatalf("GetCommitDiff failed: %+v err=%v", diff, err)
	}
	prs, err := gh.ListCommitPullRequests(context.Background(), target, repo, contracts.CommitRefQuery{SHA: "abcdef1"})
	if err != nil || len(prs) != 1 || prs[0].ID != "9007199254740993" {
		t.Fatalf("ListCommitPullRequests failed: %+v err=%v", prs, err)
	}
	wfs, err := gh.ListWorkflows(context.Background(), target, repo, contracts.ExplorerPage{Page: 1, PerPage: 10})
	if err != nil || len(wfs) != 1 || wfs[0].WorkflowID != "9007199254740995" {
		t.Fatalf("ListWorkflows failed: %+v err=%v", wfs, err)
	}
	jobs, err := gh.ListWorkflowRunJobs(context.Background(), target, repo, contracts.WorkflowRunQuery{RunID: "9007199254740999"})
	if err != nil || len(jobs) != 1 || jobs[0].JobID != "88" {
		t.Fatalf("ListWorkflowRunJobs failed: %+v err=%v", jobs, err)
	}
	logs, err := gh.GetWorkflowRunLogs(context.Background(), target, repo, contracts.WorkflowLogQuery{RunID: "9007199254740999", JobID: "88"})
	if err != nil || len(logs.Entries) != 1 || strings.Contains(logs.Entries[0].Content, "ghp_1234567890abcdef") {
		t.Fatalf("GetWorkflowRunLogs failed or leaked secret: %+v err=%v", logs, err)
	}
	arts, err := gh.ListWorkflowRunArtifacts(context.Background(), target, repo, contracts.WorkflowRunQuery{RunID: "9007199254740999"})
	if err != nil || len(arts) != 1 || arts[0].SizeInBytes != "1024" {
		t.Fatalf("ListWorkflowRunArtifacts failed: %+v err=%v", arts, err)
	}
	if err := gh.CancelWorkflowRun(context.Background(), target, repo, "9007199254740999"); err != nil {
		t.Fatalf("CancelWorkflowRun failed: %v", err)
	}
}
