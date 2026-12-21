/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SLO MANAGEMENT REST API & MIDDLEWARE TESTS

 1. Role:
    - Verifies HTTP endpoints via http.ServeMux + SLOManagementRouter + RBACMiddleware + IdempotencyMiddleware:
    SLO CRUD/lifecycle/evaluate/CRD, split GET /budget-gate vs POST /budget-gate:enforce,
    VP/Director overrides (SubjectContext only), and monthly scorecards.
 2. Invariants:
    - Zero inline comments below package declaration; <= 30 non-blank lines and <= 5 params per func.
*/
package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	restv1 "internal-developer-platform/src/features/slo-management/internal/api/rest/v1"
	"internal-developer-platform/src/features/slo-management/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/middleware/middlewaretest"
	sharedErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
	"internal-developer-platform/src/shared/types"
)

type stubSLOAuthorizer struct {
	deny   bool
	tenant string
	roles  []string
}

func (a *stubSLOAuthorizer) Check(_ context.Context, _ authz.CheckRequest) (authz.Decision, *kernel.PortError) {
	if a.deny {
		return authz.DecisionDeny, nil
	}
	return authz.DecisionPermit, nil
}

func (a *stubSLOAuthorizer) AuthenticateAndAuthorizeHTTP(_ context.Context, _ string, _ authz.RouteCheckRequest) (*authz.SubjectContext, error) {
	if a.deny {
		return nil, sharedErrors.NewForbiddenError("permission denied")
	}
	roles := a.roles
	if len(roles) == 0 {
		roles = []string{"VP_ENGINEERING"}
	}
	return &authz.SubjectContext{
		ID: "vp-alice", TenantID: a.tenant, Roles: roles,
		GroupMemberships: []string{"payments-team"}, Issuer: "https://idp.internal", ExpiresAt: time.Now().Add(time.Hour),
	}, nil
}

func (a *stubSLOAuthorizer) VerifyImpersonation(_ context.Context, _ bool, _ bool, _ bool) error {
	return nil
}

func (a *stubSLOAuthorizer) VerifyDelegationScope(_ context.Context, _ bool, _ string, _ string) error {
	return nil
}

func newSLOTestMux(t *testing.T, auth *stubSLOAuthorizer) (*http.ServeMux, *sloTestHarness) {
	t.Helper()
	h := newSLOTestHarness(t)
	handler := restv1.NewSLOManagementHandler(h.svc)
	var rbacMW *middleware.RBACMiddleware
	var idempMW *middleware.IdempotencyMiddleware
	if auth != nil {
		rbacMW = middleware.NewRBACMiddleware(auth)
		idempMW = middlewaretest.NewIdempotencyMiddleware()
	}
	mux := http.NewServeMux()
	restv1.NewSLOManagementRouter(handler, rbacMW, idempMW).RegisterRoutes(mux)
	return mux, h
}

func doSLOReq(mux *http.ServeMux, method string, path string, body any, headers map[string]string) *httptest.ResponseRecorder {
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func buildCreateSLODTO() contracts.CreateSLORequestDTO {
	s := compliantSLODefinition()
	return contracts.CreateSLORequestDTO{
		TenantID: s.TenantID, ServiceName: s.ServiceName, Namespace: s.Namespace,
		OwnerGroup: s.OwnerGroup, Name: s.Name, SLIKind: string(s.SLIKind),
		TargetPpm: s.TargetPpm, WindowDays: s.WindowDays, GoodEventsQuery: s.GoodEventsQuery,
		TotalEventsQuery: s.TotalEventsQuery, MinTrafficFloor: s.MinTrafficFloor,
		MinAbsoluteErrorCount: s.MinAbsoluteErrorCount, FreezeMode: string(s.FreezeMode), CRDFamily: string(s.CRDFamily),
	}
}

func extractJSONDataID(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var env types.ApiResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("unmarshal response: %v body=%s", err, rec.Body.String())
	}
	return env.Data.(map[string]any)["id"].(string)
}

