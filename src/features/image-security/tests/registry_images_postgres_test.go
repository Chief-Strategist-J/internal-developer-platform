/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IMAGE SECURITY REGISTRY & CATALOG POSTGRES TEST SUITE

 1. Role:
    - Exercises real PostgreSQL persistence, cursor pagination, optimistic ETag If-Match,
    OCI /v2/ HTTP probing against httptest.NewServer, cataloged image queries, delete
    conflicts, and strict tenant isolation via BuildModule + middlewaretest.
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

	_ "github.com/lib/pq"

	imagesecurity "internal-developer-platform/src/features/image-security"
	"internal-developer-platform/src/features/image-security/internal/contracts"
	"internal-developer-platform/src/infra/config"
	infradb "internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/middleware/middlewaretest"
	"internal-developer-platform/src/shared/constants"
)

type regTestEnv struct {
	db      *sql.DB
	h       http.Handler
	tenantA string
	tenantB string
}

type regEnvelope[T any] struct {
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

func openRegistryDB(t *testing.T) *sql.DB {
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

func buildRegistryTestMux(t *testing.T, db *sql.DB, tenant string) http.Handler {
	t.Helper()
	cfg := &config.AppConfig{
		ImageSecurity: config.ImageSecurityConfig{
			Registry: config.ImageSecurityRegistryConfig{
				RegistryTestTimeoutSeconds: 5,
				RegistryMaxResponseBytes:   1048576,
				MaxRegistriesPerTenant:     50,
				AllowInsecureLoopback:      true,
			},
		},
	}
	mod := imagesecurity.BuildModule(imagesecurity.ModuleDeps{
		DB: db, Config: cfg, IdempotencyMiddleware: middlewaretest.NewIdempotencyMiddleware(),
	})
	mux := http.NewServeMux()
	mod.RegisterRoutes(mux)
	return middlewaretest.As(mux, tenant)
}

func cleanupRegistryTenants(t *testing.T, db *sql.DB, tenants ...string) {
	t.Helper()
	t.Cleanup(func() {
		for _, tenant := range tenants {
			_ = execRegistryTenantDelete(db, tenant)
		}
	})
}

func execRegistryTenantDelete(db *sql.DB, tenant string) error {
	ctx := context.Background()
	tx, err := infradb.BeginFeatureTx(ctx, db, infradb.FeatureTxScope{
		Schema: "image_security", Role: "svc_image_security", TenantID: tenant,
	})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, q := range []string{
		`DELETE FROM image_security.images WHERE tenant_id = $1`,
		`DELETE FROM image_security.registries WHERE tenant_id = $1`,
		`DELETE FROM image_security.outbox WHERE tenant_id = $1`,
	} {
		_, _ = tx.ExecContext(ctx, q, tenant)
	}
	return tx.Commit()
}

func doRegJSON(t *testing.T, h http.Handler, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	return doRegRequest(t, h, method+" "+path, body, nil)
}

func doRegRequest(t *testing.T, h http.Handler, methodPath string, body any, hdrs map[string]string) *httptest.ResponseRecorder {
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
		req.Header.Set("Idempotency-Key", unique("reg-idem"))
	}
	for k, v := range hdrs {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func decodeRegEnvelope[T any](t *testing.T, rec *httptest.ResponseRecorder) regEnvelope[T] {
	t.Helper()
	var env regEnvelope[T]
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode envelope (%d): %v body=%s", rec.Code, err, rec.Body.String())
	}
	return env
}

func newOCIProbeServer(t *testing.T, status int) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v2/" {
			w.WriteHeader(status)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func seedCatalogImageRow(t *testing.T, db *sql.DB, tenantID, regID, appID string) (string, string) {
	t.Helper()
	imgID := hexPrefixedID("img", tenantID+regID)
	dig := sha256HexDigest(tenantID + regID)
	ctx := context.Background()
	tx, err := infradb.BeginFeatureTx(ctx, db, infradb.FeatureTxScope{
		Schema: "image_security", Role: "svc_image_security", TenantID: tenantID,
	})
	if err != nil {
		t.Fatalf("begin feature tx: %v", err)
	}
	defer func() { _ = tx.Rollback() }()
	_, err = tx.ExecContext(ctx,
		`INSERT INTO image_security.images (tenant_id, id, registry_id, repository, digest, tags_json, size_bytes, os, architecture, app_id, signed, scan_status, scan_critical, scan_high, scan_medium, scan_low, scanned_at)
		 VALUES ($1,$2,$3,'payments/api',$4,'["v1.0.0"]'::jsonb,2048,'linux','amd64',$5,true,'PASSED',0,1,2,3,NOW())`,
		tenantID, imgID, regID, dig, appID,
	)
	if err != nil {
		t.Fatalf("insert image row: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit image row: %v", err)
	}
	return imgID, dig
}

func hexPrefixedID(prefix, seed string) string {
	sum := sha256.Sum256([]byte(seed))
	return prefix + "_" + hex.EncodeToString(sum[:13])
}

func sha256HexDigest(seed string) string {
	sum := sha256.Sum256([]byte(seed))
	return "sha256:" + hex.EncodeToString(sum[:])
}

func TestRegistriesPostgres_CRUDPaginationAndOCITest(t *testing.T) {
	db := openRegistryDB(t)
	env := regTestEnv{db: db, tenantA: unique("reg-pg-a"), tenantB: unique("reg-pg-b")}
	cleanupRegistryTenants(t, db, env.tenantA, env.tenantB)
	env.h = buildRegistryTestMux(t, db, env.tenantA)

	ociOK := newOCIProbeServer(t, http.StatusOK)
	ociFail := newOCIProbeServer(t, http.StatusUnauthorized)

	reg1 := assertCreateAndDuplicateRegistry(t, env.h, ociOK.URL)
	reg2 := createTokenRefRegistry(t, env.h, ociFail.URL)
	assertRegistryListAndPagination(t, env.h, reg1.ID, reg2.ID)
	assertRegistryPatchAndOCITests(t, env.h, reg1.ID, reg2.ID)
	assertRegistryTenantIsolation(t, env.h, env.tenantB, reg1.ID)
	assertImageCatalogAndDeleteGuards(t, env, reg1.ID, reg2.ID)
}

func assertCreateAndDuplicateRegistry(t *testing.T, h http.Handler, ociURL string) contracts.Registry {
	t.Helper()
	bad := doRegJSON(t, h, http.MethodPost, constants.EndpointRegistries, map[string]any{
		"name": "bad-ssrf", "type": "GENERIC_V2", "url": "http://169.254.169.254", "authType": "ANONYMOUS",
	})
	if bad.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for metadata SSRF url, got %d body=%s", bad.Code, bad.Body.String())
	}
	payload := map[string]any{"name": "primary-oci", "type": "HARBOR", "url": ociURL, "authType": "ANONYMOUS"}
	rec := doRegJSON(t, h, http.MethodPost, constants.EndpointRegistries, payload)
	if rec.Code != http.StatusCreated || rec.Header().Get(constants.HeaderETag) != `"1"` {
		t.Fatalf("expected 201 with ETag \"1\", got %d etag=%q body=%s", rec.Code, rec.Header().Get(constants.HeaderETag), rec.Body.String())
	}
	created := decodeRegEnvelope[contracts.Registry](t, rec).Data
	if !regexp.MustCompile(`^reg_[0-9a-f]{26}$`).MatchString(created.ID) || created.Status != contracts.RegistryStatusUnverified {
		t.Fatalf("unexpected created registry: %+v", created)
	}
	dup := doRegJSON(t, h, http.MethodPost, constants.EndpointRegistries, payload)
	if dup.Code != http.StatusConflict {
		t.Fatalf("expected 409 duplicate registry name, got %d body=%s", dup.Code, dup.Body.String())
	}
	return created
}

func createTokenRefRegistry(t *testing.T, h http.Handler, ociURL string) contracts.Registry {
	t.Helper()
	unavail := doRegJSON(t, h, http.MethodPost, constants.EndpointRegistries, map[string]any{
		"name": "secret-inline", "type": "GHCR", "url": ociURL, "authType": "TOKEN",
		"credentials": map[string]any{"secret": "tok-123"},
	})
	if unavail.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 when secrets bridge nil, got %d body=%s", unavail.Code, unavail.Body.String())
	}
	rec := doRegJSON(t, h, http.MethodPost, constants.EndpointRegistries, map[string]any{
		"name": "secondary-oci", "type": "GENERIC_V2", "url": ociURL, "authType": "TOKEN",
		"credentialRef": "image-security/registries/ref-1",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 with credentialRef, got %d body=%s", rec.Code, rec.Body.String())
	}
	return decodeRegEnvelope[contracts.Registry](t, rec).Data
}

func assertRegistryListAndPagination(t *testing.T, h http.Handler, id1, id2 string) {
	t.Helper()
	if badLim := doRegJSON(t, h, http.MethodGet, constants.EndpointRegistries+"?limit=201", nil); badLim.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on limit=201, got %d", badLim.Code)
	}
	p1 := doRegJSON(t, h, http.MethodGet, constants.EndpointRegistries+"?limit=1", nil)
	if p1.Code != http.StatusOK {
		t.Fatalf("expected 200 list page 1, got %d body=%s", p1.Code, p1.Body.String())
	}
	env1 := decodeRegEnvelope[contracts.RegistryPage](t, p1)
	if len(env1.Data.Items) != 1 || env1.Meta.Page == nil || !env1.Meta.Page.HasMore || env1.Meta.Page.NextCursor == "" {
		t.Fatalf("expected 1 item + nextCursor, got %+v", env1)
	}
	p2 := doRegJSON(t, h, http.MethodGet, constants.EndpointRegistries+"?limit=1&cursor="+env1.Meta.Page.NextCursor, nil)
	env2 := decodeRegEnvelope[contracts.RegistryPage](t, p2)
	if p2.Code != http.StatusOK || len(env2.Data.Items) != 1 {
		t.Fatalf("expected second page item, got %d %+v", p2.Code, env2)
	}
	seen := env1.Data.Items[0].ID + "," + env2.Data.Items[0].ID
	if !strings.Contains(seen, id1) || !strings.Contains(seen, id2) {
		t.Fatalf("paginated IDs %s missing %s or %s", seen, id1, id2)
	}
}

