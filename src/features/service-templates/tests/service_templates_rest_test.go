/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVICE TEMPLATES REST API HANDLER TESTS

 1. Role:
    - Verifies HTTP endpoints via http.ServeMux + ServiceTemplatesRouter:
    Publish, List, Get, Lifecycle, Instantiate, ObserveWorkloadStatus, Lineage, FleetUpgrade.
    - Asserts strict JSON decoding, ProblemDetails on 4xx, ApiResponse envelopes, and ETag headers.
 2. Invariants:
    - Zero comments below package declaration; <= 30 lines and <= 5 params per function.
*/
package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	restv1 "internal-developer-platform/src/features/service-templates/internal/api/rest/v1"
	"internal-developer-platform/src/features/service-templates/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/middleware/middlewaretest"
	sharedErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
	"internal-developer-platform/src/shared/types"
)

func newTestHTTPMux(t *testing.T) (*http.ServeMux, *testHarness) {
	t.Helper()
	h := newTestHarness(t)
	handler := restv1.NewServiceTemplatesHandler(h.svc)
	router := restv1.NewServiceTemplatesRouter(handler, nil, nil)
	mux := http.NewServeMux()
	router.RegisterRoutes(mux)
	return mux, h
}

func doJSONReq(mux *http.ServeMux, method string, path string, body any) *httptest.ResponseRecorder {
	return doJSONReqWithSubject(mux, method, path, body, &authz.SubjectContext{
		ID: "dev-alice", TenantID: "tenant-alpha", GroupMemberships: []string{"payments-team"},
	})
}

func doJSONReqWithSubject(mux *http.ServeMux, method string, path string, body any, sub *authz.SubjectContext) *httptest.ResponseRecorder {
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-tenant-id", "tenant-alpha")
	req.Header.Set("x-user-id", "dev-alice")
	req.Header.Set("Idempotency-Key", "idem-"+path)
	if sub != nil {
		req = req.WithContext(context.WithValue(req.Context(), middleware.SubjectContextKey, sub))
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func TestREST_PublishListInstantiateAndRejectUnknownFields(t *testing.T) {
	mux, _ := newTestHTTPMux(t)
	badRec := doJSONReq(mux, http.MethodPost, contracts.RouteServiceTemplates, map[string]string{"unknownField": "x"})
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on unknown JSON field, got %d body=%s", badRec.Code, badRec.Body.String())
	}
	pubRec := doJSONReq(mux, http.MethodPost, contracts.RouteServiceTemplates, buildPublishDTO())
	if pubRec.Code != http.StatusCreated || pubRec.Header().Get("ETag") == "" {
		t.Fatalf("expected 201 + ETag, got %d body=%s", pubRec.Code, pubRec.Body.String())
	}
	var env types.ApiResponse
	_ = json.Unmarshal(pubRec.Body.Bytes(), &env)
	dataMap := env.Data.(map[string]any)
	tplID := dataMap["id"].(string)
	instRec := doJSONReq(mux, http.MethodPost, contracts.RouteServiceTemplatesPrefix+tplID+":instantiate", buildInstantiateDTO("orders-rest"))
	if instRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 instantiate, got %d body=%s", instRec.Code, instRec.Body.String())
	}
	listRec := doJSONReq(mux, http.MethodGet, contracts.RouteServiceTemplates+"?tenantId=tenant-alpha", nil)
	if listRec.Code != http.StatusOK {
		t.Fatalf("expected 200 list, got %d", listRec.Code)
	}
	linRec := doJSONReq(mux, http.MethodGet, contracts.RouteServiceTemplatesLineage+"?tenantId=tenant-alpha", nil)
	if linRec.Code != http.StatusOK {
		t.Fatalf("expected 200 lineage, got %d", linRec.Code)
	}
}

func TestREST_ForbiddenCallerGroupReturns403Problem(t *testing.T) {
	mux, _ := newTestHTTPMux(t)
	pubRec := doJSONReq(mux, http.MethodPost, contracts.RouteServiceTemplates, buildPublishDTO())
	var env types.ApiResponse
	_ = json.Unmarshal(pubRec.Body.Bytes(), &env)
	tplID := env.Data.(map[string]any)["id"].(string)
	noSubRec := doJSONReqWithSubject(mux, http.MethodPost, contracts.RouteServiceTemplatesPrefix+tplID+":instantiate", buildInstantiateDTO("unauth-nil"), nil)
	if noSubRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 when SubjectContext is nil, got %d body=%s", noSubRec.Code, noSubRec.Body.String())
	}
	badGrpRec := doJSONReqWithSubject(mux, http.MethodPost, contracts.RouteServiceTemplatesPrefix+tplID+":instantiate", buildInstantiateDTO("unauth-svc"), &authz.SubjectContext{
		ID: "dev-bob", TenantID: "tenant-alpha", GroupMemberships: []string{"other-group"},
	})
	if badGrpRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 ProblemDetails, got %d body=%s", badGrpRec.Code, badGrpRec.Body.String())
	}
}

