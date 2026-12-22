/*
ALGORITHM & ARCHITECTURE BLUEPRINT: POLICY-AS-CODE TERRAFORM PLAN POLICY CHECK POSTGRES TESTS (V.3 role 12)

 1. Role:
    - Exercises POST /api/v1/terraform/plans/{planId}/policy-check against real PostgreSQL
    (policy_as_code.policies, terraform_plan_checks, outbox, FORCE RLS) via BuildModule,
    REST Router/Handler, IdempotencyMiddleware, and middlewaretest.
 2. Invariants:
    - Every function <= 28 total lines; <= 5 parameters; zero comments below package line.
    - Zero Fake/Mock/Stub/InMemory types; zero cross-feature imports.
*/
package tests

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	policyascode "internal-developer-platform/src/features/policy-as-code"
	"internal-developer-platform/src/features/policy-as-code/internal/contracts"
	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/middleware/middlewaretest"
	"internal-developer-platform/src/shared/constants"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

type tfpBridgeFunc func(ctx context.Context, tenantID, planID string) (policyascode.TFPPlanInput, error)

func (f tfpBridgeFunc) GetTerraformPlan(ctx context.Context, tenantID, planID string) (policyascode.TFPPlanInput, error) {
	return f(ctx, tenantID, planID)
}

func seedTFPPolicyRow(t *testing.T, pool *sql.DB, tenantID, state, ruleExpr string) string {
	t.Helper()
	id := uuid.NewString()
	now := time.Now().UTC()
	err := runPolicyFeatureTx(pool, tenantID, func(tx *sql.Tx) error {
		_, execErr := tx.Exec(
			`INSERT INTO policy_as_code.policies (id, public_id, tenant_id, source, external_id, correlation_id, name, description, enforcement_point, severity, lifecycle_state, rule_expression, exceptable, detection_pair, version, created_at, updated_at) VALUES ($1,$2,$3,'API',$4,$5,$6,'tfp test','TFP','HIGH',$7,$8,false,'tfp-det',1,$9,$9)`,
			id, uniqueName("POL-TFP"), tenantID, uniqueName("TFP-EXT"), uuid.NewString(), "TFP Rule "+state, state, ruleExpr, now,
		)
		return execErr
	})
	if err != nil {
		t.Fatalf("seed TFP policy: %v", err)
	}
	return id
}

func runPolicyFeatureTx(pool *sql.DB, tenantID string, fn func(*sql.Tx) error) error {
	tx, err := db.BeginFeatureTx(context.Background(), pool, db.FeatureTxScope{
		Schema: "policy_as_code", Role: "svc_policy_as_code", TenantID: tenantID,
	})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func postTFPCheck(t *testing.T, mux http.Handler, tenant, planID, idemKey string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/terraform/plans/"+planID+"/policy-check", nil)
	req.Header.Set(constants.HeaderXTenantID, tenant)
	if idemKey != "" {
		req.Header.Set("Idempotency-Key", idemKey)
	}
	rec := httptest.NewRecorder()
	middlewaretest.As(mux).ServeHTTP(rec, req)
	return rec
}

func countTFPCheckAndOutbox(t *testing.T, pool *sql.DB, tenantID, planID string) (int, int) {
	t.Helper()
	var checks, outbox int
	err := runPolicyFeatureTx(pool, tenantID, func(tx *sql.Tx) error {
		if err := tx.QueryRow(`SELECT COUNT(*) FROM policy_as_code.terraform_plan_checks WHERE tenant_id = $1 AND plan_id = $2`, tenantID, planID).Scan(&checks); err != nil {
			return err
		}
		return tx.QueryRow(`SELECT COUNT(*) FROM policy_as_code.outbox WHERE tenant_id = $1 AND event_type = 'policy-as-code.tfp.checked.v1'`, tenantID).Scan(&outbox)
	})
	if err != nil {
		t.Fatalf("count TFP check/outbox: %v", err)
	}
	return checks, outbox
}

func newTFPTestModule(t *testing.T) (*sql.DB, *policyascode.PolicyAsCodeModule, *http.ServeMux, string) {
	t.Helper()
	pool := openDatabase(t)
	mod := policyascode.BuildModule(policyascode.ModuleDeps{
		DB:                    pool,
		IdempotencyMiddleware: middlewaretest.NewIdempotencyMiddleware(),
	})
	mux := http.NewServeMux()
	mod.RegisterRoutes(mux)
	return pool, mod, mux, uniqueName("tenant-tfp")
}

func TestTFPPolicyCheck_UnwiredMissingAndLifecycleErrors(t *testing.T) {
	_, mod, mux, tenant := newTFPTestModule(t)
	if rec := postTFPCheck(t, mux, tenant, "pln_1", ""); rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 when Idempotency-Key missing, got %d", rec.Code)
	}
	if rec := postTFPCheck(t, mux, tenant, "pln_1", "k-"+uuid.NewString()); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 when plan bridge unwired, got %d (%s)", rec.Code, rec.Body.String())
	}
	mod.SetTerraformPlanBridge(tfpBridgeFunc(func(_ context.Context, _, planID string) (policyascode.TFPPlanInput, error) {
		switch planID {
		case "pln_sup":
			return policyascode.TFPPlanInput{PlanID: planID, Superseded: true}, nil
		case "pln_exp":
			return policyascode.TFPPlanInput{PlanID: planID, Expired: true}, nil
		default:
			return policyascode.TFPPlanInput{}, sharedErrors.NewNotFoundError("plan not found")
		}
	}))
	verifyTFPErrorStatuses(t, mux, tenant)
}