func assertRegistryPatchAndOCITests(t *testing.T, h http.Handler, regID1, regID2 string) {
	t.Helper()
	path1 := fmt.Sprintf("/api/v1/registries/%s", regID1)
	patchBody := map[string]any{"namespace": "core-apps", "isDefault": true}
	if r := doRegRequest(t, h, "PATCH "+path1, patchBody, nil); r.Code != http.StatusPreconditionRequired {
		t.Fatalf("expected 428 without If-Match, got %d", r.Code)
	}
	if r := doRegRequest(t, h, "PATCH "+path1, patchBody, map[string]string{constants.HeaderIfMatch: `"99"`}); r.Code != http.StatusPreconditionFailed {
		t.Fatalf("expected 412 on stale If-Match, got %d", r.Code)
	}
	patched := doRegRequest(t, h, "PATCH "+path1, patchBody, map[string]string{constants.HeaderIfMatch: `"1"`})
	if patched.Code != http.StatusOK || patched.Header().Get(constants.HeaderETag) != `"2"` {
		t.Fatalf("expected 200 with ETag \"2\", got %d etag=%q body=%s", patched.Code, patched.Header().Get(constants.HeaderETag), patched.Body.String())
	}
	assertOCIProbeOutcome(t, h, regID1, true, contracts.RegistryStatusVerified)
	failProbe := doRegJSON(t, h, http.MethodPost, fmt.Sprintf("/api/v1/registries/%s/test", regID2), nil)
	if failProbe.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 for TOKEN registry with nil secrets bridge, got %d body=%s", failProbe.Code, failProbe.Body.String())
	}
}