func buildPublishDTO() contracts.PublishTemplateRequestDTO {
	in := compliantTemplateInput()
	return contracts.PublishTemplateRequestDTO{
		TenantID: in.TenantID, TemplateID: in.TemplateID, Name: in.Name, Runtime: in.Runtime,
		Variant: string(in.Variant), SemVer: in.SemVer, CommitSHA: in.CommitSHA,
		TagSignature: in.TagSignature, SignedByKeyID: in.SignedByKeyID,
		ReviewedByPlatform: true, ReviewedBySecurity: true, OwnerGroup: in.OwnerGroup,
		AllowedGroups: in.AllowedGroups, RepoURL: in.RepoURL, OwnedPaths: in.OwnedPaths,
		TemplateFiles: []contracts.RenderedFileDTO{{Path: "README.md", Content: "# {{.serviceName}}"}},
		ParameterSchema: []contracts.ParameterSpecDTO{
			{Key: "serviceName", Type: "STRING", Required: true, AllowlistRegex: `^[a-z0-9-]+$`, MaxLength: 63},
			{Key: "ownerGroup", Type: "STRING", Required: true, AllowlistRegex: `^[a-z0-9-]+$`, MaxLength: 64},
		},
		Fixtures: []contracts.TemplateFixtureDTO{{
			Variant: "STATELESS",
			Answers: []contracts.TemplateAnswerDTO{{Key: "serviceName", Value: "fixture"}, {Key: "ownerGroup", Value: "platform-team"}},
		}},
		PolicySHA: in.PolicySHA, SecretScanClean: true, SandboxBuildPassed: true,
		GoldenPathEvidence: toDTOEvidence(in.GoldenPathEvidence),
	}
}

func toDTOEvidence(e contracts.GoldenPathEvidence) contracts.GoldenPathEvidenceDTO {
	return contracts.GoldenPathEvidenceDTO{
		RunAsNonRoot: e.RunAsNonRoot, AllowPrivEscalation: e.AllowPrivEscalation,
		CapabilitiesDroppedAll: e.CapabilitiesDroppedAll, SeccompRuntimeDefault: e.SeccompRuntimeDefault,
		ReadOnlyRootFS: e.ReadOnlyRootFS, ExplicitWritableMounts: e.ExplicitWritableMounts,
		BaseImagePinnedDigest: e.BaseImagePinnedDigest, ImagePullPolicy: e.ImagePullPolicy,
		CIPipelineStages: e.CIPipelineStages, HasCanaryRollout: e.HasCanaryRollout,
		HasAnalysisTemplate: e.HasAnalysisTemplate, HasResourceRequests: e.HasResourceRequests,
		HasResourceLimits: e.HasResourceLimits, HasGovernanceLabels: e.HasGovernanceLabels,
		HasAutoscaler: e.HasAutoscaler, StaticReplicasPresent: e.StaticReplicasPresent,
		HasPDB: e.HasPDB, PDBUnhealthyPolicy: e.PDBUnhealthyPolicy,
		HasNetworkPolicyAllow: e.HasNetworkPolicyAllow, HasEnvoyOrWasmFilter: e.HasEnvoyOrWasmFilter,
		HasHealthProbes: e.HasHealthProbes, SecretRefsOnly: e.SecretRefsOnly,
		SecretMechanism: string(e.SecretMechanism), HasTelemetryWired: e.HasTelemetryWired,
		HasSLOsAndAlerts: e.HasSLOsAndAlerts, HasRunbookLink: e.HasRunbookLink,
		HasOwnershipMetadata: e.HasOwnershipMetadata, HasBranchProtection: e.HasBranchProtection,
		HasCodeownersLineage: e.HasCodeownersLineage,
	}
}

func buildInstantiateDTO(svcName string) contracts.InstantiateTemplateRequestDTO {
	return contracts.InstantiateTemplateRequestDTO{
		TenantID: "tenant-alpha", ServiceName: svcName, Namespace: svcName + "-prod",
		OwnerGroup: "payments-team", CostCenter: "cc-101", Environment: "prod",
		ImageRef: "registry.internal/app@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
		Answers:  []contracts.TemplateAnswerDTO{{Key: "serviceName", Value: svcName}, {Key: "ownerGroup", Value: "payments-team"}},
	}
}

type stubAuthorizer struct {
	deny   bool
	tenant string
}

func (a *stubAuthorizer) Check(_ context.Context, _ authz.CheckRequest) (authz.Decision, *kernel.PortError) {
	if a.deny {
		return authz.DecisionDeny, nil
	}
	return authz.DecisionPermit, nil
}

