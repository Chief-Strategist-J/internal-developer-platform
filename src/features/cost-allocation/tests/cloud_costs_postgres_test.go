/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CLOUD COSTS & BUDGETS POSTGRES + REST TEST SUITE (CA-20..22, DC-72)

 1. Purpose:
    - Real-PostgreSQL RLS isolation, CAS optimistic locking, and full 11-endpoint HTTP verification
    via costallocation.BuildModule + middlewaretest.As + middlewaretest.NewIdempotencyMiddleware.
    - Real HTTP upstream verification via httptest.NewServer for AWS Cost Explorer live fallback.
 2. Invariants:
    - Zero Fake/Mock/Stub/InMemory types; every function <= 28 total lines and <= 5 parameters.
    - Zero inline comments below package declaration.
*/

package tests

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	costallocation "internal-developer-platform/src/features/cost-allocation"
	"internal-developer-platform/src/features/cost-allocation/internal/contracts"
	"internal-developer-platform/src/features/cost-allocation/internal/infrastructure/adapters"
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/middleware/middlewaretest"
	"internal-developer-platform/src/shared/kernel"
	"internal-developer-platform/src/shared/types"
)

func loadCostAppConfig(t *testing.T, billingURL string) *config.AppConfig {
	t.Helper()
	cfg, err := config.LoadConfig("../../../../config/default.yaml")
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	cfg.AWS.CostExplorerEndpoint = billingURL
	return cfg
}

func seedCloudCostRow(t *testing.T, pool *sql.DB, rec contracts.CloudCostRecord) {
	t.Helper()
	tx, err := db.BeginFeatureTx(context.Background(), pool, db.FeatureTxScope{Schema: "cost_allocation", Role: "svc_cost_allocation", TenantID: rec.TenantID})
	if err != nil {
		t.Fatalf("begin seed tx: %v", err)
	}
	defer func() { _ = tx.Rollback() }()
	_, err = tx.ExecContext(context.Background(),
		`INSERT INTO cost_allocation.cloud_cost_records (tenant_id, id, usage_date, provider, account_id, connection_id, project_id, project_name, resource_id, provider_resource_id, resource_type, service_name, cost_minor, currency, export_source) VALUES ($1,$2,$3::date,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)`,
		rec.TenantID, rec.ID, rec.UsageDate, rec.Provider, rec.AccountID, rec.ConnectionID, rec.ProjectID, rec.ProjectName, rec.ResourceID, rec.ProviderResourceID, rec.ResourceType, rec.ServiceName, rec.CostMinor, rec.Currency, rec.ExportSource)
	if err != nil {
		t.Fatalf("insert cloud cost row: %v", err)
	}
	if err = tx.Commit(); err != nil {
		t.Fatalf("commit seed tx: %v", err)
	}
}

func cleanupCloudCostTenants(t *testing.T, pool *sql.DB, tenants ...string) {
	t.Helper()
	for _, tid := range tenants {
		tx, err := db.BeginFeatureTx(context.Background(), pool, db.FeatureTxScope{Schema: "cost_allocation", Role: "svc_cost_allocation", TenantID: tid})
		if err != nil {
			continue
		}
		_, _ = tx.ExecContext(context.Background(), `DELETE FROM cost_allocation.cloud_budgets WHERE tenant_id = $1`, tid)
		_, _ = tx.ExecContext(context.Background(), `DELETE FROM cost_allocation.cloud_cost_records WHERE tenant_id = $1`, tid)
		_ = tx.Commit()
	}
}

func seedTenantSampleCosts(t *testing.T, pool *sql.DB, tenantID, today, prevDay string) {
	t.Helper()
	seedCloudCostRow(t, pool, contracts.CloudCostRecord{
		ID: "ccr-aws-" + randomSuffix(), TenantID: tenantID, UsageDate: today, Provider: "AWS",
		AccountID: "123456789012", ConnectionID: "conn_aws_1", ProjectID: "proj_orders", ProjectName: "orders",
		ResourceID: "cres_1", ProviderResourceID: "i-0abc123", ResourceType: "EC2_INSTANCE", ServiceName: "AmazonEC2",
		CostMinor: 12500, Currency: "USD", ExportSource: contracts.ExportSourceAWSCUR,
	})
	seedCloudCostRow(t, pool, contracts.CloudCostRecord{
		ID: "ccr-gcp-" + randomSuffix(), TenantID: tenantID, UsageDate: today, Provider: "GCP",
		AccountID: "012345-6789AB-CDEF01", ConnectionID: "conn_gcp_1", ProjectID: "proj_orders", ProjectName: "orders",
		ResourceID: "cres_2", ProviderResourceID: "gke-orders", ResourceType: "GKE_CLUSTER", ServiceName: "Kubernetes Engine",
		CostMinor: 7500, Currency: "USD", ExportSource: contracts.ExportSourceGCP,
	})
	seedCloudCostRow(t, pool, contracts.CloudCostRecord{
		ID: "ccr-prev-" + randomSuffix(), TenantID: tenantID, UsageDate: prevDay, Provider: "AWS",
		AccountID: "123456789012", ConnectionID: "conn_aws_1", ProjectID: "proj_orders", ProjectName: "orders",
		ResourceID: "cres_1", ProviderResourceID: "i-0abc123", ResourceType: "EC2_INSTANCE", ServiceName: "AmazonEC2",
		CostMinor: 10000, Currency: "USD", ExportSource: contracts.ExportSourceAWSCUR,
	})
}

