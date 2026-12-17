package tests

import (
	"context"
	"encoding/json"
	"fmt"
	restv1 "internal-developer-platform/src/features/source-control-integration/internal/api/rest/v1"
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/middleware/middlewaretest"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
	"internal-developer-platform/src/features/source-control-integration/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/source-control-integration/internal/service"
	githubclient "internal-developer-platform/src/infra/clients/github"
)

const pagingRepoCount = 7

// Serves repos r0..r6 the way GitHub pages them: offset is (page-1)*per_page.
func pagingGitHub(t *testing.T) *httptest.Server {
	repo := func(name string) string {
		return fmt.Sprintf(`{"id":%d,"name":"%s","full_name":"acme/%s","default_branch":"main","owner":{"login":"acme"},"permissions":{"pull":true,"push":true,"admin":true}}`, len(name), name, name)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if name, ok := strings.CutPrefix(r.URL.Path, "/repos/acme/"); ok {
			_, _ = w.Write([]byte(repo(name)))
			return
		}
		if r.URL.Path != "/orgs/acme/repos" {
			w.Header().Set("X-OAuth-Scopes", "repo, workflow, admin:repo_hook")
			_, _ = w.Write([]byte(`{"id":1,"login":"bot"}`))
			return
		}
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		per, _ := strconv.Atoi(r.URL.Query().Get("per_page"))
		var out []string
		for i := (page - 1) * per; i >= 0 && i < page*per && i < pagingRepoCount; i++ {
			out = append(out, repo("r"+strconv.Itoa(i)))
		}
		_, _ = w.Write([]byte("[" + strings.Join(out, ",") + "]"))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestPaging_SyncAllAndPageWalkReturnEveryRepository(t *testing.T) {
	ctx := context.Background()
	gh := pagingGitHub(t)
	tenant := sciUniqueTenant(t, "tenant-a")
	cfg, _ := testHostConfig(t, gh.URL, tenant)
	cfg.MaxListLimit = 3
	secrets := newMemSecretStore()
	_, _ = secrets.Store(ctx, tenant, "gh-tok", contracts.NewCredential("valid-token"))
	ghAdapter := adapters.NewGitHubAdapter(cfg, githubclient.NewClient(githubclient.Config{AllowInsecureLoopback: true, Timeout: contracts.Seconds(5)}))
	svc := service.NewSourceControlService(service.Deps{
		Repo: adapters.NewPostgresAdapter(sciOpenReady(t)), Providers: adapters.NewRegistryAdapter(cfg, ghAdapter), Secrets: secrets,
		Guard: adapters.NewNetworkGuard(nil, true), Runtime: contracts.DefaultRuntime(), Config: cfg,
	})
	mux := newPagingMux(svc, cfg, tenant)

	var reg struct {
		Data struct {
			ConnectionID string `json:"connectionId"`
		} `json:"data"`
	}
	rec := doAuthJSON(mux, http.MethodPost, "/api/v1/source-control/connections", "k-page-conn", "", map[string]any{
		"provider": "github", "name": "corp-gh", "baseUrl": gh.URL, "authScheme": "token", "credentialRefs": map[string]string{"token": "sec_gh-tok"},
	})
	_ = json.Unmarshal(rec.Body.Bytes(), &reg)
	base := "/api/v1/source-control/connections/" + reg.Data.ConnectionID

	var synced struct {
		Data []json.RawMessage `json:"data"`
	}
	rec = doAuthJSON(mux, http.MethodPost, base+"/repositories:sync", "k-page-sync", "", map[string]any{"org": "acme", "purposes": []string{contracts.PurposeRead}})
	_ = json.Unmarshal(rec.Body.Bytes(), &synced)
	if len(synced.Data) != pagingRepoCount {
		t.Fatalf("sync all: want %d repositories, got %d (%d %s)", pagingRepoCount, len(synced.Data), rec.Code, rec.Body.String())
	}

	var seen []string
	for cursor := ""; ; {
		var env struct {
			Data []struct {
				Name string `json:"name"`
			} `json:"data"`
			Meta struct {
				Page struct {
					HasMore    bool   `json:"hasMore"`
					NextCursor string `json:"nextCursor"`
				} `json:"page"`
			} `json:"meta"`
		}
		rec = doAuthJSON(mux, http.MethodGet, base+"/remote-repositories?org=acme&limit=2&cursor="+cursor, "", "", nil)
		if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil || rec.Code != http.StatusOK {
			t.Fatalf("list page: %d %s", rec.Code, rec.Body.String())
		}
		for _, r := range env.Data {
			seen = append(seen, r.Name)
		}
		if cursor = env.Meta.Page.NextCursor; !env.Meta.Page.HasMore || len(seen) > pagingRepoCount {
			break
		}
	}
	if want := []string{"r0", "r1", "r2", "r3", "r4", "r5", "r6"}; !slices.Equal(seen, want) {
		t.Fatalf("page walk: want %v, got %v", want, seen)
	}
}

func newPagingMux(svc *service.SourceControlService, cfg contracts.Config, tenant string) *http.ServeMux {
	apiCfg := config.DefaultAPIConfig()
	apiCfg.Page.CursorSecret = "test-cursor-secret-minimum-32-bytes"
	middleware.ConfigureAPIContract(apiCfg)
	mux := http.NewServeMux()
	restv1.NewSourceControlRouter(restv1.NewSourceControlHandler(svc, cfg), middleware.NewRBACMiddleware(roleScopedAuthz{tenantID: tenant, allowExec: true}), middlewaretest.NewMemoryIdempotencyMiddlewareWithConfig(apiCfg)).RegisterRoutes(mux)
	return mux
}