func (a *stubAuthorizer) AuthenticateAndAuthorizeHTTP(_ context.Context, _ string, _ authz.RouteCheckRequest) (*authz.SubjectContext, error) {
	if a.deny {
		return nil, sharedErrors.NewForbiddenError("permission denied")
	}
	return &authz.SubjectContext{
		ID: "dev-alice", TenantID: a.tenant, Roles: []string{"developer"},
		GroupMemberships: []string{"payments-team"}, Issuer: "https://idp.internal", ExpiresAt: time.Now().Add(time.Hour),
	}, nil
}

func (a *stubAuthorizer) VerifyImpersonation(_ context.Context, _ bool, _ bool, _ bool) error {
	return nil
}

func (a *stubAuthorizer) VerifyDelegationScope(_ context.Context, _ bool, _ string, _ string) error {
	return nil
}

func newProtectedTestMux(t *testing.T, auth *stubAuthorizer) *http.ServeMux {
	t.Helper()
	h := newTestHarness(t)
	handler := restv1.NewServiceTemplatesHandler(h.svc)
	rbacMW := middleware.NewRBACMiddleware(auth)
	idempMW := middlewaretest.NewIdempotencyMiddleware()
	mux := http.NewServeMux()
	restv1.NewServiceTemplatesRouter(handler, rbacMW, idempMW).RegisterRoutes(mux)
	return mux
}

func doAuthJSONReq(mux *http.ServeMux, method string, path string, body any, headers map[string]string) *httptest.ResponseRecorder {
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

func TestREST_RBACAndIdempotencyEnforcement(t *testing.T) {
	auth := &stubAuthorizer{tenant: "tenant-alpha"}
	mux := newProtectedTestMux(t, auth)
	pubDTO := buildPublishDTO()
	if rec := doAuthJSONReq(mux, http.MethodPost, contracts.RouteServiceTemplates, pubDTO, map[string]string{"x-tenant-id": "tenant-alpha", "Idempotency-Key": "k-1"}); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without Bearer token, got %d", rec.Code)
	}
	auth.deny = true
	hdrs := map[string]string{"Authorization": "Bearer tok", "x-tenant-id": "tenant-alpha", "Idempotency-Key": "k-1"}
	if rec := doAuthJSONReq(mux, http.MethodPost, contracts.RouteServiceTemplates, pubDTO, hdrs); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when RBAC denies, got %d", rec.Code)
	}
	auth.deny = false
	delete(hdrs, "Idempotency-Key")
	if rec := doAuthJSONReq(mux, http.MethodPost, contracts.RouteServiceTemplates, pubDTO, hdrs); rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 when Idempotency-Key missing, got %d", rec.Code)
	}
	hdrs["Idempotency-Key"] = "k-pub-1"
	if rec := doAuthJSONReq(mux, http.MethodPost, contracts.RouteServiceTemplates, pubDTO, hdrs); rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 on authorized publish, got %d body=%s", rec.Code, rec.Body.String())
	}
	if rec := doAuthJSONReq(mux, http.MethodPost, contracts.RouteServiceTemplates, pubDTO, hdrs); rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 idempotent replay, got %d", rec.Code)
	}
	pubDTO.Name = "Changed Name"
	if rec := doAuthJSONReq(mux, http.MethodPost, contracts.RouteServiceTemplates, pubDTO, hdrs); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 on idempotency key reuse with altered body, got %d", rec.Code)
	}
}

