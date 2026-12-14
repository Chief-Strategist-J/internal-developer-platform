/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL PORT CONFORMANCE TESTS (V.3, I-43, I-91)

 1. Role:
    - Verifies MemoryAdapter persistence conformance and GitHubAdapter / RegistryAdapter HTTP wire conformance over httptest.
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

func testHostConfig(t *testing.T, rawURL string) (contracts.Config, string) {
	t.Helper()
	parsed, err := url.Parse(rawURL)
	if err != nil {
		t.Fatal(err)
	}
	cfg := fullValidConfig()
	cfg.AllowInsecureLoopback = true
	cfg.OAuthClientID = "cid"
	cfg.OAuthClientSecret = "csec"
	cfg.TenantAllowedHosts = map[string][]string{"tenant-a": {parsed.Hostname()}}
	return cfg, parsed.Hostname()
}

func TestPort_MemoryAdapterUnitOfWorkAndInbox(t *testing.T) {
	repo := adapters.NewMemoryAdapter()
	ctx := context.Background()
	now := time.Now().UTC()
	conn := contracts.Connection{ID: "id1", PublicID: "scn_1", TenantID: "t1", Provider: "github", Name: "corp", BaseURL: "https://api.github.com", AuthScheme: "token", State: contracts.ConnectionActive, Version: 1, CreatedAt: now, UpdatedAt: now}
	errRollback := repo.RunTenant(ctx, "t1", func(ctx context.Context) error {
		if err := repo.InsertConnection(ctx, conn); err != nil {
			return err
		}
		return errors.New("force rollback")
	})
	if errRollback == nil {
		t.Fatal("expected rollback error")
	}
	_ = repo.RunTenant(ctx, "t1", func(ctx context.Context) error {
		if _, err := repo.GetConnection(ctx, "t1", "scn_1"); !errors.Is(err, contracts.ErrNotFound) {
			t.Fatalf("expected rollback to clear connection, got %v", err)
		}
		return repo.InsertConnection(ctx, conn)
	})
	_ = repo.RunTenant(ctx, "t1", func(ctx context.Context) error {
		return repo.PutExternalID(ctx, contracts.ExternalID{ID: "e1", TenantID: "t1", OwnerKind: contracts.OwnerConnection, OwnerID: "scn_1", System: "github", Kind: contracts.ExternalInstall, ExternalID: "99", CreatedAt: now})
	})
	_ = repo.RunRelay(ctx, func(ctx context.Context) error {
		ext, err := repo.FindExternalOwnerRelay(ctx, contracts.ExternalInstall, "99")
		if err != nil || ext.TenantID != "t1" || ext.OwnerID != "scn_1" {
			t.Fatalf("unexpected FindExternalOwnerRelay: %+v err=%v", ext, err)
		}
		return nil
	})
}

func TestPort_GitHubAdapterAndRegistry(t *testing.T) {
	srv := newMockGitHubServer(t, false)
	defer srv.Close()
	cfg, host := testHostConfig(t, srv.URL)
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
	cfg, host := testHostConfig(t, srv.URL)
	gh := adapters.NewGitHubAdapter(cfg, githubclient.NewClient(githubclient.Config{AllowInsecureLoopback: true, Timeout: 5 * time.Second}))
	target := contracts.ProviderTarget{
		BaseURL: srv.URL, Hosts: []string{host}, TenantID: "tenant-a", AuthScheme: "token",
		Credentials: map[string]contracts.Credential{"token": contracts.NewCredential("bad-token")},
	}
	if _, err := gh.Verify(context.Background(), target); !errors.Is(err, contracts.ErrCredentialRejected) {
		t.Fatalf("expected ErrCredentialRejected, got %v", err)
	}
}
