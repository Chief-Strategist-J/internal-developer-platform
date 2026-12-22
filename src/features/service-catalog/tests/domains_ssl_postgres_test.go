/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVICE CATALOG APP DOMAINS & SSL POSTGRES TEST SUITE

 1. Role:
    - Exercises real PostgreSQL persistence, unique hostname conflict (409), cursor pagination,
    If-Match ETag updates/deletes, real NetDNSVerifierAdapter + HTTPTLSCertIssuerAdapter against
    httptest.NewServer, AppLookup nil vs real Postgres lookup, and strict tenant isolation.
 2. Invariants:
    - Zero fakes/mocks/stubs; every function <= 28 lines, <= 5 params, zero comments below package.
*/
package tests

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	_ "github.com/lib/pq"

	servicecatalog "internal-developer-platform/src/features/service-catalog"
	catalogContracts "internal-developer-platform/src/features/service-catalog/internal/contracts"
	"internal-developer-platform/src/infra/config"
	infradb "internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/middleware/middlewaretest"
	"internal-developer-platform/src/shared/constants"
)

type domTestEnv struct {
	db      *sql.DB
	mod     *servicecatalog.ServiceCatalogModule
	h       http.Handler
	tenantA string
	tenantB string
	appID   string
}

type domEnvelope[T any] struct {
	Success    bool `json:"success"`
	StatusCode int  `json:"statusCode"`
	Data       T    `json:"data"`
	Meta       struct {
		Page *struct {
			NextCursor string `json:"nextCursor"`
			HasMore    bool   `json:"hasMore"`
		} `json:"page"`
	} `json:"meta"`
}

type pgAppCatalogBridge struct {
	db *sql.DB
}

func (b *pgAppCatalogBridge) ApplicationExists(ctx context.Context, tenantID, appID string) (bool, error) {
	tx, err := infradb.BeginFeatureTx(ctx, b.db, infradb.FeatureTxScope{
		Schema: "deployment_orchestrator", Role: "svc_deployment_orchestrator", TenantID: tenantID,
	})
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	var exists bool
	err = tx.QueryRowContext(ctx,
		`SELECT EXISTS(SELECT 1 FROM deployment_orchestrator.applications WHERE tenant_id = $1 AND id = $2)`,
		tenantID, appID,
	).Scan(&exists)
	return exists, err
}

func openDomainsDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	if dsn == "" {
		dsn = strings.TrimSpace(os.Getenv("DATABASE_URL"))
	}
	if dsn == "" {
		t.Skip("DATABASE_URL/TEST_DATABASE_URL not set")
	}
	db, err := sql.Open("postgres", dsn)
	if err == nil {
		err = db.Ping()
	}
	if err != nil {
		t.Skipf("postgres unreachable: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func newACMEIssuerServer(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/certificates" && r.Method == http.MethodPost {
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"status":"PENDING"}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func buildDomainsTestModule(t *testing.T, db *sql.DB, acmeURL string) (*servicecatalog.ServiceCatalogModule, http.Handler, string) {
	t.Helper()
	tenantA := fmt.Sprintf("dom-pg-a-%d", time.Now().UnixNano())
	cfg := &config.AppConfig{
		ServiceCatalog: config.ServiceCatalogConfig{
			Enabled:                  true,
			DNSVerifyTimeoutSeconds:  1,
			DNSRecordPrefix:          "_idp-challenge",
			ACMEIssuerURL:            acmeURL,
			ACMEIssuerTimeoutSeconds: 5,
			CertRenewalWindowDays:    30,
			MaxDomainsPerApp:         50,
			AsyncOperationPathPrefix: "/api/v1/operations/",
		},
	}
	mod := servicecatalog.BuildModule(servicecatalog.ModuleDeps{
		DB: db, Config: cfg, IdempotencyMiddleware: middlewaretest.NewIdempotencyMiddleware(),
	})
	mux := http.NewServeMux()
	mod.RegisterRoutes(mux)
	return mod, middlewaretest.As(mux, tenantA), tenantA
}

func cleanupDomainsTenants(t *testing.T, db *sql.DB, tenants ...string) {
	t.Helper()
	t.Cleanup(func() {
		for _, tenant := range tenants {
			_ = execDomainTenantDelete(db, tenant)
		}
	})
}

func execDomainTenantDelete(db *sql.DB, tenant string) error {
	ctx := context.Background()
	tx, err := infradb.BeginFeatureTx(ctx, db, infradb.FeatureTxScope{
		Schema: "service_catalog", Role: "svc_service_catalog", TenantID: tenant,
	})
	if err == nil {
		for _, q := range []string{
			`DELETE FROM service_catalog.ssl_certificates WHERE tenant_id = $1`,
			`DELETE FROM service_catalog.app_domains WHERE tenant_id = $1`,
			`DELETE FROM service_catalog.async_operations WHERE tenant_id = $1`,
			`DELETE FROM service_catalog.outbox WHERE tenant_id = $1`,
		} {
			_, _ = tx.ExecContext(ctx, q, tenant)
		}
		_ = tx.Commit()
	}
	return deleteAppSeedRow(ctx, db, tenant)
}

func deleteAppSeedRow(ctx context.Context, db *sql.DB, tenant string) error {
	tx, err := infradb.BeginFeatureTx(ctx, db, infradb.FeatureTxScope{
		Schema: "deployment_orchestrator", Role: "svc_deployment_orchestrator", TenantID: tenant,
	})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	_, _ = tx.ExecContext(ctx, `DELETE FROM deployment_orchestrator.applications WHERE tenant_id = $1`, tenant)
	return tx.Commit()
}

func seedOrchestratorApp(t *testing.T, db *sql.DB, tenantID, appID string) {
	t.Helper()
	ctx := context.Background()
	tx, err := infradb.BeginFeatureTx(ctx, db, infradb.FeatureTxScope{
		Schema: "deployment_orchestrator", Role: "svc_deployment_orchestrator", TenantID: tenantID,
	})
	if err != nil {
		t.Fatalf("begin app tx: %v", err)
	}
	defer func() { _ = tx.Rollback() }()
	_, err = tx.ExecContext(ctx,
		`INSERT INTO deployment_orchestrator.applications (tenant_id, id, name) VALUES ($1,$2,$3)`,
		tenantID, appID, "app-"+strings.TrimPrefix(appID, "app_")[:12],
	)
	if err != nil {
		t.Fatalf("seed app row: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit app row: %v", err)
	}
}

func markDomainVerifiedInDB(t *testing.T, db *sql.DB, tenantID, domainID string) {
	t.Helper()
	ctx := context.Background()
	tx, err := infradb.BeginFeatureTx(ctx, db, infradb.FeatureTxScope{
		Schema: "service_catalog", Role: "svc_service_catalog", TenantID: tenantID,
	})
	if err != nil {
		t.Fatalf("begin domain verify tx: %v", err)
	}
	defer func() { _ = tx.Rollback() }()
	_, err = tx.ExecContext(ctx,
		`UPDATE service_catalog.app_domains SET status = 'VERIFIED' WHERE tenant_id = $1 AND id = $2`,
		tenantID, domainID,
	)
	if err != nil {
		t.Fatalf("update domain status: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit domain verify tx: %v", err)
	}
}

func setCertExpiryInDB(t *testing.T, db *sql.DB, tenantID, domainID string, notAfter time.Time) {
	t.Helper()
	ctx := context.Background()
	tx, err := infradb.BeginFeatureTx(ctx, db, infradb.FeatureTxScope{
		Schema: "service_catalog", Role: "svc_service_catalog", TenantID: tenantID,
	})
	if err != nil {
		t.Fatalf("begin cert tx: %v", err)
	}
	defer func() { _ = tx.Rollback() }()
	_, err = tx.ExecContext(ctx,
		`UPDATE service_catalog.ssl_certificates SET not_after = $3 WHERE tenant_id = $1 AND domain_id = $2`,
		tenantID, domainID, notAfter,
	)
	if err != nil {
		t.Fatalf("update cert expiry: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit cert tx: %v", err)
	}
}

func domAppHexID(seed string) string {
	sum := sha256.Sum256([]byte(seed))
	return "app_" + hex.EncodeToString(sum[:13])
}

func doDomRequest(t *testing.T, h http.Handler, methodPath string, body any, hdrs map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	method, path, _ := strings.Cut(methodPath, " ")
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode body: %v", err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	if body != nil {
		req.Header.Set(constants.HeaderContentType, constants.ContentTypeJSON)
	}
	if method != http.MethodGet && method != http.MethodHead {
		req.Header.Set("Idempotency-Key", fmt.Sprintf("dom-idem-%d", time.Now().UnixNano()))
	}
	for k, v := range hdrs {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func decodeDomEnvelope[T any](t *testing.T, rec *httptest.ResponseRecorder) domEnvelope[T] {
	t.Helper()
	var env domEnvelope[T]
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode envelope (%d): %v body=%s", rec.Code, err, rec.Body.String())
	}
	return env
}

func TestAppDomainsAndSSLPostgres_LifecycleAndIsolation(t *testing.T) {
	db := openDomainsDB(t)
	acme := newACMEIssuerServer(t)
	mod, h, tenantA := buildDomainsTestModule(t, db, acme.URL)
	env := domTestEnv{db: db, mod: mod, h: h, tenantA: tenantA, tenantB: tenantA + "-b", appID: domAppHexID(tenantA)}
	cleanupDomainsTenants(t, db, env.tenantA, env.tenantB)

	d1, d2 := assertCreateListAndDuplicateDomains(t, env.h, env.appID, env.tenantA)
	assertPatchVerifyAndSSL(t, env, d1.ID)
	assertDomainIsolationAndAppLookup(t, env, d1.ID)
	assertDeleteDomainWithIfMatch(t, env.h, env.appID, d2.ID)
}

func assertCreateListAndDuplicateDomains(t *testing.T, h http.Handler, appID, tenantA string) (catalogContracts.AppDomain, catalogContracts.AppDomain) {
	t.Helper()
	base := fmt.Sprintf("/api/v1/apps/%s/domains", appID)
	if bad := doDomRequest(t, h, "POST "+base, map[string]any{
		"hostname": "bad host", "environment": "production", "targetPort": 8080,
	}, nil); bad.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 invalid hostname, got %d", bad.Code)
	}
	host1 := fmt.Sprintf("api1-%s.example.com", strings.TrimPrefix(tenantA, "dom-pg-a-"))
	host2 := fmt.Sprintf("api2-%s.example.com", strings.TrimPrefix(tenantA, "dom-pg-a-"))
	d1 := createDomainChecked(t, h, base, host1)
	d2 := createDomainChecked(t, h, base, host2)
	if dup := doDomRequest(t, h, "POST "+base, map[string]any{
		"hostname": host1, "environment": "staging", "targetPort": 8080,
	}, nil); dup.Code != http.StatusConflict {
		t.Fatalf("expected 409 duplicate hostname, got %d body=%s", dup.Code, dup.Body.String())
	}
	assertDomainPagination(t, h, base, d1.ID, d2.ID)
	return d1, d2
}

func createDomainChecked(t *testing.T, h http.Handler, base, host string) catalogContracts.AppDomain {
	t.Helper()
	rec := doDomRequest(t, h, "POST "+base, map[string]any{
		"hostname": host, "environment": "production", "targetPort": 8080, "primary": true,
	}, nil)
	if rec.Code != http.StatusCreated || rec.Header().Get(constants.HeaderETag) != `"1"` {
		t.Fatalf("expected 201 with ETag \"1\", got %d body=%s", rec.Code, rec.Body.String())
	}
	dom := decodeDomEnvelope[catalogContracts.AppDomain](t, rec).Data
	if !regexp.MustCompile(`^dom_[0-9a-f]{26}$`).MatchString(dom.ID) || dom.Status != "PENDING_VERIFICATION" {
		t.Fatalf("unexpected domain: %+v", dom)
	}
	return dom
}

func assertDomainPagination(t *testing.T, h http.Handler, base, id1, id2 string) {
	t.Helper()
	if r := doDomRequest(t, h, "GET "+base+"?limit=201", nil, nil); r.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on limit=201, got %d", r.Code)
	}
	p1 := doDomRequest(t, h, "GET "+base+"?limit=1", nil, nil)
	env1 := decodeDomEnvelope[catalogContracts.AppDomainPage](t, p1)
	if p1.Code != http.StatusOK || len(env1.Data.Items) != 1 || env1.Meta.Page == nil || !env1.Meta.Page.HasMore {
		t.Fatalf("expected page 1 hasMore, got %d %+v", p1.Code, env1)
	}
	p2 := doDomRequest(t, h, "GET "+base+"?limit=1&cursor="+env1.Meta.Page.NextCursor, nil, nil)
	env2 := decodeDomEnvelope[catalogContracts.AppDomainPage](t, p2)
	seen := env1.Data.Items[0].ID + "," + env2.Data.Items[0].ID
	if !strings.Contains(seen, id1) || !strings.Contains(seen, id2) {
		t.Fatalf("paginated domain IDs %s missing %s or %s", seen, id1, id2)
	}
}

