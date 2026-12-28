/*
ALGORITHM & ARCHITECTURE BLUEPRINT: APP ENVIRONMENT VARIABLES & CONFIG POSTGRES TEST SUITE

 1. Role:
    - Exercises real PostgreSQL persistence (app_env_states, app_env_variables, outbox),
    write-only secret redaction (plain_value NULL in DB), optimistic If-Match revisions,
    AppLookup nil vs real deployment_orchestrator.applications lookup, and tenant isolation.
 2. Invariants:
    - Zero cross-feature imports (G-02); zero fakes/mocks/stubs; <= 28 lines/func, <= 5 params, CMT-0.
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
	"strings"
	"testing"
	"time"

	_ "github.com/lib/pq"

	"internal-developer-platform/src/app/apptest"
	environmentmanagement "internal-developer-platform/src/features/environment-management"
	"internal-developer-platform/src/features/environment-management/internal/contracts"
	"internal-developer-platform/src/features/environment-management/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/environment-management/internal/service"
	"internal-developer-platform/src/infra/config"
	infradb "internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/middleware/middlewaretest"
	"internal-developer-platform/src/shared/constants"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

type envTestEnv struct {
	db      *sql.DB
	mod     *environmentmanagement.EnvironmentManagementModule
	h       http.Handler
	tenantA string
	tenantB string
	appID   string
	base    string
}

type envAPIEnvelope[T any] struct {
	Success    bool `json:"success"`
	StatusCode int  `json:"statusCode"`
	Data       T    `json:"data"`
}

type pgEnvAppLookup struct {
	db *sql.DB
}

func (l *pgEnvAppLookup) ApplicationExists(ctx context.Context, tenantID, appID string) (bool, error) {
	tx, err := infradb.BeginFeatureTx(ctx, l.db, infradb.FeatureTxScope{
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

func openAppEnvDB(t *testing.T) *sql.DB {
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

func appEnvConfig() *config.AppConfig {
	return &config.AppConfig{
		EnvironmentManagement: config.EnvironmentManagementConfig{
			MaxAppVariables: 500, MaxVariableValueBytes: 8192, ReservedVarKeyPrefix: "PLATFORM_",
			MaxFeatureFlags: 100, MaxRotateKeys: 100, SecretGenerateMinLen: 16,
			SecretGenerateMaxLen: 256, SecretGenerateDefLen: 32,
			AppSecretPathPrefix: "env-vars/", AsyncOperationPathPrefix: "/api/v1/operations/",
		},
	}
}

func buildAppEnvTestModule(t *testing.T, db *sql.DB) (*environmentmanagement.EnvironmentManagementModule, http.Handler, string) {
	t.Helper()
	tenantA := fmt.Sprintf("appenv-pg-%d", time.Now().UnixNano())
	mod := environmentmanagement.BuildModule(environmentmanagement.ModuleDeps{
		DB: db, Config: appEnvConfig(), IdempotencyMiddleware: middlewaretest.NewIdempotencyMiddleware(),
	})
	mux := http.NewServeMux()
	mod.RegisterRoutes(mux)
	return mod, apptest.As(mux, tenantA), tenantA
}

func cleanupAppEnvTenants(t *testing.T, db *sql.DB, tenants ...string) {
	t.Helper()
	t.Cleanup(func() {
		for _, tenant := range tenants {
			_ = execAppEnvTenantDelete(db, tenant)
		}
	})
}

func execAppEnvTenantDelete(db *sql.DB, tenant string) error {
	ctx := context.Background()
	tx, err := infradb.BeginFeatureTx(ctx, db, infradb.FeatureTxScope{
		Schema: "environment_management", Role: "svc_environment_management", TenantID: tenant,
	})
	if err == nil {
		for _, q := range []string{
			`DELETE FROM environment_management.app_env_variables WHERE tenant_id = $1`,
			`DELETE FROM environment_management.app_env_states WHERE tenant_id = $1`,
			`DELETE FROM environment_management.outbox WHERE tenant_ref = $1`,
		} {
			_, _ = tx.ExecContext(ctx, q, tenant)
		}
		_ = tx.Commit()
	}
	return deleteEnvSeedApp(ctx, db, tenant)
}

func deleteEnvSeedApp(ctx context.Context, db *sql.DB, tenant string) error {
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

func seedEnvTestApp(t *testing.T, db *sql.DB, tenantID, appID string) {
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
		tenantID, appID, "envapp-"+strings.TrimPrefix(appID, "app_")[:12],
	)
	if err != nil {
		t.Fatalf("seed app row: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit app row: %v", err)
	}
}

func envAppHexID(seed string) string {
	sum := sha256.Sum256([]byte(seed))
	return "app_" + hex.EncodeToString(sum[:13])
}

func doAppEnvReq(t *testing.T, h http.Handler, methodPath string, body any, hdrs map[string]string) *httptest.ResponseRecorder {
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
		req.Header.Set("Idempotency-Key", fmt.Sprintf("em-env-idem-%d", time.Now().UnixNano()))
	}
	for k, v := range hdrs {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func decodeAppEnv[T any](t *testing.T, rec *httptest.ResponseRecorder) envAPIEnvelope[T] {
	t.Helper()
	var env envAPIEnvelope[T]
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode envelope (%d): %v body=%s", rec.Code, err, rec.Body.String())
	}
	return env
}

func TestAppEnvVarsAndConfigPostgres_HTTPAndIsolation(t *testing.T) {
	db := openAppEnvDB(t)
	mod, h, tenantA := buildAppEnvTestModule(t, db)
	appID := envAppHexID(tenantA)
	env := envTestEnv{
		db: db, mod: mod, h: h, tenantA: tenantA, tenantB: tenantA + "-b",
		appID: appID, base: fmt.Sprintf("/api/v1/apps/%s/environments/staging", appID),
	}
	cleanupAppEnvTenants(t, db, env.tenantA, env.tenantB)

	assertAppEnvVarsHTTPCycle(t, env)
	assertAppEnvConfigAndRotateHTTP(t, env.h, env.base)
	assertAppEnvIsolationAndAppLookup(t, env)
	assertAppEnvServiceOptimisticAndRules(t, env.db, env.tenantA, env.appID)
}

func assertAppEnvVarsHTTPCycle(t *testing.T, env envTestEnv) {
	t.Helper()
	get0 := doAppEnvReq(t, env.h, "GET "+env.base+"/variables", nil, nil)
	if get0.Code != http.StatusOK || get0.Header().Get(constants.HeaderETag) != `"0"` {
		t.Fatalf("expected 200 ETag \"0\", got %d body=%s", get0.Code, get0.Body.String())
	}
	badJSON := doAppEnvReq(t, env.h, "PUT "+env.base+"/variables", map[string]any{"variables": []any{}, "unknown": true}, map[string]string{constants.HeaderIfMatch: `"0"`})
	if badJSON.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on unknown field, got %d", badJSON.Code)
	}
	put1 := doAppEnvReq(t, env.h, "PUT "+env.base+"/variables", map[string]any{
		"variables": []map[string]any{
			{"key": "LOG_LEVEL", "value": "info"},
			{"key": "API_KEY", "secret": true, "secretRef": "env-vars/staging/api-key"},
		},
	}, map[string]string{constants.HeaderIfMatch: `"0"`})
	list1 := decodeAppEnv[contracts.EnvVariableList](t, put1).Data
	if put1.Code != http.StatusOK || list1.Revision != 1 || !list1.PendingRedeploy || len(list1.Variables) != 2 {
		t.Fatalf("unexpected PUT variables result: %d %+v", put1.Code, list1)
	}
	assertSecretPlainValueNullInDB(t, env.db, env.tenantA, env.appID)
	assertDeleteVarHTTP(t, env.h, env.base)
}

func assertSecretPlainValueNullInDB(t *testing.T, db *sql.DB, tenantID, appID string) {
	t.Helper()
	ctx := context.Background()
	tx, err := infradb.BeginFeatureTx(ctx, db, infradb.FeatureTxScope{
		Schema: "environment_management", Role: "svc_environment_management", TenantID: tenantID,
	})
	if err != nil {
		t.Fatalf("begin check tx: %v", err)
	}
	defer func() { _ = tx.Rollback() }()
	var isSecret, masked bool
	var plain sql.NullString
	err = tx.QueryRowContext(ctx,
		`SELECT is_secret, masked, plain_value FROM environment_management.app_env_variables WHERE tenant_id = $1 AND app_id = $2 AND environment = 'staging' AND var_key = 'API_KEY'`,
		tenantID, appID,
	).Scan(&isSecret, &masked, &plain)
	if err != nil || !isSecret || !masked || plain.Valid {
		t.Fatalf("expected redacted secret row with NULL plain_value, got err=%v secret=%v masked=%v plainValid=%v", err, isSecret, masked, plain.Valid)
	}
}

func assertDeleteVarHTTP(t *testing.T, h http.Handler, base string) {
	t.Helper()
	del := doAppEnvReq(t, h, "DELETE "+base+"/variables/LOG_LEVEL", nil, map[string]string{constants.HeaderIfMatch: `"1"`})
	list2 := decodeAppEnv[contracts.EnvVariableList](t, del).Data
	if del.Code != http.StatusOK || list2.Revision != 2 || len(list2.Variables) != 1 || list2.Variables[0].Key != "API_KEY" {
		t.Fatalf("expected 200 rev 2 with only API_KEY, got %d %+v", del.Code, list2)
	}
	miss := doAppEnvReq(t, h, "DELETE "+base+"/variables/MISSING_KEY", nil, map[string]string{constants.HeaderIfMatch: `"2"`})
	if miss.Code != http.StatusNotFound {
		t.Fatalf("expected 404 deleting missing var, got %d body=%s", miss.Code, miss.Body.String())
	}
}

func assertAppEnvConfigAndRotateHTTP(t *testing.T, h http.Handler, base string) {
	t.Helper()
	cfg0 := doAppEnvReq(t, h, "GET "+base+"/config", nil, nil)
	if cfg0.Code != http.StatusOK || cfg0.Header().Get(constants.HeaderETag) != `"0"` {
		t.Fatalf("expected 200 config ETag \"0\", got %d", cfg0.Code)
	}
	patch1 := doAppEnvReq(t, h, "PATCH "+base+"/config", map[string]any{
		"requiresApproval": true, "autoRollbackOnFailure": true,
		"featureFlags": map[string]bool{"canary": true},
		"runtime":      map[string]any{"replicas": 3},
	}, map[string]string{constants.HeaderIfMatch: `"0"`})
	cfg1 := decodeAppEnv[contracts.EnvironmentConfig](t, patch1).Data
	if patch1.Code != http.StatusOK || cfg1.Revision != 1 || !cfg1.RequiresApproval || cfg1.Runtime == nil || cfg1.Runtime.Replicas != 3 {
		t.Fatalf("unexpected PATCH config: %d %+v", patch1.Code, cfg1)
	}
	rotMiss := doAppEnvReq(t, h, "POST "+base+"/variables/rotate", map[string]any{"keys": []string{"NOPE"}}, nil)
	if rotMiss.Code != http.StatusNotFound {
		t.Fatalf("expected 404 rotating unknown key, got %d body=%s", rotMiss.Code, rotMiss.Body.String())
	}
	rotUnavail := doAppEnvReq(t, h, "POST "+base+"/variables/rotate", map[string]any{"keys": []string{"API_KEY"}}, nil)
	if rotUnavail.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 rotating without secrets bridge, got %d body=%s", rotUnavail.Code, rotUnavail.Body.String())
	}
}

func assertAppEnvIsolationAndAppLookup(t *testing.T, env envTestEnv) {
	t.Helper()
	hdrB := map[string]string{constants.HeaderXTenantID: env.tenantB}
	listB := doAppEnvReq(t, env.h, "GET "+env.base+"/variables", nil, hdrB)
	if listB.Code != http.StatusOK || len(decodeAppEnv[contracts.EnvVariableList](t, listB).Data.Variables) != 0 {
		t.Fatalf("expected empty vars for tenant B, got %d body=%s", listB.Code, listB.Body.String())
	}
	delB := doAppEnvReq(t, env.h, "DELETE "+env.base+"/variables/API_KEY", nil, map[string]string{
		constants.HeaderXTenantID: env.tenantB, constants.HeaderIfMatch: `"0"`,
	})
	if delB.Code != http.StatusNotFound {
		t.Fatalf("expected 404 cross-tenant delete var, got %d", delB.Code)
	}
	env.mod.SetEnvAppLookupBridge(&pgEnvAppLookup{db: env.db})
	if miss := doAppEnvReq(t, env.h, "GET "+env.base+"/variables", nil, nil); miss.Code != http.StatusNotFound {
		t.Fatalf("expected 404 when AppLookup wired and app missing, got %d", miss.Code)
	}
	seedEnvTestApp(t, env.db, env.tenantA, env.appID)
	if ok := doAppEnvReq(t, env.h, "GET "+env.base+"/variables", nil, nil); ok.Code != http.StatusOK {
		t.Fatalf("expected 200 when AppLookup wired and app exists, got %d", ok.Code)
	}
}

func assertAppEnvServiceOptimisticAndRules(t *testing.T, db *sql.DB, tenantA, appID string) {
	t.Helper()
	repo := adapters.NewPostgresRegistryAdapter(db)
	regSvc := service.NewEnvironmentRegistryServiceWithDeps(repo, nil, adapters.SystemClock{}, adapters.UUIDGenerator{}, contracts.DefaultRegistrySettings())
	em := appEnvConfig().EnvironmentManagement
	regSvc.ConfigureAppEnv(repo, nil, nil, contracts.AppEnvParams{
		MaxVariables: em.MaxAppVariables, MaxVariableValueBytes: em.MaxVariableValueBytes,
		ReservedKeyPrefix: em.ReservedVarKeyPrefix, MaxFeatureFlags: em.MaxFeatureFlags, MaxRotateKeys: em.MaxRotateKeys,
	})
	ctx := context.Background()
	tgt := contracts.AppEnvTarget{TenantID: tenantA, ActorID: "tester", AppID: appID, Environment: "staging"}
	assertServiceStatus(t, "reserved prefix", func() error {
		_, err := regSvc.PutEnvVariablesForTenant(ctx, tgt, contracts.PutEnvVariablesRequest{Variables: []contracts.EnvVariableInput{{Key: "PLATFORM_FOO", Value: "1"}}})
		return err
	}, http.StatusUnprocessableEntity)
	assertServiceStatus(t, "stale If-Match config", func() error {
		_, err := regSvc.PatchAppEnvConfigIfMatch(ctx, tenantA, "tester", appID, service.AppEnvConfigPatchInput{
			Environment: "staging", IfMatch: `"999"`, Request: contracts.PatchEnvironmentConfigRequest{RequiresApproval: ptrBool(false)},
		})
		return err
	}, http.StatusPreconditionFailed)
	assertServiceStatus(t, "missing If-Match vars", func() error {
		cur, _ := regSvc.ListEnvVariables(ctx, tenantA, appID, "staging")
		_, err := regSvc.PutVariablesChecked(ctx, tgt, cur, "", contracts.PutEnvVariablesRequest{})
		return err
	}, http.StatusPreconditionRequired)
}

func assertServiceStatus(t *testing.T, label string, fn func() error, wantStatus int) {
	t.Helper()
	err := fn()
	appErr, ok := sharedErrors.AsApplicationError(err)
	if !ok || appErr.StatusCode != wantStatus {
		t.Fatalf("%s: expected HTTP %d, got err=%v", label, wantStatus, err)
	}
}

func ptrBool(v bool) *bool { return &v }