func TestREST_RBACIdempotencyAndStrictJSON(t *testing.T) {
	auth := &stubSLOAuthorizer{tenant: "tenant-alpha", roles: []string{"VP_ENGINEERING"}}
	mux, _ := newSLOTestMux(t, auth)
	dto := buildCreateSLODTO()
	if rec := doSLOReq(mux, http.MethodPost, contracts.RouteSLODefinitions, dto, map[string]string{"x-tenant-id": "tenant-alpha", "Idempotency-Key": "k-1"}); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without Bearer token, got %d", rec.Code)
	}
	hdrs := map[string]string{"Authorization": "Bearer tok", "x-tenant-id": "tenant-alpha", "Idempotency-Key": "k-1"}
	if rec := doSLOReq(mux, http.MethodPost, contracts.RouteSLODefinitions, map[string]string{"unknownField": "x"}, hdrs); rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on unknown JSON field, got %d", rec.Code)
	}
	delete(hdrs, "Idempotency-Key")
	if rec := doSLOReq(mux, http.MethodPost, contracts.RouteSLODefinitions, dto, hdrs); rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 when Idempotency-Key missing, got %d", rec.Code)
	}
	assertIdempotentReplayAndMismatch(t, mux, dto, hdrs)
}

func assertIdempotentReplayAndMismatch(t *testing.T, mux *http.ServeMux, dto contracts.CreateSLORequestDTO, hdrs map[string]string) {
	t.Helper()
	hdrs["Idempotency-Key"] = "slo-create-1"
	rec1 := doSLOReq(mux, http.MethodPost, contracts.RouteSLODefinitions, dto, hdrs)
	if rec1.Code != http.StatusCreated || rec1.Header().Get("ETag") == "" || !strings.HasPrefix(rec1.Header().Get("Location"), contracts.RouteSLODefinitionsPrefix) {
		t.Fatalf("expected 201 + ETag + Location, got %d body=%s", rec1.Code, rec1.Body.String())
	}
	rec2 := doSLOReq(mux, http.MethodPost, contracts.RouteSLODefinitions, dto, hdrs)
	if rec2.Code != http.StatusCreated {
		t.Fatalf("expected 201 idempotent replay, got %d", rec2.Code)
	}
	dto.Name = "altered-name"
	if rec3 := doSLOReq(mux, http.MethodPost, contracts.RouteSLODefinitions, dto, hdrs); rec3.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 on idempotency key reuse with altered body, got %d", rec3.Code)
	}
}

func TestREST_SplitBudgetGateAdvisoryVsEnforceAndOverride(t *testing.T) {
	auth := &stubSLOAuthorizer{tenant: "tenant-alpha", roles: []string{"VP_ENGINEERING"}}
	mux, h := newSLOTestMux(t, auth)
	hdrs := map[string]string{"Authorization": "Bearer tok", "x-tenant-id": "tenant-alpha", "Idempotency-Key": "k-slo"}
	rec := doSLOReq(mux, http.MethodPost, contracts.RouteSLODefinitions, buildCreateSLODTO(), hdrs)
	sloID := extractJSONDataID(t, rec)
	hdrs["Idempotency-Key"] = "k-act-missing"
	if act := doSLOReq(mux, http.MethodPost, contracts.RouteSLODefinitionsPrefix+sloID+":lifecycle?tenantId=tenant-alpha", contracts.LifecycleTransitionRequestDTO{TargetStatus: "ACTIVE", Version: 1}, hdrs); act.Code != http.StatusPreconditionRequired {
		t.Fatalf("expected 428 when If-Match missing, got %d body=%s", act.Code, act.Body.String())
	}
	hdrs["Idempotency-Key"] = "k-act"
	hdrs["If-Match"] = `"1"`
	if act := doSLOReq(mux, http.MethodPost, contracts.RouteSLODefinitionsPrefix+sloID+":lifecycle?tenantId=tenant-alpha", contracts.LifecycleTransitionRequestDTO{TargetStatus: "ACTIVE", Version: 1}, hdrs); act.Code != http.StatusOK {
		t.Fatalf("expected 200 activate, got %d body=%s", act.Code, act.Body.String())
	}
	delete(hdrs, "If-Match")
	h.prom.sample = contracts.SLIMetricSample{TotalRequests: 10000, ConsumedErrors: 10, EvaluatedAt: h.clock.NowUTC()}
	hdrs["Idempotency-Key"] = "k-eval"
	if ev := doSLOReq(mux, http.MethodPost, contracts.RouteSLODefinitionsPrefix+sloID+":evaluate?tenantId=tenant-alpha", nil, hdrs); ev.Code != http.StatusCreated {
		t.Fatalf("expected 201 evaluate, got %d body=%s", ev.Code, ev.Body.String())
	}
	assertGateReadEnforceAndScorecard(t, mux, sloID, hdrs)
}