func assertPatchVerifyAndSSL(t *testing.T, env domTestEnv, domID string) {
	t.Helper()
	itemPath := fmt.Sprintf("/api/v1/apps/%s/domains/%s", env.appID, domID)
	patchBody := map[string]any{"targetPort": 8443, "redirectToHttps": false}
	if r := doDomRequest(t, env.h, "PATCH "+itemPath, patchBody, nil); r.Code != http.StatusPreconditionRequired {
		t.Fatalf("expected 428 missing If-Match, got %d", r.Code)
	}
	if r := doDomRequest(t, env.h, "PATCH "+itemPath, patchBody, map[string]string{constants.HeaderIfMatch: `"99"`}); r.Code != http.StatusPreconditionFailed {
		t.Fatalf("expected 412 stale If-Match, got %d", r.Code)
	}
	okPatch := doDomRequest(t, env.h, "PATCH "+itemPath, patchBody, map[string]string{constants.HeaderIfMatch: `"1"`})
	if okPatch.Code != http.StatusOK || okPatch.Header().Get(constants.HeaderETag) != `"2"` {
		t.Fatalf("expected 200 ETag \"2\", got %d body=%s", okPatch.Code, okPatch.Body.String())
	}
	ver := doDomRequest(t, env.h, "POST "+itemPath+"/verify", nil, nil)
	if ver.Code != http.StatusOK || decodeDomEnvelope[catalogContracts.AppDomain](t, ver).Data.Verification.Status != "FAILED" {
		t.Fatalf("expected real DNS verify FAILED on non-existent record, got %d body=%s", ver.Code, ver.Body.String())
	}
	if unverified := doDomRequest(t, env.h, "POST "+itemPath+"/ssl/issue", map[string]any{"issuer": "LETS_ENCRYPT"}, nil); unverified.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 issuing SSL before verify, got %d body=%s", unverified.Code, unverified.Body.String())
	}
	markDomainVerifiedInDB(t, env.db, env.tenantA, domID)
	assertSSLIssueGetAndRenew(t, env, itemPath, domID)
}