func verifyTFPErrorStatuses(t *testing.T, mux http.Handler, tenant string) {
	t.Helper()
	cases := []struct {
		planID string
		want   int
	}{
		{"bad!plan", http.StatusBadRequest},
		{"pln_missing", http.StatusNotFound},
		{"pln_sup", http.StatusConflict},
		{"pln_exp", http.StatusGone},
	}
	for _, tc := range cases {
		rec := postTFPCheck(t, mux, tenant, tc.planID, "k-"+uuid.NewString())
		if rec.Code != tc.want {
			t.Fatalf("plan %s: want %d, got %d (%s)", tc.planID, tc.want, rec.Code, rec.Body.String())
		}
	}
}

func TestTFPPolicyCheck_PostgresEvaluationPersistenceAndReplay(t *testing.T) {
	pool, mod, mux, tenant := newTFPTestModule(t)
	otherTenant := uniqueName("tenant-tfp-other")
	seedTFPPolicyRow(t, pool, tenant, "DENY", "public_ssh")
	seedTFPPolicyRow(t, pool, otherTenant, "DENY", "encrypt")
	mod.SetTerraformPlanBridge(tfpBridgeFunc(func(_ context.Context, tid, planID string) (policyascode.TFPPlanInput, error) {
		if planID == "pln_safe" {
			return policyascode.TFPPlanInput{PlanID: planID, TenantID: tid, Resources: []policyascode.TFPResourceInput{{Address: "aws_s3_bucket.b", Attributes: map[string]string{"encrypted": "false"}}}}, nil
		}
		return policyascode.TFPPlanInput{PlanID: planID, TenantID: tid, Resources: []policyascode.TFPResourceInput{{Address: "aws_security_group.ssh", Attributes: map[string]string{"cidr_blocks": "0.0.0.0/0", "from_port": "22"}}}}, nil
	}))
	verifyTFPPassedAndFailedOutcomes(t, pool, mod, mux, tenant)
}

func verifyTFPPassedAndFailedOutcomes(t *testing.T, pool *sql.DB, mod *policyascode.PolicyAsCodeModule, mux http.Handler, tenant string) {
	t.Helper()
	passRec := postTFPCheck(t, mux, tenant, "pln_safe", "k-"+uuid.NewString())
	passRes := decodeTFPResult(t, passRec)
	if passRes.Status != "PASSED" || len(passRes.Results) != 1 || passRes.Results[0].Outcome != "PASS" {
		t.Fatalf("expected PASSED with 1 PASS item (tenant isolated), got %+v", passRes)
	}
	failKey := "k-" + uuid.NewString()
	failRes := decodeTFPResult(t, postTFPCheck(t, mux, tenant, "pln_bad", failKey))
	if failRes.Status != "FAILED" || !failRes.Results[0].Blocking {
		t.Fatalf("expected FAILED blocking result, got %+v", failRes)
	}
	replayRes := decodeTFPResult(t, postTFPCheck(t, mux, tenant, "pln_bad", failKey))
	if replayRes.Status != failRes.Status || len(replayRes.Results) != len(failRes.Results) {
		t.Fatalf("idempotent replay mismatch: %+v vs %+v", replayRes, failRes)
	}
	checks, outbox := countTFPCheckAndOutbox(t, pool, tenant, "pln_bad")
	if checks != 1 || outbox < 2 {
		t.Fatalf("expected 1 persisted check and >=2 outbox rows, got checks=%d outbox=%d", checks, outbox)
	}
	bridgeOut, err := mod.TFPCheckBridge().CheckPlanPolicies(context.Background(), tenant, "pln_bad")
	if err != nil || bridgeOut.Status != "FAILED" {
		t.Fatalf("TFPCheckBridge failed: %+v err=%v", bridgeOut, err)
	}
}

func decodeTFPResult(t *testing.T, rec *httptest.ResponseRecorder) contracts.PolicyCheckResult {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("want 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var env struct {
		Success bool                        `json:"success"`
		Data    contracts.PolicyCheckResult `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil || !env.Success {
		t.Fatalf("decode envelope: %v (%s)", err, rec.Body.String())
	}
	return env.Data
}