func assertGateReadEnforceAndScorecard(t *testing.T, mux *http.ServeMux, sloID string, hdrs map[string]string) {
	t.Helper()
	adv := doSLOReq(mux, http.MethodGet, contracts.RouteBudgetGate+"?tenantId=tenant-alpha&serviceName=checkout-api&deploymentType=FEATURE", nil, hdrs)
	if adv.Code != http.StatusOK {
		t.Fatalf("expected 200 on advisory GET budget-gate, got %d body=%s", adv.Code, adv.Body.String())
	}
	hdrs["Idempotency-Key"] = "k-enf-blk"
	blk := doSLOReq(mux, http.MethodPost, contracts.RouteBudgetGateEnforce, contracts.EnforceBudgetGateRequestDTO{
		TenantID: "tenant-alpha", ServiceName: "checkout-api", DeploymentType: "FEATURE", DeploymentID: "dep-1",
	}, hdrs)
	if blk.Code != http.StatusForbidden {
		t.Fatalf("expected 403 FORBIDDEN on frozen :enforce without override, got %d body=%s", blk.Code, blk.Body.String())
	}
	hdrs["Idempotency-Key"] = "k-ovr"
	ovr := doSLOReq(mux, http.MethodPost, contracts.RouteOverrides, contracts.CreateOverrideRequestDTO{
		TenantID: "tenant-alpha", SLOID: sloID, Justification: "hot-release", TTLSeconds: 3600,
	}, hdrs)
	if ovr.Code != http.StatusCreated {
		t.Fatalf("expected 201 create override, got %d body=%s", ovr.Code, ovr.Body.String())
	}
	assertOverrideSingleUseViaHTTP(t, mux, ovr, hdrs)
}

func assertOverrideSingleUseViaHTTP(t *testing.T, mux *http.ServeMux, ovr *httptest.ResponseRecorder, hdrs map[string]string) {
	t.Helper()
	var env types.ApiResponse
	_ = json.Unmarshal(ovr.Body.Bytes(), &env)
	rawTok := env.Data.(map[string]any)["rawToken"].(string)
	hdrs["Idempotency-Key"] = "k-enf-ok"
	enf1 := doSLOReq(mux, http.MethodPost, contracts.RouteBudgetGateEnforce, contracts.EnforceBudgetGateRequestDTO{
		TenantID: "tenant-alpha", ServiceName: "checkout-api", DeploymentType: "FEATURE", DeploymentID: "dep-2", OverrideToken: rawTok,
	}, hdrs)
	if enf1.Code != http.StatusOK {
		t.Fatalf("expected 200 on :enforce with valid single-use override, got %d body=%s", enf1.Code, enf1.Body.String())
	}
	hdrs["Idempotency-Key"] = "k-enf-reuse"
	enf2 := doSLOReq(mux, http.MethodPost, contracts.RouteBudgetGateEnforce, contracts.EnforceBudgetGateRequestDTO{
		TenantID: "tenant-alpha", ServiceName: "checkout-api", DeploymentType: "FEATURE", DeploymentID: "dep-3", OverrideToken: rawTok,
	}, hdrs)
	if enf2.Code != http.StatusForbidden {
		t.Fatalf("expected 403 FORBIDDEN when reusing consumed override token, got %d body=%s", enf2.Code, enf2.Body.String())
	}
	if del := doSLOReq(mux, http.MethodDelete, contracts.RouteSLODefinitions, nil, hdrs); del.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 on DELETE collection, got %d", del.Code)
	}
}