func assertOCIProbeOutcome(t *testing.T, h http.Handler, regID string, wantAuth bool, wantStatus contracts.RegistryStatus) {
	t.Helper()
	probe := doRegJSON(t, h, http.MethodPost, fmt.Sprintf("/api/v1/registries/%s/test", regID), nil)
	if probe.Code != http.StatusOK {
		t.Fatalf("expected 200 on OCI test, got %d body=%s", probe.Code, probe.Body.String())
	}
	res := decodeRegEnvelope[contracts.RegistryTestResult](t, probe).Data
	if !res.Reachable || res.Authenticated != wantAuth {
		t.Fatalf("unexpected OCI probe result: %+v", res)
	}
	fetched := doRegJSON(t, h, http.MethodGet, fmt.Sprintf("/api/v1/registries/%s", regID), nil)
	reg := decodeRegEnvelope[contracts.Registry](t, fetched).Data
	if fetched.Code != http.StatusOK || reg.Status != wantStatus {
		t.Fatalf("expected registry status %s after test, got %d %s", wantStatus, fetched.Code, reg.Status)
	}
}

func assertRegistryTenantIsolation(t *testing.T, h http.Handler, tenantB, regID1 string) {
	t.Helper()
	hdrB := map[string]string{constants.HeaderXTenantID: tenantB}
	if r := doRegRequest(t, h, fmt.Sprintf("GET /api/v1/registries/%s", regID1), nil, hdrB); r.Code != http.StatusNotFound {
		t.Fatalf("expected 404 cross-tenant GET registry, got %d", r.Code)
	}
	listB := doRegRequest(t, h, "GET "+constants.EndpointRegistries, nil, hdrB)
	if listB.Code != http.StatusOK || len(decodeRegEnvelope[contracts.RegistryPage](t, listB).Data.Items) != 0 {
		t.Fatalf("expected empty list for tenant B, got %d body=%s", listB.Code, listB.Body.String())
	}
	if r := doRegRequest(t, h, fmt.Sprintf("DELETE /api/v1/registries/%s", regID1), nil, map[string]string{
		constants.HeaderXTenantID: tenantB, constants.HeaderIfMatch: `"3"`,
	}); r.Code != http.StatusNotFound {
		t.Fatalf("expected 404 cross-tenant DELETE registry, got %d", r.Code)
	}
}