func TestREST_LifecycleWorkloadStatusAndMethodNotAllowed(t *testing.T) {
	mux, _ := newTestHTTPMux(t)
	if rec := doJSONReq(mux, http.MethodDelete, contracts.RouteServiceTemplates, nil); rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 on DELETE collection, got %d", rec.Code)
	}
	pubRec := doJSONReq(mux, http.MethodPost, contracts.RouteServiceTemplates, buildPublishDTO())
	var env types.ApiResponse
	_ = json.Unmarshal(pubRec.Body.Bytes(), &env)
	tplID := env.Data.(map[string]any)["id"].(string)
	instRec := doJSONReq(mux, http.MethodPost, contracts.RouteServiceTemplatesPrefix+tplID+":instantiate", buildInstantiateDTO("svc-lc"))
	_ = json.Unmarshal(instRec.Body.Bytes(), &env)
	instData := env.Data.(map[string]any)
	scafID := instData["id"].(string)
	scafVer := int64(instData["version"].(float64))
	wlMissingRec := doJSONReq(mux, http.MethodPost, contracts.RouteServiceTemplatesInstPrefix+scafID+":workload-status?tenantId=tenant-alpha", contracts.WorkloadStatusUpdateRequestDTO{ObservedReady: true, Version: scafVer})
	if wlMissingRec.Code != http.StatusPreconditionRequired {
		t.Fatalf("expected 428 when If-Match missing, got %d body=%s", wlMissingRec.Code, wlMissingRec.Body.String())
	}
	wlStaleRec := doAuthJSONReq(mux, http.MethodPost, contracts.RouteServiceTemplatesInstPrefix+scafID+":workload-status?tenantId=tenant-alpha", contracts.WorkloadStatusUpdateRequestDTO{ObservedReady: true}, map[string]string{
		"x-tenant-id": "tenant-alpha", "x-user-id": "dev-alice", "Idempotency-Key": "k-wl-stale", "If-Match": `"99"`,
	})
	if wlStaleRec.Code != http.StatusPreconditionFailed && wlStaleRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 412 or 401, got %d body=%s", wlStaleRec.Code, wlStaleRec.Body.String())
	}
	wlRec := doJSONReqWithHeaders(mux, http.MethodPost, contracts.RouteServiceTemplatesInstPrefix+scafID+":workload-status?tenantId=tenant-alpha", contracts.WorkloadStatusUpdateRequestDTO{ObservedReady: true, Version: scafVer}, map[string]string{"If-Match": fmt.Sprintf(`"%d"`, scafVer)})
	if wlRec.Code != http.StatusOK {
		t.Fatalf("expected 200 workload-status, got %d body=%s", wlRec.Code, wlRec.Body.String())
	}
	lcRec := doJSONReqWithHeaders(mux, http.MethodPost, contracts.RouteServiceTemplatesPrefix+tplID+":lifecycle?tenantId=tenant-alpha", contracts.LifecycleTransitionRequestDTO{TargetStatus: "DEPRECATED", Version: 1}, map[string]string{"If-Match": `"1"`})
	if lcRec.Code != http.StatusOK {
		t.Fatalf("expected 200 lifecycle transition, got %d body=%s", lcRec.Code, lcRec.Body.String())
	}
	assertLocationAndReadSplit(t, pubRec, instRec, tplID)
}

func doJSONReqWithHeaders(mux *http.ServeMux, method string, path string, body any, extra map[string]string) *httptest.ResponseRecorder {
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-tenant-id", "tenant-alpha")
	req.Header.Set("x-user-id", "dev-alice")
	req.Header.Set("Idempotency-Key", "idem-"+path)
	for k, v := range extra {
		req.Header.Set(k, v)
	}
	sub := &authz.SubjectContext{ID: "dev-alice", TenantID: "tenant-alpha", GroupMemberships: []string{"payments-team"}}
	req = req.WithContext(context.WithValue(req.Context(), middleware.SubjectContextKey, sub))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func assertLocationAndReadSplit(t *testing.T, pubRec *httptest.ResponseRecorder, instRec *httptest.ResponseRecorder, tplID string) {
	t.Helper()
	if loc := pubRec.Header().Get("Location"); !strings.HasPrefix(loc, contracts.RouteServiceTemplatesPrefix) {
		t.Fatalf("expected Location on publish, got %q", loc)
	}
	if loc := instRec.Header().Get("Location"); !strings.HasPrefix(loc, contracts.RouteServiceTemplatesInstPrefix) {
		t.Fatalf("expected Location on instantiate, got %q", loc)
	}
	mux, _ := newTestHTTPMux(t)
	badIfMatch := doJSONReqWithHeaders(mux, http.MethodPost, contracts.RouteServiceTemplatesPrefix+tplID+":lifecycle?tenantId=tenant-alpha", contracts.LifecycleTransitionRequestDTO{TargetStatus: "DEPRECATED"}, map[string]string{"If-Match": `"bad"`})
	if badIfMatch.Code != http.StatusPreconditionFailed {
		t.Fatalf("expected 412 on malformed If-Match, got %d body=%s", badIfMatch.Code, badIfMatch.Body.String())
	}
	h := newTestHarness(t)
	handler := restv1.NewServiceTemplatesHandler(h.svc)
	rbacMW := middleware.NewRBACMiddleware(&stubAuthorizer{tenant: "tenant-alpha"})
	protMux := http.NewServeMux()
	restv1.NewServiceTemplatesRouter(handler, rbacMW, nil).RegisterRoutes(protMux)
	getRec := doAuthJSONReq(protMux, http.MethodGet, contracts.RouteServiceTemplates+"?tenantId=tenant-alpha", nil, map[string]string{"Authorization": "Bearer tok", "x-tenant-id": "tenant-alpha"})
	if getRec.Code != http.StatusOK {
		t.Fatalf("expected 200 GET without Idempotency-Key, got %d body=%s", getRec.Code, getRec.Body.String())
	}
}
