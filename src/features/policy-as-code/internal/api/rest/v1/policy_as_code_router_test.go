/*
ALGORITHM & ARCHITECTURE BLUEPRINT: POLICY-AS-CODE ROUTER & LIST UNIT TESTS

1. Role:
  - Verifies PolicyAsCodeRouter RBAC split (ActionRead vs ActionWrite) and idempotency enforcement on GET vs POST.
  - Verifies GET /api/v1/policies returns all non-deleted tenant policies across lifecycle states and enforcement points,
    and filters to active CEL policies only when ?activeOnly=true.
  - Zero inline comments inside function bodies; test doubles scoped to _test.go.
*/
package restv1

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"internal-developer-platform/src/features/policy-as-code/internal/contracts"
	"internal-developer-platform/src/features/policy-as-code/internal/infrastructure/ports"
	"internal-developer-platform/src/features/policy-as-code/internal/service"
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/constants"
	sharedErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
	"internal-developer-platform/src/shared/types"
)

type stubPolicyRepo struct {
	ports.PolicyRepositoryPort
	policies   []contracts.PolicyRecord
	violations []contracts.PolicyViolationRecord
}

func (r *stubPolicyRepo) SavePolicy(_ context.Context, p contracts.PolicyRecord) error {
	r.policies = append(r.policies, p)
	return nil
}

func (r *stubPolicyRepo) ListPolicies(_ context.Context, tenantID string) ([]contracts.PolicyRecord, error) {
	var out []contracts.PolicyRecord
	for _, p := range r.policies {
		if p.TenantID == tenantID && p.DeletedAt == nil {
			out = append(out, p)
		}
	}
	return out, nil
}

func (r *stubPolicyRepo) ListActiveCELPolicies(_ context.Context, tenantID string) ([]contracts.PolicyRecord, error) {
	var out []contracts.PolicyRecord
	for _, p := range r.policies {
		if p.TenantID == tenantID && p.DeletedAt == nil && p.EnforcementPoint == contracts.EnforcementPointCEL && isActiveState(p.LifecycleState) {
			out = append(out, p)
		}
	}
	return out, nil
}

func isActiveState(s contracts.PolicyLifecycleState) bool {
	return s == contracts.LifecycleAudit || s == contracts.LifecycleWarn || s == contracts.LifecycleDeny
}

func (r *stubPolicyRepo) GetPolicyByID(_ context.Context, tenantID, id string) (*contracts.PolicyRecord, error) {
	for _, p := range r.policies {
		if p.TenantID == tenantID && p.ID == id && p.DeletedAt == nil {
			cp := p
			return &cp, nil
		}
	}
	return nil, sharedErrors.NewNotFoundError("policy not found")
}

func (r *stubPolicyRepo) ListActiveViolationsByPolicy(_ context.Context, tenantID, policyID string) ([]contracts.PolicyViolationRecord, error) {
	var out []contracts.PolicyViolationRecord
	for _, v := range r.violations {
		if v.TenantID == tenantID && v.PolicyID == policyID {
			out = append(out, v)
		}
	}
	return out, nil
}

type roleSplitAuthz struct{}

func (roleSplitAuthz) Check(context.Context, authz.CheckRequest) (authz.Decision, *kernel.PortError) {
	return authz.DecisionPermit, nil
}

func (roleSplitAuthz) AuthenticateAndAuthorizeHTTP(_ context.Context, rawToken string, req authz.RouteCheckRequest) (*authz.SubjectContext, error) {
	if rawToken == "reader-token" && req.Action != authz.ActionRead {
		return nil, sharedErrors.NewForbiddenError("read-only principal")
	}
	return &authz.SubjectContext{ID: "u-1", TenantID: "tenant-a", Roles: []string{"Developer"}}, nil
}

func (roleSplitAuthz) VerifyImpersonation(context.Context, bool, bool, bool) error { return nil }

func (roleSplitAuthz) VerifyDelegationScope(context.Context, bool, string, string) error {
	return nil
}

type noopIdempStore struct{}

func (noopIdempStore) Acquire(context.Context, types.IdempotencyScope, config.APIIdempotencyConfig) (*types.IdempotencyAcquireResult, error) {
	return &types.IdempotencyAcquireResult{}, nil
}