func buildCloudModuleMux(t *testing.T, pool *sql.DB, cfg *config.AppConfig) http.Handler {
	t.Helper()
	mux := http.NewServeMux()
	mod := costallocation.BuildModule(costallocation.ModuleDeps{
		DB:                    pool,
		Config:                cfg,
		IdempotencyMiddleware: middlewaretest.NewIdempotencyMiddleware(),
	})
	mod.RegisterRoutes(mux)
	return middlewaretest.As(mux)
}

func doCloudReq(h http.Handler, method, path, tenant string, body any) (*httptest.ResponseRecorder, types.ApiResponse) {
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("X-Tenant-Id", tenant)
	req.Header.Set("X-Request-Id", "req-cloud-1")
	if method != http.MethodGet {
		req.Header.Set("Idempotency-Key", "idem-"+randomSuffix())
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var env types.ApiResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &env)
	return rec, env
}

type cloudMutateReq struct {
	method  string
	path    string
	tenant  string
	ifMatch string
	idemKey string
	body    any
}

func doCloudMutate(h http.Handler, r cloudMutateReq) *httptest.ResponseRecorder {
	var buf bytes.Buffer
	if r.body != nil {
		_ = json.NewEncoder(&buf).Encode(r.body)
	}
	req := httptest.NewRequest(r.method, r.path, &buf)
	req.Header.Set("X-Tenant-Id", r.tenant)
	if r.ifMatch != "" {
		req.Header.Set("If-Match", r.ifMatch)
	}
	if r.idemKey != "" {
		req.Header.Set("Idempotency-Key", r.idemKey)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestCloudCosts_PostgresAdapterRLSAndBudgetCAS(t *testing.T) {
	pool := openDatabase(t)
	suf := randomSuffix()
	tA, tB := "ca-cloud-a-"+suf, "ca-cloud-b-"+suf
	t.Cleanup(func() { cleanupCloudCostTenants(t, pool, tA, tB) })
	today := time.Now().UTC().Format("2006-01-02")
	prev := time.Now().UTC().AddDate(0, 0, -2).Format("2006-01-02")
	seedTenantSampleCosts(t, pool, tA, today, prev)
	repo := adapters.NewPostgresCloudCostAdapter(pool)
	recsA, err := repo.ListCloudCostRecords(context.Background(), tA, today, today, "")
	if err != nil || len(recsA) != 2 {
		t.Fatalf("expected 2 tenantA records, got len=%d err=%v", len(recsA), err)
	}
	recsB, err := repo.ListCloudCostRecords(context.Background(), tB, today, today, "")
	if err != nil || len(recsB) != 0 {
		t.Fatalf("expected 0 tenantB records under RLS, got len=%d err=%v", len(recsB), err)
	}
	verifyBudgetAdapterCAS(t, repo, tA, tB, suf)
}

func verifyBudgetAdapterCAS(t *testing.T, repo *adapters.PostgresCloudCostAdapter, tA, tB, suf string) {
	t.Helper()
	ctx := context.Background()
	b, err := repo.CreateCloudBudget(ctx, contracts.BudgetRecord{
		TenantID: tA, BudgetID: "cbud_" + suf, Name: "monthly-" + suf,
		Scope: contracts.BudgetScope{Type: "TENANT"}, AmountMinor: 50000, Currency: "USD", Period: "MONTHLY",
		Thresholds: []contracts.BudgetThreshold{{Percent: 80, Action: "NOTIFY"}}, Status: contracts.BudgetStatusOK,
	})
	if err != nil || b.Version != 1 {
		t.Fatalf("create budget failed: ver=%d err=%v", b.Version, err)
	}
	if _, err = repo.GetCloudBudget(ctx, tB, b.BudgetID); portKind(err) != kernel.PortErrorNotFound {
		t.Fatalf("tenantB must not read tenantA budget, got %v", err)
	}
	b.AmountMinor = 60000
	if _, err = repo.UpdateCloudBudget(ctx, b, 99); portKind(err) != kernel.PortErrorConflict {
		t.Fatalf("stale CAS update must conflict, got %v", err)
	}
	verifyBudgetAdapterDeleteCAS(t, repo, tA, b)
}

func verifyBudgetAdapterDeleteCAS(t *testing.T, repo *adapters.PostgresCloudCostAdapter, tA string, b contracts.BudgetRecord) {
	t.Helper()
	ctx := context.Background()
	updated, err := repo.UpdateCloudBudget(ctx, b, 1)
	if err != nil || updated.Version != 2 {
		t.Fatalf("CAS update failed: ver=%d err=%v", updated.Version, err)
	}
	if err = repo.DeleteCloudBudget(ctx, tA, b.BudgetID, 1); portKind(err) != kernel.PortErrorConflict {
		t.Fatalf("stale CAS delete must conflict, got %v", err)
	}
	if err = repo.DeleteCloudBudget(ctx, tA, b.BudgetID, 2); err != nil {
		t.Fatalf("CAS delete failed: %v", err)
	}
}

func TestCloudCosts_ModuleHTTPReadEndpoints(t *testing.T) {
	pool := openDatabase(t)
	suf := randomSuffix()
	tenant := "ca-http-r-" + suf
	t.Cleanup(func() { cleanupCloudCostTenants(t, pool, tenant) })
	now := time.Now().UTC()
	today, prev := now.Format("2006-01-02"), now.AddDate(0, 0, -2).Format("2006-01-02")
	seedTenantSampleCosts(t, pool, tenant, today, prev)
	h := buildCloudModuleMux(t, pool, loadCostAppConfig(t, ""))
	assertOverviewAndDimensions(t, h, tenant, today)
	assertTrendsAndForecasts(t, h, tenant, today)
}

func assertOverviewAndDimensions(t *testing.T, h http.Handler, tenant, today string) {
	t.Helper()
	q := "?from=" + today + "&to=" + today
	rec, env := doCloudReq(h, http.MethodGet, "/api/v1/cloud-costs/overview"+q, tenant, nil)
	if rec.Code != http.StatusOK || !env.Success {
		t.Fatalf("overview failed: %d %s", rec.Code, rec.Body.String())
	}
	raw, _ := json.Marshal(env.Data)
	var ov contracts.CloudCostOverview
	_ = json.Unmarshal(raw, &ov)
	if ov.TotalCost.Amount != "200.00" || len(ov.ByProvider) != 2 {
		t.Fatalf("unexpected overview total/providers: %+v", ov)
	}
	for _, p := range []string{"/api/v1/cloud-costs/accounts", "/api/v1/cloud-costs/projects", "/api/v1/cloud-costs/resources", "/api/v1/cloud-costs/services"} {
		r, _ := doCloudReq(h, http.MethodGet, p+q, tenant, nil)
		if r.Code != http.StatusOK {
			t.Fatalf("%s returned %d: %s", p, r.Code, r.Body.String())
		}
	}
}

func assertTrendsAndForecasts(t *testing.T, h http.Handler, tenant, today string) {
	t.Helper()
	q := "?from=" + today + "&to=" + today + "&granularity=DAILY"
	if r, _ := doCloudReq(h, http.MethodGet, "/api/v1/cloud-costs/trends"+q, tenant, nil); r.Code != http.StatusOK {
		t.Fatalf("trends failed: %d %s", r.Code, r.Body.String())
	}
	if r, _ := doCloudReq(h, http.MethodGet, "/api/v1/cloud-costs/forecasts?horizonDays=7", tenant, nil); r.Code != http.StatusOK {
		t.Fatalf("forecasts failed: %d %s", r.Code, r.Body.String())
	}
	if r, _ := doCloudReq(h, http.MethodGet, "/api/v1/cloud-costs/forecasts?horizonDays=999", tenant, nil); r.Code != http.StatusBadRequest {
		t.Fatalf("invalid horizonDays must return 400, got %d", r.Code)
	}
}

func TestCloudCosts_ModuleHTTPBudgetLifecycle(t *testing.T) {
	pool := openDatabase(t)
	suf := randomSuffix()
	tA, tB := "ca-http-ba-"+suf, "ca-http-bb-"+suf
	t.Cleanup(func() { cleanupCloudCostTenants(t, pool, tA, tB) })
	h := buildCloudModuleMux(t, pool, loadCostAppConfig(t, ""))
	reqBody := contracts.CreateBudgetRequest{
		Name: "prod-cap-" + suf, Scope: contracts.BudgetScope{Type: "TENANT"},
		Amount: contracts.CloudMoney{Amount: "500.00", Currency: "USD"}, Period: "MONTHLY",
		Thresholds: []contracts.BudgetThreshold{{Percent: 80, Action: "NOTIFY"}},
	}
	key := "bkey-" + suf
	rec1 := doCloudMutate(h, cloudMutateReq{method: http.MethodPost, path: "/api/v1/cloud-costs/budgets", tenant: tA, idemKey: key, body: reqBody})
	if rec1.Code != http.StatusCreated || rec1.Header().Get("ETag") != `"1"` {
		t.Fatalf("create budget failed: %d etag=%q %s", rec1.Code, rec1.Header().Get("ETag"), rec1.Body.String())
	}
	rec2 := doCloudMutate(h, cloudMutateReq{method: http.MethodPost, path: "/api/v1/cloud-costs/budgets", tenant: tA, idemKey: key, body: reqBody})
	if rec2.Code != http.StatusCreated || rec2.Body.String() != rec1.Body.String() {
		t.Fatalf("idempotent replay mismatch: %d", rec2.Code)
	}
	var env types.ApiResponse
	_ = json.Unmarshal(rec1.Body.Bytes(), &env)
	raw, _ := json.Marshal(env.Data)
	var created contracts.CloudBudget
	_ = json.Unmarshal(raw, &created)
	verifyBudgetPatchAndDelete(t, h, tA, tB, created.BudgetID)
}

func verifyBudgetPatchAndDelete(t *testing.T, h http.Handler, tA, tB, budgetID string) {
	t.Helper()
	path := "/api/v1/cloud-costs/budgets/" + budgetID
	if r, _ := doCloudReq(h, http.MethodGet, "/api/v1/cloud-costs/budgets", tA, nil); r.Code != http.StatusOK {
		t.Fatalf("list budgets: %d", r.Code)
	}
	if r := doCloudMutate(h, cloudMutateReq{method: http.MethodPatch, path: path, tenant: tA, idemKey: "p1-" + budgetID, body: map[string]any{"name": "nop"}}); r.Code != http.StatusPreconditionRequired {
		t.Fatalf("missing If-Match must be 428, got %d", r.Code)
	}
	if r := doCloudMutate(h, cloudMutateReq{method: http.MethodPatch, path: path, tenant: tA, ifMatch: `"9"`, idemKey: "p2-" + budgetID, body: map[string]any{"name": "nop"}}); r.Code != http.StatusPreconditionFailed {
		t.Fatalf("stale If-Match must be 412, got %d", r.Code)
	}
	up := doCloudMutate(h, cloudMutateReq{method: http.MethodPatch, path: path, tenant: tA, ifMatch: `"1"`, idemKey: "p3-" + budgetID, body: map[string]any{"name": "renamed-" + budgetID}})
	if up.Code != http.StatusOK || up.Header().Get("ETag") != `"2"` {
		t.Fatalf("patch failed: %d etag=%q %s", up.Code, up.Header().Get("ETag"), up.Body.String())
	}
	if r := doCloudMutate(h, cloudMutateReq{method: http.MethodDelete, path: path, tenant: tB, ifMatch: `"2"`, idemKey: "d1-" + budgetID}); r.Code != http.StatusNotFound {
		t.Fatalf("cross-tenant delete must be 404, got %d", r.Code)
	}
	if r := doCloudMutate(h, cloudMutateReq{method: http.MethodDelete, path: path, tenant: tA, ifMatch: `"2"`, idemKey: "d2-" + budgetID}); r.Code != http.StatusNoContent {
		t.Fatalf("delete failed: %d %s", r.Code, r.Body.String())
	}
}

func TestCloudCosts_LiveBillingHTTPFallback(t *testing.T) {
	pool := openDatabase(t)
	today := time.Now().UTC().Format("2006-01-02")
	tenant := "ca-live-http-" + randomSuffix()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"records": []contracts.CloudCostRecord{{
			ID: "live-1", TenantID: tenant, UsageDate: today, Provider: "AWS", AccountID: "999900001111",
			ServiceName: "AmazonS3", CostMinor: 4200, Currency: "USD", ExportSource: contracts.ExportSourceAWSCUR,
		}}})
	}))
	defer srv.Close()
	h := buildCloudModuleMux(t, pool, loadCostAppConfig(t, srv.URL))
	rec, env := doCloudReq(h, http.MethodGet, "/api/v1/cloud-costs/overview?from="+today+"&to="+today+"&provider=AWS", tenant, nil)
	if rec.Code != http.StatusOK || !env.Success {
		t.Fatalf("live billing overview failed: %d %s", rec.Code, rec.Body.String())
	}
	raw, _ := json.Marshal(env.Data)
	var ov contracts.CloudCostOverview
	_ = json.Unmarshal(raw, &ov)
	if ov.TotalCost.Amount != "42.00" {
		t.Fatalf("expected live billing amount 42.00, got %+v", ov.TotalCost)
	}
}
