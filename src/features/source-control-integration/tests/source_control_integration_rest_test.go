/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL REST V1 INTEGRATION TESTS (AP-95, H-31, I-50)

 1. Role:
    - Exercises RBAC fail-closed (503), Idempotency-Key enforcement, If-Match (428/412), strict JSON unknown field rejection, GitHub explorer REST flow, and H-31 vendor 401 -> 503 mapping.
 2. Invariants:
    - Uses the Postgres adapter + httptest GitHub server + fake Authorizer; never calls external hosts. Zero inline comments below this header.
*/
package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	restv1 "internal-developer-platform/src/features/source-control-integration/internal/api/rest/v1"
	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
	"internal-developer-platform/src/features/source-control-integration/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/source-control-integration/internal/service"
	githubclient "internal-developer-platform/src/infra/clients/github"
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/middleware/middlewaretest"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/kernel"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

type allowAllAuthz struct{ tenantID string }

func (a allowAllAuthz) Check(_ context.Context, _ authz.CheckRequest) (authz.Decision, *kernel.PortError) {
	return authz.DecisionPermit, nil
}

func (a allowAllAuthz) AuthenticateAndAuthorizeHTTP(_ context.Context, tok string, _ authz.RouteCheckRequest) (*authz.SubjectContext, error) {
	if tok == "" {
		return nil, kernel.NewPortError(kernel.PortErrorCredential, "missing token", nil)
	}
	return &authz.SubjectContext{ID: "user-1", TenantID: a.tenantID, Roles: []string{"admin"}}, nil
}

func (allowAllAuthz) VerifyImpersonation(context.Context, bool, bool, bool) error { return nil }
func (allowAllAuthz) VerifyDelegationScope(context.Context, bool, string, string) error {
	return nil
}

type restFixture struct {
	mux     *http.ServeMux
	secrets *memSecretStore
	baseURL string
}

func newRESTFixture(t *testing.T, rejectUpstream bool) restFixture {
	t.Helper()
	apiCfg := config.DefaultAPIConfig()
	apiCfg.Page.CursorSecret = "test-cursor-secret-minimum-32-bytes"
	middleware.ConfigureAPIContract(apiCfg)
	srv := newMockGitHubServer(t, rejectUpstream)
	t.Cleanup(srv.Close)
	tenant := sciUniqueTenant(t, "tenant-a")
	cfg, host := testHostConfig(t, srv.URL, tenant)
	secrets := newMemSecretStore()
	_, _ = secrets.Store(context.Background(), tenant, "gh-tok", contracts.NewCredential("valid-token"))
	gh := adapters.NewGitHubAdapter(cfg, githubclient.NewClient(githubclient.Config{AllowInsecureLoopback: true, Timeout: 5 * time.Second}))
	svc := service.NewSourceControlService(service.Deps{
		Repo: adapters.NewPostgresAdapter(sciOpenReady(t)), Providers: adapters.NewRegistryAdapter(cfg, gh), Secrets: secrets,
		Guard: adapters.NewNetworkGuard(nil, true), Runtime: contracts.DefaultRuntime(), Config: cfg,
	})
	_ = host
	rbacMW := middleware.NewRBACMiddleware(allowAllAuthz{tenantID: tenant})
	idempMW := middlewaretest.NewMemoryIdempotencyMiddlewareWithConfig(apiCfg)
	mux := http.NewServeMux()
	restv1.NewSourceControlRouter(restv1.NewSourceControlHandler(svc, cfg), rbacMW, idempMW).RegisterRoutes(mux)
	return restFixture{mux: mux, secrets: secrets, baseURL: srv.URL}
}

func doAuthJSON(mux *http.ServeMux, method, path, idemp, ifMatch string, body any) *httptest.ResponseRecorder {
	var raw bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&raw).Encode(body)
	}
	req := httptest.NewRequest(method, path, &raw)
	req.Header.Set("Authorization", "Bearer dev-jwt")
	req.Header.Set("Content-Type", "application/json")
	if idemp != "" {
		req.Header.Set("Idempotency-Key", idemp)
	}
	if ifMatch != "" {
		req.Header.Set("If-Match", ifMatch)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func TestREST_FailClosedWithoutRBACAndGuards(t *testing.T) {
	cfg := fullValidConfig()
	pool := sciOpenReady(t)
	svc := service.NewSourceControlService(service.Deps{Repo: adapters.NewPostgresAdapter(pool), Providers: adapters.NewRegistryAdapter(cfg, nil), Secrets: newMemSecretStore(), Guard: adapters.NewNetworkGuard(nil, true), Runtime: contracts.DefaultRuntime(), Config: cfg})
	mux := http.NewServeMux()
	restv1.NewSourceControlRouter(restv1.NewSourceControlHandler(svc, cfg), nil, nil).RegisterRoutes(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, constants.EndpointSourceControlConnections, nil))
	if rec.Code != http.StatusServiceUnavailable || rec.Header().Get("Content-Type") != "application/problem+json" {
		t.Fatalf("expected 503 application/problem+json when RBAC nil, got %d ct=%s", rec.Code, rec.Header().Get("Content-Type"))
	}
	f := newRESTFixture(t, false)
	noIdempMux := http.NewServeMux()
	restv1.NewSourceControlRouter(restv1.NewSourceControlHandler(service.NewSourceControlService(service.Deps{Repo: adapters.NewPostgresAdapter(pool), Providers: adapters.NewRegistryAdapter(cfg, nil), Secrets: newMemSecretStore(), Guard: adapters.NewNetworkGuard(nil, true), Runtime: contracts.DefaultRuntime(), Config: cfg}), cfg), middleware.NewRBACMiddleware(allowAllAuthz{tenantID: "tenant-a"}), nil).RegisterRoutes(noIdempMux)
	if r := doAuthJSON(noIdempMux, http.MethodPost, constants.EndpointSourceControlConnections, "k-noidemp", "", map[string]string{"name": "x"}); r.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 when idempotency middleware nil, got %d", r.Code)
	}
	if r := doAuthJSON(f.mux, http.MethodPost, constants.EndpointSourceControlConnections, "", "", map[string]string{"name": "x"}); r.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on missing Idempotency-Key, got %d", r.Code)
	}
	if r := doAuthJSON(f.mux, http.MethodPost, constants.EndpointSourceControlConnections, "k-unknown", "", map[string]any{"provider": "github", "unknownField": 1}); r.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on unknown JSON field, got %d", r.Code)
	}
}