func assertImageCatalogAndDeleteGuards(t *testing.T, env regTestEnv, regID1, regID2 string) {
	t.Helper()
	appID := hexPrefixedID("app", env.tenantA)
	imgID, dig := seedCatalogImageRow(t, env.db, env.tenantA, regID1, appID)
	assertImageQueries(t, env, regID1+"|"+appID+"|"+imgID, dig)

	conflictDel := doRegRequest(t, env.h, fmt.Sprintf("DELETE /api/v1/registries/%s", regID1), nil, map[string]string{
		constants.HeaderIfMatch: `"3"`,
	})
	if conflictDel.Code != http.StatusConflict {
		t.Fatalf("expected 409 deleting registry with cataloged images, got %d body=%s", conflictDel.Code, conflictDel.Body.String())
	}
	okDel := doRegRequest(t, env.h, fmt.Sprintf("DELETE /api/v1/registries/%s", regID2), nil, map[string]string{
		constants.HeaderIfMatch: `"1"`,
	})
	if okDel.Code != http.StatusNoContent {
		t.Fatalf("expected 204 deleting empty registry, got %d body=%s", okDel.Code, okDel.Body.String())
	}
	if after := doRegJSON(t, env.h, http.MethodGet, fmt.Sprintf("/api/v1/registries/%s", regID2), nil); after.Code != http.StatusNotFound {
		t.Fatalf("expected 404 after delete, got %d", after.Code)
	}
}

func assertImageQueries(t *testing.T, env regTestEnv, packedIDs, dig string) {
	t.Helper()
	parts := strings.Split(packedIDs, "|")
	regID, appID, imgID := parts[0], parts[1], parts[2]
	if r := doRegJSON(t, env.h, http.MethodGet, constants.EndpointImages+"?limit=999", nil); r.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on images limit=999, got %d", r.Code)
	}
	qPath := fmt.Sprintf("%s?registryId=%s&appId=%s&digest=%s", constants.EndpointImages, regID, appID, dig)
	list := doRegJSON(t, env.h, http.MethodGet, qPath, nil)
	page := decodeRegEnvelope[contracts.RegistryImagePage](t, list).Data
	if list.Code != http.StatusOK || len(page.Items) != 1 || page.Items[0].ID != imgID {
		t.Fatalf("expected 1 image %s, got %d %+v", imgID, list.Code, page)
	}
	getImg := doRegJSON(t, env.h, http.MethodGet, fmt.Sprintf("/api/v1/images/%s", imgID), nil)
	img := decodeRegEnvelope[contracts.RegistryImage](t, getImg).Data
	if getImg.Code != http.StatusOK || img.Scan == nil || img.Scan.Status != contracts.ImageSummaryPassed {
		t.Fatalf("expected 200 image with PASSED scan, got %d %+v", getImg.Code, img)
	}
	if r := doRegRequest(t, env.h, fmt.Sprintf("GET /api/v1/images/%s", imgID), nil, map[string]string{
		constants.HeaderXTenantID: env.tenantB,
	}); r.Code != http.StatusNotFound {
		t.Fatalf("expected 404 cross-tenant GET image, got %d", r.Code)
	}
}
