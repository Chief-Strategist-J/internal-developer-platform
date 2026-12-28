// Package apptest signs test requests in the way a client does: the real RBAC module issues the token and checks it.
package apptest

import (
	"bytes"
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"runtime"
	"sync"

	"github.com/google/uuid"
	_ "github.com/lib/pq"

	rbac "internal-developer-platform/src/features/role-based-access-control"
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/middleware/middlewaretest"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

// HeaderPrincipal overrides the principal ID of a test request.
const HeaderPrincipal = "X-Test-Principal"

const (
	driverPostgres   = "postgres"
	tokenPath        = "/api/v1/auth/token"
	headerBootstrap  = "X-Bootstrap-Secret"
	defaultPrincipal = "test-principal"
	defaultTenant    = "apptest-tenant"
	adminRole        = "PlatformAdmin"
)

type signIn struct {
	routes    *http.ServeMux
	guard     *middleware.RBACMiddleware
	bootstrap string
}

var loadSignIn = sync.OnceValues(func() (*signIn, error) {
	_, here, _, _ := runtime.Caller(0)
	cfg, err := config.LoadConfig(filepath.Join(filepath.Dir(here), "../../../config/default.yaml"))
	if err != nil {
		return nil, err
	}
	// Secrets only have to agree between the issuer and the checker inside this process.
	cfg.Auth.JWTSecret = cmp.Or(cfg.Auth.JWTSecret, uuid.NewString()+uuid.NewString())
	cfg.RBAC.BootstrapSecret = cmp.Or(cfg.RBAC.BootstrapSecret, uuid.NewString())
	db, err := sql.Open(driverPostgres, config.TestDatabaseURL())
	if err != nil {
		return nil, err
	}
	module := rbac.BuildModule(rbac.ModuleDeps{DB: db, Config: cfg, IdempotencyMiddleware: middlewaretest.NewIdempotencyMiddleware()})
	routes := http.NewServeMux()
	module.RegisterRoutes(routes)
	return &signIn{routes: routes, guard: middleware.NewRBACMiddleware(module.Authorizer()), bootstrap: cfg.RBAC.BootstrapSecret}, nil
})

var tokens sync.Map

// As signs each request in as a platform admin of the tenant it names, or of fallbackTenant when it names none.
func As(next http.Handler, fallbackTenant ...string) http.Handler {
	auth, err := loadSignIn()
	if err != nil {
		panic(err)
	}
	guarded := auth.guard.RequirePermission(authz.ResourceInfrastructure, authz.ActionRead, next.ServeHTTP)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		fallback := defaultTenant
		if len(fallbackTenant) > 0 {
			fallback = fallbackTenant[0]
		}
		tenant := cmp.Or(r.Header.Get(constants.HeaderXTenantID), q.Get("tenantId"), q.Get("tenant"), bodyTenant(r), fallback)
		token, err := auth.token(r.Context(), tenant, cmp.Or(r.Header.Get(HeaderPrincipal), defaultPrincipal))
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		r.Header.Set(constants.HeaderAuthorization, "Bearer "+token)
		if r.ContentLength > 0 && r.Header.Get("Content-Type") == "" {
			r.Header.Set("Content-Type", "application/json")
		}
		guarded(w, r)
	})
}

func (s *signIn) token(ctx context.Context, tenant, principal string) (string, error) {
	key := tenant + "\x00" + principal
	if cached, ok := tokens.Load(key); ok {
		return cached.(string), nil
	}
	body, err := json.Marshal(map[string]any{"subjectId": principal, "tenantId": tenant, "roles": []string{adminRole}})
	if err != nil {
		return "", err
	}
	req := httptest.NewRequestWithContext(ctx, http.MethodPost, tokenPath, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", uuid.NewString())
	req.Header.Set(headerBootstrap, s.bootstrap)
	rec := httptest.NewRecorder()
	s.routes.ServeHTTP(rec, req)
	var out struct {
		AccessToken string `json:"accessToken"`
		Data        struct {
			AccessToken string `json:"accessToken"`
		} `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	token := cmp.Or(out.Data.AccessToken, out.AccessToken)
	if token == "" {
		return "", fmt.Errorf("sign-in failed: %d %s", rec.Code, rec.Body.String())
	}
	tokens.Store(key, token)
	return token, nil
}

func bodyTenant(r *http.Request) string {
	if r.Body == nil {
		return ""
	}
	raw, _ := io.ReadAll(r.Body)
	r.Body = io.NopCloser(bytes.NewReader(raw))
	var body map[string]any
	_ = json.Unmarshal(raw, &body)
	for _, key := range []string{"tenantId", "tenant_id", "tenant_ref", "tenantRef", "tenant", "TenantID"} {
		if v, ok := body[key].(string); ok && v != "" {
			return v
		}
	}
	return ""
}