func assertSSLIssueGetAndRenew(t *testing.T, env domTestEnv, itemPath, domID string) {
	t.Helper()
	issue := doDomRequest(t, env.h, "POST "+itemPath+"/ssl/issue", map[string]any{"issuer": "LETS_ENCRYPT", "challenge": "HTTP_01"}, nil)
	if issue.Code != http.StatusAccepted || decodeDomEnvelope[catalogContracts.DomainAsyncOperation](t, issue).Data.Kind != "SSL_ISSUE" {
		t.Fatalf("expected 202 SSL_ISSUE, got %d body=%s", issue.Code, issue.Body.String())
	}
	getCert := doDomRequest(t, env.h, "GET "+itemPath+"/ssl", nil, nil)
	cert := decodeDomEnvelope[catalogContracts.Certificate](t, getCert).Data
	if getCert.Code != http.StatusOK || !regexp.MustCompile(`^crt_[0-9a-f]{26}$`).MatchString(cert.ID) {
		t.Fatalf("expected 200 crt_... cert, got %d body=%s", getCert.Code, getCert.Body.String())
	}
	setCertExpiryInDB(t, env.db, env.tenantA, domID, time.Now().UTC().Add(90*24*time.Hour))
	early := doDomRequest(t, env.h, "POST "+itemPath+"/ssl/renew", map[string]any{"force": false}, nil)
	if early.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 outside renewal window, got %d body=%s", early.Code, early.Body.String())
	}
	forced := doDomRequest(t, env.h, "POST "+itemPath+"/ssl/renew", map[string]any{"force": true}, nil)
	if forced.Code != http.StatusAccepted || decodeDomEnvelope[catalogContracts.DomainAsyncOperation](t, forced).Data.Kind != "SSL_RENEW" {
		t.Fatalf("expected 202 SSL_RENEW on force=true, got %d body=%s", forced.Code, forced.Body.String())
	}
}