func (noopIdempStore) Complete(context.Context, types.IdempotencyCompleteInput)           {}
func (noopIdempStore) MarkPending(context.Context, types.IdempotencyScope, int64, string) {}
func (noopIdempStore) Release(context.Context, types.IdempotencyScope, int64)             {}

func sampleCatalogPolicies(tenantID string) []contracts.PolicyRecord {
	now := time.Now().UTC()
	deleted := now
	return []contracts.PolicyRecord{
		{ID: "p-draft", TenantID: tenantID, EnforcementPoint: contracts.EnforcementPointCEL, LifecycleState: contracts.LifecycleDraft, CreatedAt: now, UpdatedAt: now},
		{ID: "p-ci", TenantID: tenantID, EnforcementPoint: contracts.EnforcementPointCI, LifecycleState: contracts.LifecycleCIOnly, CreatedAt: now, UpdatedAt: now},
		{ID: "p-psa", TenantID: tenantID, EnforcementPoint: contracts.EnforcementPointPSA, LifecycleState: contracts.LifecycleDeny, CreatedAt: now, UpdatedAt: now},
		{ID: "p-pc", TenantID: tenantID, EnforcementPoint: contracts.EnforcementPointPC, LifecycleState: contracts.LifecycleAudit, CreatedAt: now, UpdatedAt: now},
		{ID: "p-ba", TenantID: tenantID, EnforcementPoint: contracts.EnforcementPointBA, LifecycleState: contracts.LifecycleWarn, CreatedAt: now, UpdatedAt: now},
		{ID: "p-org", TenantID: tenantID, EnforcementPoint: contracts.EnforcementPointORG, LifecycleState: contracts.LifecycleRolledBack, CreatedAt: now, UpdatedAt: now},
		{ID: "p-acd", TenantID: tenantID, EnforcementPoint: contracts.EnforcementPointACD, LifecycleState: contracts.LifecycleRetired, CreatedAt: now, UpdatedAt: now},
		{ID: "p-cel-audit", TenantID: tenantID, EnforcementPoint: contracts.EnforcementPointCEL, LifecycleState: contracts.LifecycleAudit, CreatedAt: now, UpdatedAt: now},
		{ID: "p-cel-deny", TenantID: tenantID, EnforcementPoint: contracts.EnforcementPointCEL, LifecycleState: contracts.LifecycleDeny, CreatedAt: now, UpdatedAt: now},
		{ID: "p-deleted", TenantID: tenantID, EnforcementPoint: contracts.EnforcementPointCEL, LifecycleState: contracts.LifecycleDeny, DeletedAt: &deleted, CreatedAt: now, UpdatedAt: now},
	}
}

func newTestPolicyMux() *http.ServeMux {
	repo := &stubPolicyRepo{policies: sampleCatalogPolicies("tenant-a")}
	h := NewPolicyAsCodeHandler(service.NewPolicyAsCodeService(repo))
	rbac := middleware.NewRBACMiddleware(roleSplitAuthz{})
	idemp := middleware.NewIdempotencyMiddlewareWithPort(noopIdempStore{}, config.DefaultAPIConfig())
	mux := http.NewServeMux()
	NewPolicyAsCodeRouterWithIdempotency(h, rbac, idemp).RegisterRoutes(mux)
	return mux
}