func TestREST_GitHubFlowAndOptimisticLocking(t *testing.T) {
	f := newRESTFixture(t, false)
	reg := doAuthJSON(f.mux, http.MethodPost, constants.EndpointSourceControlConnections, "k-reg-1", "", map[string]any{
		"provider": "github", "name": "corp-gh", "baseUrl": f.baseURL, "authScheme": "token", "credentialRefs": map[string]string{"token": "sec_gh-tok"},
	})
	if reg.Code != http.StatusCreated {
		t.Fatalf("expected 201 connection, got %d body=%s", reg.Code, reg.Body.String())
	}
	var env struct {
		Data struct {
			ConnectionID string `json:"connectionId"`
			Version      int    `json:"version"`
		} `json:"data"`
	}
	_ = json.Unmarshal(reg.Body.Bytes(), &env)
	connID := env.Data.ConnectionID
	if r := doAuthJSON(f.mux, http.MethodPost, "/api/v1/source-control/connections/"+connID+"/suspend", "k-susp-nohdr", "", nil); r.Code != http.StatusPreconditionRequired {
		t.Fatalf("expected 428 missing If-Match, got %d", r.Code)
	}
	if r := doAuthJSON(f.mux, http.MethodPost, "/api/v1/source-control/connections/"+connID+"/suspend", "k-susp-stale", `"99"`, nil); r.Code != http.StatusPreconditionFailed {
		t.Fatalf("expected 412 stale If-Match, got %d", r.Code)
	}
	if r := doAuthJSON(f.mux, http.MethodGet, "/api/v1/source-control/connections/"+connID+"/orgs", "", "", nil); r.Code != http.StatusOK {
		t.Fatalf("expected 200 orgs, got %d body=%s", r.Code, r.Body.String())
	}
	syncRec := doAuthJSON(f.mux, http.MethodPost, "/api/v1/source-control/connections/"+connID+"/repositories:sync", "k-sync-1", "", map[string]any{"org": "acme-org"})
	if syncRec.Code != http.StatusOK {
		t.Fatalf("expected 200 sync, got %d body=%s", syncRec.Code, syncRec.Body.String())
	}
	var syncEnv struct {
		Data []struct {
			RepositoryID string `json:"repositoryId"`
		} `json:"data"`
	}
	_ = json.Unmarshal(syncRec.Body.Bytes(), &syncEnv)
	repoID := syncEnv.Data[0].RepositoryID
	for _, path := range []string{
		"/api/v1/source-control/repositories/" + repoID + "/branches",
		"/api/v1/source-control/repositories/" + repoID + "/branches/main",
		"/api/v1/source-control/repositories/" + repoID + "/branches/main/protection",
		"/api/v1/source-control/repositories/" + repoID + "/commits",
		"/api/v1/source-control/repositories/" + repoID + "/compare?base=main&head=feat",
	} {
		if r := doAuthJSON(f.mux, http.MethodGet, path, "", "", nil); r.Code != http.StatusOK {
			t.Fatalf("GET %s failed: %d body=%s", path, r.Code, r.Body.String())
		}
	}
	if r := doAuthJSON(f.mux, http.MethodGet, "/api/v1/source-control/connections/"+connID+"/orgs?unknownFilter=1", "", "", nil); r.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on undeclared query param, got %d", r.Code)
	}
	orgsPage := doAuthJSON(f.mux, http.MethodGet, "/api/v1/source-control/connections/"+connID+"/orgs?limit=1", "", "", nil)
	if orgsPage.Code != http.StatusOK || !bytes.Contains(orgsPage.Body.Bytes(), []byte(`"apiVersion"`)) {
		t.Fatalf("expected 200 orgs with apiVersion meta, got %d body=%s", orgsPage.Code, orgsPage.Body.String())
	}
	oauthRec := doAuthJSON(f.mux, http.MethodPost, constants.EndpointSourceControlOAuthExchange, "k-oauth-1", "", map[string]string{
		"code": "code-123", "baseUrl": f.baseURL, "secretName": "user-oauth",
	})
	if oauthRec.Code != http.StatusOK || bytes.Contains(oauthRec.Body.Bytes(), []byte("valid-oauth-tok")) {
		t.Fatalf("OAuth exchange failed or leaked token: %d body=%s", oauthRec.Code, oauthRec.Body.String())
	}
}

func TestREST_H31Vendor401MapsTo503DependencyUnavailable(t *testing.T) {
	f := newRESTFixture(t, true)
	reg := doAuthJSON(f.mux, http.MethodPost, constants.EndpointSourceControlConnections, "k-reg-h31", "", map[string]any{
		"provider": "github", "name": "corp-gh", "baseUrl": f.baseURL, "authScheme": "token", "credentialRefs": map[string]string{"token": "sec_gh-tok"},
	})
	if reg.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 on vendor 401 per H-31, got %d body=%s", reg.Code, reg.Body.String())
	}
}