func assertDomainIsolationAndAppLookup(t *testing.T, env domTestEnv, domID string) {
	t.Helper()
	hdrB := map[string]string{constants.HeaderXTenantID: env.tenantB}
	if r := doDomRequest(t, env.h, fmt.Sprintf("GET /api/v1/apps/%s/domains", env.appID), nil, hdrB); r.Code != http.StatusOK || len(decodeDomEnvelope[catalogContracts.AppDomainPage](t, r).Data.Items) != 0 {
		t.Fatalf("expected empty list for tenant B, got %d body=%s", r.Code, r.Body.String())
	}
	if r := doDomRequest(t, env.h, fmt.Sprintf("GET /api/v1/apps/%s/domains/%s/ssl", env.appID, domID), nil, hdrB); r.Code != http.StatusNotFound {
		t.Fatalf("expected 404 cross-tenant GET ssl, got %d", r.Code)
	}
	env.mod.SetAppLookupBridge(&pgAppCatalogBridge{db: env.db})
	if miss := doDomRequest(t, env.h, fmt.Sprintf("GET /api/v1/apps/%s/domains", env.appID), nil, nil); miss.Code != http.StatusNotFound {
		t.Fatalf("expected 404 when AppLookup wired and app missing, got %d body=%s", miss.Code, miss.Body.String())
	}
	seedOrchestratorApp(t, env.db, env.tenantA, env.appID)
	if ok := doDomRequest(t, env.h, fmt.Sprintf("GET /api/v1/apps/%s/domains", env.appID), nil, nil); ok.Code != http.StatusOK {
		t.Fatalf("expected 200 when AppLookup wired and app exists, got %d body=%s", ok.Code, ok.Body.String())
	}
}

func assertDeleteDomainWithIfMatch(t *testing.T, h http.Handler, appID, domID string) {
	t.Helper()
	itemPath := fmt.Sprintf("/api/v1/apps/%s/domains/%s", appID, domID)
	if stale := doDomRequest(t, h, "DELETE "+itemPath, nil, map[string]string{constants.HeaderIfMatch: `"9"`}); stale.Code != http.StatusPreconditionFailed {
		t.Fatalf("expected 412 stale delete, got %d", stale.Code)
	}
	del := doDomRequest(t, h, "DELETE "+itemPath, nil, map[string]string{constants.HeaderIfMatch: `"1"`})
	if del.Code != http.StatusNoContent {
		t.Fatalf("expected 204 delete domain, got %d body=%s", del.Code, del.Body.String())
	}
}
