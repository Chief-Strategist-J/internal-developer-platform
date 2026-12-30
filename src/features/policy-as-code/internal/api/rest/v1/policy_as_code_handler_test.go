/*
ALGORITHM & ARCHITECTURE BLUEPRINT: POLICY-AS-CODE REST HANDLER TESTS

1. Architecture Role:
  - Verifies HTTP REST endpoints for the Policy-as-Code API.
  - Tests CreatePolicy, GetPolicy, ListPolicies, TransitionLifecycle, RequestException, and EvaluateAdmission.
  - Asserts ApiResponse envelope compliance, status codes, and error formatting.
  - Zero inline comments inside function bodies.
*/
package restv1

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"internal-developer-platform/src/app/apptest"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"testing"
	"time"

	_ "github.com/lib/pq"

	"internal-developer-platform/src/features/policy-as-code/internal/contracts"
	"internal-developer-platform/src/features/policy-as-code/internal/domain/workflows"
	"internal-developer-platform/src/features/policy-as-code/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/policy-as-code/internal/service"
	"internal-developer-platform/src/shared/constants"
)

func openDatabase(t *testing.T) *sql.DB {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL is not set")
	}
	pool, err := sql.Open("postgres", url)
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	t.Cleanup(func() { _ = pool.Close() })
	if err := pool.Ping(); err != nil {
		t.Fatalf("ping database: %v", err)
	}
	return pool
}

func uniqueName(base string) string {
	return base + "-" + strconv.FormatInt(time.Now().UnixNano(), 36)
}

func setupTestPolicyHandler(t *testing.T) *PolicyAsCodeHandler {
	repo := adapters.NewPostgresPolicyRepositoryAdapter(openDatabase(t))
	svc := service.NewPolicyAsCodeService(repo)
	return NewPolicyAsCodeHandler(svc)
}

