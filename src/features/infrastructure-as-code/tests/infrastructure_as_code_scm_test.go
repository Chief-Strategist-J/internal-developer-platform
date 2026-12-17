/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INFRASTRUCTURE AS CODE SCM ADAPTER TESTS (V.3 role 14)

1. Purpose:
   - Proves the GitHub and GitLab SCM adapters create, update and de-duplicate commits against httptest servers standing in for the external APIs, and that the per-tenant adapter commits to exactly the targets the tenant's connections resolve to (none = typed unavailable).
2. Invariants:
   - Zero inline comments below this header.
*/

package tests

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"internal-developer-platform/src/features/infrastructure-as-code/internal/contracts"
	"internal-developer-platform/src/features/infrastructure-as-code/internal/infrastructure/adapters"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/shared/kernel"
)

const (
	scmKey  = "iac-commit:tenant-a:run-1"
	scmRepo = "acme/stacks"
	scmFile = "main.tf.json"
)

func scmRun() contracts.Run {
	return contracts.Run{PublicID: "run-1", TenantID: tenantA, StackKey: "stack-1", Operation: "create"}
}

var scmLayout = adapters.SCMLayout{RootPath: "stacks", FileName: scmFile}

func scmTarget(provider, url string) contracts.SCMTarget {
	return contracts.SCMTarget{Provider: provider, BaseURL: url, Repository: scmRepo, Branch: "trunk", Token: "tok"}
}

func scmExec() *resilience.ResilienceExecutor {
	return resilience.NewResilienceExecutor(resilience.DefaultResilienceConfig())
}

type stubSCMTargets map[string][]contracts.SCMTarget

func (s stubSCMTargets) Targets(_ context.Context, tenantID string) ([]contracts.SCMTarget, error) {
	return s[tenantID], nil
}

func TestGitHubSCMCreatesThenDeduplicates(t *testing.T) {
	var puts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch {
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/commits"):
			if puts.Load() == 0 {
				_, _ = w.Write([]byte("[]"))
				return
			}
			_, _ = w.Write([]byte(`[{"sha":"abc","commit":{"message":"x\n\nIdempotency-Key: ` + scmKey + `"}}]`))
		case r.Method == http.MethodGet:
			w.WriteHeader(http.StatusNotFound)
		case r.Method == http.MethodPut:
			puts.Add(1)
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["branch"] != "trunk" || body["sha"] != nil || r.URL.Path != "/repos/acme/stacks/contents/stacks/tenant-a/stack-1/main.tf.json" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			_, _ = w.Write([]byte(`{"commit":{"sha":"abc"}}`))
		}
	}))
	defer srv.Close()
	a := adapters.NewGitHubSCMAdapter(scmTarget(contracts.SCMProviderGitHub, srv.URL), scmLayout, scmExec())
	for i := 0; i < 2; i++ {
		ref, err := a.CommitConfig(context.Background(), scmRun(), "{}", scmKey)
		if err != nil || ref != "abc" {
			t.Fatalf("attempt %d ref=%q err=%v", i, ref, err)
		}
	}
	if puts.Load() != 1 {
		t.Fatalf("expected one write, got %d", puts.Load())
	}
}

func TestGitLabSCMUpdatesExistingFile(t *testing.T) {
	var action atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("PRIVATE-TOKEN") != "tok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch {
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.EscapedPath(), "/repository/commits"):
			_, _ = w.Write([]byte("[]"))
		case r.Method == http.MethodGet:
			_, _ = w.Write([]byte(`{"file_name":"main.tf.json"}`))
		case r.Method == http.MethodPost:
			var body struct {
				Actions []map[string]string `json:"actions"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			action.Store(body.Actions[0]["action"])
			_, _ = w.Write([]byte(`{"id":"def"}`))
		}
	}))
	defer srv.Close()
	a := adapters.NewGitLabSCMAdapter(scmTarget(contracts.SCMProviderGitLab, srv.URL), scmLayout, scmExec())
	ref, err := a.CommitConfig(context.Background(), scmRun(), "{}", scmKey)
	if err != nil || ref != "def" || action.Load() != "update" {
		t.Fatalf("ref=%q err=%v action=%v", ref, err, action.Load())
	}
}

func TestTenantSCMCommitsToResolvedTargetsOnly(t *testing.T) {
	var hits atomic.Int32
	mk := func(sha string) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch {
			case r.Method == http.MethodGet && strings.Contains(r.URL.Path, "commits"):
				_, _ = w.Write([]byte("[]"))
			case r.Method == http.MethodGet:
				w.WriteHeader(http.StatusNotFound)
			default:
				hits.Add(1)
				_, _ = w.Write([]byte(`{"commit":{"sha":"` + sha + `"},"id":"` + sha + `"}`))
			}
		}))
	}
	gh, gl := mk("gh1"), mk("gl1")
	defer gh.Close()
	defer gl.Close()
	targets := stubSCMTargets{tenantA: {scmTarget(contracts.SCMProviderGitHub, gh.URL), scmTarget(contracts.SCMProviderGitLab, gl.URL)}, "tenant-gh": {scmTarget(contracts.SCMProviderGitHub, gh.URL)}}
	a := adapters.NewTenantSCMAdapter(targets, scmLayout, resilience.DefaultResilienceConfig())
	ref, err := a.CommitConfig(context.Background(), scmRun(), "{}", scmKey)
	if err != nil || ref != "gh1" || hits.Load() != 2 {
		t.Fatalf("both: ref=%q err=%v hits=%d", ref, err, hits.Load())
	}
	hits.Store(0)
	run := scmRun()
	run.TenantID = "tenant-gh"
	if ref, err = a.CommitConfig(context.Background(), run, "{}", scmKey); err != nil || ref != "gh1" || hits.Load() != 1 {
		t.Fatalf("github only: ref=%q err=%v hits=%d", ref, err, hits.Load())
	}
}

func TestTenantSCMWithoutConnectionIsUnavailable(t *testing.T) {
	a := adapters.NewTenantSCMAdapter(stubSCMTargets{}, scmLayout, resilience.DefaultResilienceConfig())
	_, err := a.CommitConfig(context.Background(), scmRun(), "{}", scmKey)
	var perr *kernel.PortError
	if !errors.As(err, &perr) || perr.Kind != kernel.PortErrorUnavailable || !errors.Is(err, contracts.ErrNotConfigured) {
		t.Fatalf("expected typed unavailable, got %v", err)
	}
}