func fetchPolicyList(t *testing.T, mux *http.ServeMux, target string) []contracts.PolicyRecord {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, target, nil)
	req.Header.Set(constants.HeaderAuthorization, constants.BearerPrefix+"reader-token")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s = %d, want 200 (%s)", target, rec.Code, rec.Body.String())
	}
	var resp struct {
		Data []contracts.PolicyRecord `json:"data"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode %s response: %v", target, err)
	}
	return resp.Data
}

func TestPolicyRouter_GetPoliciesReturnsAllNonDeletedAndSplitsRBAC(t *testing.T) {
	mux := newTestPolicyMux()
	all := fetchPolicyList(t, mux, constants.EndpointPolicies)
	if len(all) != 9 {
		t.Fatalf("expected 9 non-deleted policies across all states/points, got %d", len(all))
	}
	active := fetchPolicyList(t, mux, constants.EndpointPolicies+"?activeOnly=true")
	if len(active) != 2 {
		t.Fatalf("expected 2 active CEL policies, got %d", len(active))
	}
}

func TestPolicyRouter_SplitsGetReadVsPostWriteAndIdempotency(t *testing.T) {
	mux := newTestPolicyMux()

	for _, path := range []string{constants.EndpointPoliciesPrefix + "p-draft", constants.EndpointPoliciesPrefix + "p-draft/violations"} {
		getReq := httptest.NewRequest(http.MethodGet, path, nil)
		getReq.Header.Set(constants.HeaderAuthorization, constants.BearerPrefix+"reader-token")
		getRec := httptest.NewRecorder()
		mux.ServeHTTP(getRec, getReq)
		if getRec.Code != http.StatusOK {
			t.Fatalf("GET %s = %d, want 200 (%s)", path, getRec.Code, getRec.Body.String())
		}
	}

	for _, path := range []string{constants.EndpointPolicies, constants.EndpointPoliciesPrefix + "p-draft/lifecycle"} {
		readPost := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{}`))
		readPost.Header.Set("Content-Type", "application/json")
		readPost.Header.Set(constants.HeaderAuthorization, constants.BearerPrefix+"reader-token")
		readPostRec := httptest.NewRecorder()
		mux.ServeHTTP(readPostRec, readPost)
		if readPostRec.Code != http.StatusForbidden {
			t.Fatalf("reader POST %s = %d, want 403", path, readPostRec.Code)
		}

		writeNoKey := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{}`))
		writeNoKey.Header.Set("Content-Type", "application/json")
		writeNoKey.Header.Set(constants.HeaderAuthorization, constants.BearerPrefix+"writer-token")
		writeNoKeyRec := httptest.NewRecorder()
		mux.ServeHTTP(writeNoKeyRec, writeNoKey)
		if writeNoKeyRec.Code != http.StatusBadRequest {
			t.Fatalf("writer POST %s without Idempotency-Key = %d, want 400", path, writeNoKeyRec.Code)
		}
	}
}

func TestPolicyRouter_CreatePolicyAP82AndLocationHeaderAP32(t *testing.T) {
	mux := newTestPolicyMux()
	for _, forbidden := range []string{
		`{"id":"p1","externalId":"SEC-1","name":"n","enforcementPoint":"CEL","severity":"HIGH","ruleExpression":"true","detectionPair":"D1","source":"API"}`,
		`{"version":2,"externalId":"SEC-1","name":"n","enforcementPoint":"CEL","severity":"HIGH","ruleExpression":"true","detectionPair":"D1","source":"API"}`,
		`{"status":"ACTIVE","externalId":"SEC-1","name":"n","enforcementPoint":"CEL","severity":"HIGH","ruleExpression":"true","detectionPair":"D1","source":"API"}`,
		`{"createdAt":"2026-01-01T00:00:00Z","externalId":"SEC-1","name":"n","enforcementPoint":"CEL","severity":"HIGH","ruleExpression":"true","detectionPair":"D1","source":"API"}`,
		`{"tenantId":"tenant-a","externalId":"SEC-1","name":"n","enforcementPoint":"CEL","severity":"HIGH","ruleExpression":"true","detectionPair":"D1","source":"API"}`,
	} {
		req := httptest.NewRequest(http.MethodPost, constants.EndpointPolicies, strings.NewReader(forbidden))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set(constants.HeaderAuthorization, constants.BearerPrefix+"writer-token")
		req.Header.Set(constants.HeaderIdempotencyKey, "k-bad-"+forbidden[:12])
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for forbidden field in %s, got %d body=%s", forbidden, rec.Code, rec.Body.String())
		}
	}
	valid := `{"externalId":"SEC-1","name":"n","enforcementPoint":"CEL","severity":"HIGH","ruleExpression":"true","detectionPair":"D1","source":"API"}`
	req := httptest.NewRequest(http.MethodPost, constants.EndpointPolicies, strings.NewReader(valid))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(constants.HeaderAuthorization, constants.BearerPrefix+"writer-token")
	req.Header.Set(constants.HeaderIdempotencyKey, "k-good-create")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d body=%s", rec.Code, rec.Body.String())
	}
	if loc := rec.Header().Get(constants.HeaderLocation); !strings.HasPrefix(loc, constants.EndpointPoliciesPrefix) || len(loc) <= len(constants.EndpointPoliciesPrefix) {
		t.Fatalf("expected Location starting with %q, got %q", constants.EndpointPoliciesPrefix, loc)
	}
}