func TestPolicyHttpCreateAndGet(t *testing.T) {
	handler := setupTestPolicyHandler(t)
	tenantID := uniqueName("tenant-dev")

	policyPayload := CreatePolicyInput{
		PublicID:         uniqueName("pol_public_01"),
		ExternalID:       "SEC-01",
		Name:             "Restricted Pod Security",
		Description:      "Disallow privileged containers",
		Severity:         contracts.SeverityHigh,
		EnforcementPoint: contracts.EnforcementPointCEL,
		RuleExpression:   "privileged == false",
		Exceptable:       true,
		DetectionPair:    "DET-01",
		Source:           contracts.PolicySourceAPI,
	}

	body, err := json.Marshal(policyPayload)
	if err != nil {
		t.Fatalf("failed to marshal policy: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/v1/policies", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(constants.HeaderXTenantID, tenantID)

	rec := httptest.NewRecorder()
	apptest.As(http.HandlerFunc(handler.CreatePolicy)).ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected HTTP 201 Created, got %d. Body: %s", rec.Code, rec.Body.String())
	}

	var resp struct {
		Success bool                   `json:"success"`
		Data    contracts.PolicyRecord `json:"data"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("failed to decode response envelope: %v", err)
	}
	if !resp.Success {
		t.Errorf("expected success: true in envelope")
	}
	policyID := resp.Data.ID

	getReq := httptest.NewRequest(http.MethodGet, "/api/v1/policies/"+policyID+"?tenantId="+tenantID, nil)
	getRec := httptest.NewRecorder()
	apptest.As(http.HandlerFunc(handler.GetPolicy)).ServeHTTP(getRec, getReq)

	if getRec.Code != http.StatusOK {
		t.Fatalf("expected HTTP 200 OK, got %d. Body: %s", getRec.Code, getRec.Body.String())
	}
}

func TestPolicyHttpTransitionLifecycle(t *testing.T) {
	handler := setupTestPolicyHandler(t)
	tenantID := uniqueName("tenant-dev")

	policyPayload := CreatePolicyInput{
		ExternalID:       "SEC-02",
		Name:             "Non-root Policy",
		Description:      "Require runAsNonRoot",
		Severity:         contracts.SeverityMedium,
		EnforcementPoint: contracts.EnforcementPointCEL,
		RuleExpression:   "runAsNonRoot == true",
		Exceptable:       true,
		DetectionPair:    "DET-02",
		Source:           contracts.PolicySourceAPI,
	}
	body, _ := json.Marshal(policyPayload)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/policies", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(constants.HeaderXTenantID, tenantID)
	rec := httptest.NewRecorder()
	apptest.As(http.HandlerFunc(handler.CreatePolicy)).ServeHTTP(rec, req)
	var createdResp struct {
		Data contracts.PolicyRecord `json:"data"`
	}
	_ = json.NewDecoder(rec.Body).Decode(&createdResp)
	policyID := createdResp.Data.ID

	transitionPayload := LifecycleTransitionRequest{
		Event:            "PROMOTE_TO_CI_ONLY",
		ActiveViolations: 0,
	}
	tBody, _ := json.Marshal(transitionPayload)
	tReq := httptest.NewRequest(http.MethodPost, "/api/v1/policies/"+policyID+"/lifecycle?tenantId="+tenantID, bytes.NewReader(tBody))
	tReq.Header.Set("Content-Type", "application/json")
	tRec := httptest.NewRecorder()
	apptest.As(http.HandlerFunc(handler.TransitionLifecycle)).ServeHTTP(tRec, tReq)

	if tRec.Code != http.StatusOK {
		t.Fatalf("expected HTTP 200 OK, got %d. Body: %s", tRec.Code, tRec.Body.String())
	}
}

func TestPolicyHttpAdmissionEvaluation(t *testing.T) {
	handler := setupTestPolicyHandler(t)
	tenantID := uniqueName("tenant-admission")

	pBody, _ := json.Marshal(CreatePolicyInput{
		ExternalID:       "SEC-09",
		Name:             "No Privileged Pods",
		Description:      "Privileged pods forbidden",
		Severity:         contracts.SeverityCritical,
		EnforcementPoint: contracts.EnforcementPointCEL,
		LifecycleState:   contracts.LifecycleDeny,
		RuleExpression:   "privileged == false",
		DetectionPair:    "DET-ADM-01",
		Source:           contracts.PolicySourceAPI,
	})
	pReq := httptest.NewRequest(http.MethodPost, "/api/v1/policies", bytes.NewReader(pBody))
	pReq.Header.Set("Content-Type", "application/json")
	pReq.Header.Set(constants.HeaderXTenantID, tenantID)
	pRec := httptest.NewRecorder()
	apptest.As(http.HandlerFunc(handler.CreatePolicy)).ServeHTTP(pRec, pReq)
	if pRec.Code != http.StatusCreated {
		t.Fatalf("failed to create policy: %d", pRec.Code)
	}

	evaluate := func(body map[string]any) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(body)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/policies/admission/evaluate", bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		apptest.As(http.HandlerFunc(handler.EvaluateAdmission)).ServeHTTP(rec, req)
		return rec
	}
	body := map[string]any{"tenantId": tenantID, "namespace": "payments-prod", "workloadId": "w-payment-api", "resourceJson": `{"privileged":true}`}

	rec := evaluate(body)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected HTTP 200 OK for DENY verdict (policy decision in body), got %d", rec.Code)
	}
	var resp struct {
		Data workflows.AdmissionVerdict `json:"data"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("failed to decode response envelope: %v", err)
	}
	if resp.Data.Allowed {
		t.Errorf("expected the tenant's DENY policy to reject the workload")
	}

	body["policies"] = []contracts.PolicyRecord{}
	if rec := evaluate(body); rec.Code != http.StatusBadRequest {
		t.Errorf("expected caller-supplied policies to be refused with 400, got %d", rec.Code)
	}
}

func TestPolicyHttpViolationsAndAuditScan(t *testing.T) {
	handler := setupTestPolicyHandler(t)
	tenantID := uniqueName("tenant-scan-01")

	createPayload := CreatePolicyInput{
		ExternalID:       "SEC-SCAN-01",
		Name:             "Audit Scan Policy",
		Description:      "Detect privileged containers in audit scan",
		Severity:         contracts.SeverityCritical,
		EnforcementPoint: contracts.EnforcementPointCEL,
		LifecycleState:   contracts.LifecycleDeny,
		RuleExpression:   "privileged == false",
		Exceptable:       true,
		DetectionPair:    "DET-SCAN-01",
		Source:           contracts.PolicySourceAPI,
	}

	pBody, _ := json.Marshal(createPayload)
	pReq := httptest.NewRequest(http.MethodPost, "/api/v1/policies", bytes.NewReader(pBody))
	pReq.Header.Set("Content-Type", "application/json")
	pReq.Header.Set(constants.HeaderXTenantID, tenantID)
	pRec := httptest.NewRecorder()
	apptest.As(http.HandlerFunc(handler.CreatePolicy)).ServeHTTP(pRec, pReq)
	if pRec.Code != http.StatusCreated {
		t.Fatalf("failed to create policy: %d", pRec.Code)
	}
	var createdEnv struct {
		Data contracts.PolicyRecord `json:"data"`
	}
	_ = json.NewDecoder(pRec.Body).Decode(&createdEnv)
	policyPayload := createdEnv.Data
	policyID := policyPayload.ID

	auditInput := workflows.AuditScanInput{
		TenantID: tenantID,
		Workloads: []workflows.WorkloadManifest{
			{
				Namespace:    "orders-prod",
				WorkloadID:   "w-orders-api",
				ResourceJSON: `{"privileged":true}`,
			},
		},
		Policies:  []contracts.PolicyRecord{policyPayload},
		Timestamp: time.Now().UTC(),
	}

	scanBody, _ := json.Marshal(auditInput)
	scanReq := httptest.NewRequest(http.MethodPost, "/api/v1/policies/audit-scan", bytes.NewReader(scanBody))
	scanReq.Header.Set("Content-Type", "application/json")
	scanRec := httptest.NewRecorder()
	apptest.As(http.HandlerFunc(handler.ExecuteAuditScan)).ServeHTTP(scanRec, scanReq)

	if scanRec.Code != http.StatusOK {
		t.Fatalf("expected HTTP 200 OK for audit scan, got: %d", scanRec.Code)
	}

	listReq := httptest.NewRequest(http.MethodGet, "/api/v1/policies/"+policyID+"/violations?tenantId="+tenantID, nil)
	listRec := httptest.NewRecorder()
	apptest.As(http.HandlerFunc(handler.ListViolations)).ServeHTTP(listRec, listReq)

	if listRec.Code != http.StatusOK {
		t.Fatalf("expected HTTP 200 OK for list violations, got: %d", listRec.Code)
	}

	var listResp struct {
		Success bool                              `json:"success"`
		Data    []contracts.PolicyViolationRecord `json:"data"`
	}
	if err := json.NewDecoder(listRec.Body).Decode(&listResp); err != nil {
		t.Fatalf("failed to decode list violations response: %v", err)
	}
	if len(listResp.Data) != 1 {
		t.Fatalf("expected 1 violation in list, got: %d", len(listResp.Data))
	}

	viol := listResp.Data[0]
	resolvePayload := ResolveViolationRequest{Version: viol.Version}
	rBody, _ := json.Marshal(resolvePayload)
	resolveReq := httptest.NewRequest(http.MethodPost, "/api/v1/policies/"+policyID+"/violations/"+viol.ID+"/resolve?tenantId="+tenantID, bytes.NewReader(rBody))
	resolveReq.Header.Set("Content-Type", "application/json")
	resolveRec := httptest.NewRecorder()
	apptest.As(http.HandlerFunc(handler.ResolveViolation)).ServeHTTP(resolveRec, resolveReq)

	if resolveRec.Code != http.StatusOK {
		t.Fatalf("expected HTTP 200 OK for resolve violation, got: %d. Body: %s", resolveRec.Code, resolveRec.Body.String())
	}

	afterRec := httptest.NewRecorder()
	apptest.As(http.HandlerFunc(handler.ListViolations)).ServeHTTP(afterRec, listReq)
	var afterResp struct {
		Success bool                              `json:"success"`
		Data    []contracts.PolicyViolationRecord `json:"data"`
	}
	_ = json.NewDecoder(afterRec.Body).Decode(&afterResp)
	if len(afterResp.Data) != 0 {
		t.Fatalf("expected 0 active violations after resolution, got: %d", len(afterResp.Data))
	}
}
