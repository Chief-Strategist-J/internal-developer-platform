// Package bridges verifies Layer-3 cross-feature bridges via root index interfaces only (X-03, GO-INT-001).
package bridges_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"internal-developer-platform/src/infra/middleware/middlewaretest"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	k8sfake "k8s.io/client-go/kubernetes/fake"

	"internal-developer-platform/src/app/bridges"
	costallocation "internal-developer-platform/src/features/cost-allocation"
	deploymentorchestrator "internal-developer-platform/src/features/deployment-orchestrator"
	environmentmanagement "internal-developer-platform/src/features/environment-management"
	gitopsreconciliation "internal-developer-platform/src/features/gitops-reconciliation"
	identityintegration "internal-developer-platform/src/features/identity-integration"
	imagesecurity "internal-developer-platform/src/features/image-security"
	kubernetesworkloadprovisioning "internal-developer-platform/src/features/kubernetes-workload-provisioning"
	platformregime "internal-developer-platform/src/features/platform-regime"
	policyascode "internal-developer-platform/src/features/policy-as-code"
	rbac "internal-developer-platform/src/features/role-based-access-control"
	servicecatalog "internal-developer-platform/src/features/service-catalog"
	"internal-developer-platform/src/infra/clients/kubernetes"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/config"
)

type stubRBACBridgeProvider struct{}

func (s *stubRBACBridgeProvider) EvaluateTaskLease(_ context.Context, req rbac.TaskLeaseEvalRequest) (rbac.TaskLeaseEvalResult, error) {
	if req.TokenExpired || req.LeaseExpired || !req.HasSignedTaskLease {
		return rbac.TaskLeaseEvalResult{Granted: false, Reason: "expired or unsigned lease", Directive: "DENY"}, fmt.Errorf("unauthorized")
	}
	return rbac.TaskLeaseEvalResult{Granted: true, Directive: "PROCEED"}, nil
}

func (s *stubRBACBridgeProvider) EvaluateAsyncJobDrift(_ context.Context, _ string, _ string, queueLatency time.Duration) (rbac.AsyncJobDriftEvalResult, error) {
	if queueLatency > 15*time.Minute {
		return rbac.AsyncJobDriftEvalResult{Granted: false, Reason: "stale async job", Directive: "DISCARD"}, fmt.Errorf("revoked")
	}
	return rbac.AsyncJobDriftEvalResult{Granted: true, Directive: "PROCEED"}, nil
}

type stubRegimeBridgeProvider struct{}

func (s *stubRegimeBridgeProvider) EvaluateWorkloadCompliance(_ context.Context, _ string, input platformregime.WorkloadComplianceEvalInput) (bool, []platformregime.WorkloadComplianceEvalViolation, error) {
	if input.AuditRetentionDays < 90 || (input.HasEncryptedSecrets && input.KMSKeyURI == "") {
		return false, []platformregime.WorkloadComplianceEvalViolation{{Rule: "REGIME-RETENTION-KMS", Message: "insufficient retention or missing KMS key"}}, nil
	}
	return true, nil, nil
}

type stubPolicyBridgeProvider struct{}

func (s *stubPolicyBridgeProvider) GetActiveExceptionForWorkload(_ context.Context, tenantID string, namespace string, workloadName string) (*policyascode.ActiveWorkloadException, error) {
	if tenantID == "tenant-1" && namespace == "ns-1" && workloadName == "api-worker" {
		return &policyascode.ActiveWorkloadException{PublicID: "EXC-BRIDGE-01", ApproverID: "sec-lead"}, nil
	}
	return nil, nil
}

func TestGitopsRBACBridge_EvaluatesTaskLease(t *testing.T) {
	var port gitopsreconciliation.TaskLeaseBridge = bridges.NewGitopsRBACBridge(&stubRBACBridgeProvider{})

	res, err := port.EvaluateTaskLease(context.Background(), gitopsreconciliation.TaskLeaseRequest{
		SubjectID:    "runner-1",
		TenantID:     "tenant-1",
		LeaseToken:   "signed-lease-tok",
		TokenExpired: false,
		LeaseExpired: false,
	})
	if err != nil || !res.Granted {
		t.Fatalf("expected valid lease to grant, got res=%+v err=%v", res, err)
	}

	res, err = port.EvaluateTaskLease(context.Background(), gitopsreconciliation.TaskLeaseRequest{
		SubjectID:    "runner-1",
		TenantID:     "tenant-1",
		LeaseToken:   "signed-lease-tok",
		TokenExpired: true,
		LeaseExpired: true,
	})
	if err == nil || res.Granted {
		t.Fatalf("expected expired lease + expired token to deny, got res=%+v err=%v", res, err)
	}
}

func TestWorkloadRBACBridge_EvaluatesAsyncJobDrift(t *testing.T) {
	var port kubernetesworkloadprovisioning.AsyncDriftBridge = bridges.NewWorkloadRBACBridge(&stubRBACBridgeProvider{})

	res, err := port.EvaluateAsyncJobDrift(context.Background(), kubernetesworkloadprovisioning.AsyncJobDriftRequest{
		SubjectID:    "worker-1",
		JTI:          "jti-ok",
		QueueLatency: 5 * time.Second,
	})
	if err != nil || res.Revoked || !res.Granted {
		t.Fatalf("expected short-latency async job to pass, got res=%+v err=%v", res, err)
	}

	res, err = port.EvaluateAsyncJobDrift(context.Background(), kubernetesworkloadprovisioning.AsyncJobDriftRequest{
		SubjectID:    "worker-1",
		JTI:          "jti-stale",
		QueueLatency: 2 * time.Hour,
	})
	if err == nil || !res.Revoked || res.Granted {
		t.Fatalf("expected stale async job to be revoked, got res=%+v err=%v", res, err)
	}
}

func TestWorkloadRegimeBridge_EvaluatesCompliance(t *testing.T) {
	var guard kubernetesworkloadprovisioning.RegimeGuardBridge = bridges.NewWorkloadRegimeBridge(&stubRegimeBridgeProvider{})

	res, err := guard.EvaluateWorkloadRegime(context.Background(), kubernetesworkloadprovisioning.RegimeEvaluationRequest{
		TenantID:            "tenant-1",
		Namespace:           "fintech-prod",
		AuditRetentionDays:  30,
		HasEncryptedSecrets: true,
		KMSKeyURI:           "",
	})
	if err != nil || res.Allowed || len(res.Violations) == 0 {
		t.Fatalf("expected regime violation for low retention and missing KMS key, got res=%+v err=%v", res, err)
	}
}

func TestWorkloadPolicyBridge_FetchesActiveException(t *testing.T) {
	var guard kubernetesworkloadprovisioning.PolicyExceptionBridge = bridges.NewWorkloadPolicyBridge(&stubPolicyBridgeProvider{})

	exc, err := guard.GetActiveExceptionForWorkload(context.Background(), "tenant-1", "ns-1", "api-worker")
	if err != nil || exc == nil || exc.PublicID != "EXC-BRIDGE-01" {
		t.Fatalf("expected active exception EXC-BRIDGE-01 via bridge, got exc=%+v err=%v", exc, err)
	}
}

type stubDRBridgeProvider struct {
	fencedWorkloads map[string]bool
	forceErr        error
}

func (s *stubDRBridgeProvider) IsWorkloadFenced(_ context.Context, _ string, workloadID string) (bool, error) {
	if s.forceErr != nil {
		return false, s.forceErr
	}
	return s.fencedWorkloads[workloadID], nil
}

func (s *stubDRBridgeProvider) GetFencingEpoch(_ context.Context, _ string) (int64, error) {
	return 1, nil
}

func TestDeploymentDRBridge_EvaluatesFencing(t *testing.T) {
	provider := &stubDRBridgeProvider{
		fencedWorkloads: map[string]bool{
			"payments-service": true,
			"catalog-service":  false,
		},
	}
	bridge := bridges.NewDeploymentDRBridge(provider)

	fenced, err := bridge.IsWorkloadFenced(context.Background(), "tenant-1", "payments-service")
	if err != nil || !fenced {
		t.Fatalf("expected payments-service to be fenced, got fenced=%v err=%v", fenced, err)
	}

	notFenced, err := bridge.IsWorkloadFenced(context.Background(), "tenant-1", "catalog-service")
	if err != nil || notFenced {
		t.Fatalf("expected catalog-service to NOT be fenced, got notFenced=%v err=%v", notFenced, err)
	}
}

func TestDeploymentDRBridge_FailsClosedOnNilProviderErrorsKillSwitchAndDeadline(t *testing.T) {
	nilBridge := bridges.NewDeploymentDRBridge(nil)
	fenced, err := nilBridge.IsWorkloadFenced(context.Background(), "tenant-1", "catalog-service")
	if err == nil || !fenced {
		t.Fatalf("expected nil provider to fail closed (fenced=true, err!=nil), got fenced=%v err=%v", fenced, err)
	}

	errBridge := bridges.NewDeploymentDRBridge(&stubDRBridgeProvider{forceErr: fmt.Errorf("db unavailable")})
	fenced, err = errBridge.IsWorkloadFenced(context.Background(), "tenant-1", "catalog-service")
	if err == nil || !fenced {
		t.Fatalf("expected provider error to fail closed (fenced=true, err!=nil), got fenced=%v err=%v", fenced, err)
	}

	killBridge := bridges.NewDeploymentDRBridge(&stubDRBridgeProvider{fencedWorkloads: map[string]bool{"catalog-service": false}})
	killBridge.SetDisabled(true)
	fenced, err = killBridge.IsWorkloadFenced(context.Background(), "tenant-1", "catalog-service")
	if err == nil || !fenced {
		t.Fatalf("expected kill switch to fail closed, got fenced=%v err=%v", fenced, err)
	}

	tightCtx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	activeBridge := bridges.NewDeploymentDRBridge(&stubDRBridgeProvider{fencedWorkloads: map[string]bool{"catalog-service": false}})
	fenced, err = activeBridge.IsWorkloadFenced(tightCtx, "tenant-1", "catalog-service")
	if err == nil || !fenced {
		t.Fatalf("expected insufficient deadline budget to fail closed, got fenced=%v err=%v", fenced, err)
	}
}

type stubCatalogBridgeProvider struct {
	owner string
	err   error
}

func (s *stubCatalogBridgeProvider) GetServiceOwner(_ context.Context, _ string, serviceID string) (servicecatalog.CatalogServiceSummary, error) {
	if s.err != nil {
		return servicecatalog.CatalogServiceSummary{}, s.err
	}
	return servicecatalog.CatalogServiceSummary{ID: serviceID, Name: "billing-api", Owner: s.owner, Status: "ACTIVE"}, nil
}

func TestCostCatalogBridge_AndHardenedBridgesFailClosed(t *testing.T) {
	var ccPort costallocation.CatalogLabelBridge = bridges.NewCostCatalogBridge(&stubCatalogBridgeProvider{owner: "team-finops"})
	label, err := ccPort.ValidateServiceOwner(context.Background(), "tenant-1", "svc-1")
	if err != nil || label.Owner != "team-finops" {
		t.Fatalf("expected team-finops owner, got label=%+v err=%v", label, err)
	}

	ccNil := bridges.NewCostCatalogBridge(nil)
	if _, err := ccNil.ValidateServiceOwner(context.Background(), "tenant-1", "svc-1"); err == nil {
		t.Fatal("expected nil catalog bridge to fail closed")
	}

	grNil := bridges.NewGitopsRBACBridge(nil)
	if res, err := grNil.EvaluateTaskLease(context.Background(), gitopsreconciliation.TaskLeaseRequest{}); err == nil || res.Granted {
		t.Fatalf("expected nil gitops-rbac bridge to fail closed, got res=%+v err=%v", res, err)
	}

	wrNil := bridges.NewWorkloadRegimeBridge(nil)
	if res, err := wrNil.EvaluateWorkloadRegime(context.Background(), kubernetesworkloadprovisioning.RegimeEvaluationRequest{}); err == nil || res.Allowed {
		t.Fatalf("expected nil workload-regime bridge to fail closed, got res=%+v err=%v", res, err)
	}

	wpKill := bridges.NewWorkloadPolicyBridge(&stubPolicyBridgeProvider{})
	wpKill.SetDisabled(true)
	if _, err := wpKill.GetActiveExceptionForWorkload(context.Background(), "tenant-1", "ns-1", "api-worker"); err == nil {
		t.Fatal("expected kill-switched workload-policy bridge to fail closed")
	}

	wrbacKill := bridges.NewWorkloadRBACBridge(&stubRBACBridgeProvider{})
	wrbacKill.SetDisabled(true)
	if res, err := wrbacKill.EvaluateAsyncJobDrift(context.Background(), kubernetesworkloadprovisioning.AsyncJobDriftRequest{}); err == nil || !res.Revoked {
		t.Fatalf("expected kill-switched workload-rbac bridge to fail closed, got res=%+v err=%v", res, err)
	}
}

type idTestSecGate struct{}

func (idTestSecGate) AssessWorkloadImage(_ context.Context, _ deploymentorchestrator.SecurityGateRequest) (deploymentorchestrator.SecurityGateResult, error) {
	return deploymentorchestrator.SecurityGateResult{Admitted: true, ScanStatus: "COMPLETED"}, nil
}

type idTestPolGate struct{}

func (idTestPolGate) CheckWorkloadPolicy(_ context.Context, _ deploymentorchestrator.PolicyGateRequest) (deploymentorchestrator.PolicyGateResult, error) {
	return deploymentorchestrator.PolicyGateResult{Allowed: true}, nil
}

func TestOrchestratorAndWorkloadIdentityBridges(t *testing.T) {
	suffix := strconv.FormatInt(time.Now().UnixNano(), 36)
	svc, repo := "orders-api-"+suffix, "repo-orders-"+suffix
	idMod := identityintegration.BuildModule(identityintegration.ModuleDeps{
		DB: openIdentityTestDB(t),
		Config: &config.AppConfig{
			Identity: config.IdentityConfig{StepUpMaxAgeSeconds: 300},
		},
	})
	idMux := http.NewServeMux()
	idMod.RegisterRoutes(idMux)

	orchBridge := bridges.NewOrchestratorIdentityBridge(idMod.BridgeProvider())
	workloadBridge := bridges.NewWorkloadIdentityBridge(idMod.BridgeProvider())

	fakeCS := k8sfake.NewSimpleClientset()
	kubeClient := kubernetes.NewKubernetesClient(fakeCS, resilience.DefaultResilienceConfig())
	orchMod := deploymentorchestrator.BuildModule(deploymentorchestrator.ModuleDeps{
		DB:           openIdentityTestDB(t),
		KubeClient:   kubeClient,
		SecurityGate: idTestSecGate{},
		PolicyGate:   idTestPolGate{},
		IdentityGate: orchBridge,
	})
	orchMux := http.NewServeMux()
	orchMod.RegisterRoutes(orchMux)

	ciBody, _ := json.Marshal(map[string]any{
		"tenantId":         "default",
		"serviceName":      svc,
		"environment":      "prod",
		"repositoryId":     repo,
		"ownerIdCondition": "github.repository_owner == 'org'",
		"protectedRefs":    []string{"refs/heads/main"},
	})
	ciRec := httptest.NewRecorder()
	middlewaretest.As(idMux).ServeHTTP(ciRec, httptest.NewRequest(http.MethodPost, "/api/v1/identity/ci-trust", bytes.NewReader(ciBody)))
	if ciRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 ci-trust create, got %d body=%s", ciRec.Code, ciRec.Body.String())
	}
	var ciEnv struct {
		Data map[string]any `json:"data"`
	}
	_ = json.Unmarshal(ciRec.Body.Bytes(), &ciEnv)
	ciID := ciEnv.Data["id"].(string)

	depPayload, _ := json.Marshal(map[string]any{
		"tenant_id":        "default",
		"service_name":     svc,
		"environment":      "prod",
		"image_repository": "ghcr.io/org/orders",
		"image_digest":     "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
		"port":             8080,
		"replicas":         2,
		"strategy":         "rolling",
		"repository_id":    repo,
		"ref":              "refs/heads/main",
	})
	blockedRec := httptest.NewRecorder()
	middlewaretest.As(orchMux).ServeHTTP(blockedRec, httptest.NewRequest(http.MethodPost, "/api/v1/deployments", bytes.NewReader(depPayload)))
	if blockedRec.Code != http.StatusForbidden || !strings.Contains(blockedRec.Body.String(), "ID-10 violation") {
		t.Fatalf("expected orchestrator 403 ProblemDetails before ci-trust approval, got code=%d body=%s", blockedRec.Code, blockedRec.Body.String())
	}

	appReq := httptest.NewRequest(http.MethodPost, "/api/v1/identity/ci-trust/"+ciID+":approve", strings.NewReader(`{"approver":"sec-lead"}`))
	appReq.Header.Set("X-Tenant-Id", "default")
	appRec := httptest.NewRecorder()
	middlewaretest.As(idMux).ServeHTTP(appRec, appReq)
	if appRec.Code != http.StatusOK {
		t.Fatalf("expected 200 ci-trust approve, got %d body=%s", appRec.Code, appRec.Body.String())
	}

	allowedRec := httptest.NewRecorder()
	middlewaretest.As(orchMux).ServeHTTP(allowedRec, httptest.NewRequest(http.MethodPost, "/api/v1/deployments", bytes.NewReader(depPayload)))
	if strings.Contains(allowedRec.Body.String(), `"status":"BLOCKED"`) {
		t.Fatalf("expected orchestrator run to pass identity-integration gate once CI trust approved, got %s", allowedRec.Body.String())
	}

	orchBridge.SetDisabled(true)
	if res, err := orchBridge.VerifyCallerAuthorization(context.Background(), deploymentorchestrator.IdentityGateRequest{
		TenantID: "default", ServiceName: svc, RepositoryID: repo,
	}); err == nil || res.Allowed {
		t.Fatalf("expected fail-closed error when OrchestratorIdentityBridge kill switch enabled")
	}

	bound, _, wErr := workloadBridge.VerifyWorkloadIdentity(context.Background(), "default", svc, "prod")
	if wErr != nil || bound {
		t.Fatalf("expected unbound result before workload identity registration, bound=%v err=%v", bound, wErr)
	}
	wifBody, _ := json.Marshal(map[string]any{
		"tenantId": "default",
		"appName":  svc,
		"envUid":   "prod",
		"k8sSa":    "orders-sa",
		"gcpSa":    "orders-gcp@proj.iam.gserviceaccount.com",
		"spiffeId": "spiffe://proj.svc.id.goog/ns/prod/sa/orders-sa",
	})
	wifRec := httptest.NewRecorder()
	middlewaretest.As(idMux).ServeHTTP(wifRec, httptest.NewRequest(http.MethodPost, "/api/v1/identity/workload-identities", bytes.NewReader(wifBody)))
	if wifRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 WIF registration, got %d body=%s", wifRec.Code, wifRec.Body.String())
	}
	bound, detail, wErr := workloadBridge.VerifyWorkloadIdentity(context.Background(), "default", svc, "prod")
	if wErr != nil || !bound || !strings.Contains(detail, "orders-gcp@proj.iam.gserviceaccount.com") {
		t.Fatalf("expected bound WIF identity via bridge, got bound=%v detail=%s err=%v", bound, detail, wErr)
	}

	workloadBridge.SetDisabled(true)
	if b2, _, err := workloadBridge.VerifyWorkloadIdentity(context.Background(), "default", svc, "prod"); err == nil || b2 {
		t.Fatalf("expected fail-closed error when WorkloadIdentityBridge kill switch enabled")
	}
}

type stubRBACRevoker struct {
	called bool
	tenant string
	sub    string
	sid    string
	reason string
}

func (s *stubRBACRevoker) ForceRevokeIdentitySession(_ context.Context, tenantID, subjectID, sessionID, reason string) error {
	s.called = true
	s.tenant = tenantID
	s.sub = subjectID
	s.sid = sessionID
	s.reason = reason
	return nil
}

func TestIdentityRBACRevocationBridge(t *testing.T) {
	rev := &stubRBACRevoker{}
	bridge := bridges.NewIdentityRBACRevocationBridge(rev)
	idMod := identityintegration.BuildModule(identityintegration.ModuleDeps{
		DB:                openIdentityTestDB(t),
		DownstreamRevoker: bridge,
	})
	idMux := http.NewServeMux()
	idMod.RegisterRoutes(idMux)

	issBody, _ := json.Marshal(map[string]any{
		"tenantId": "t-rev", "issuerUrl": "https://rev-idp.example.com", "clientId": "c-rev",
	})
	issRec := httptest.NewRecorder()
	middlewaretest.As(idMux).ServeHTTP(issRec, httptest.NewRequest(http.MethodPost, "/api/v1/identity/issuers", bytes.NewReader(issBody)))
	if issRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 issuer, got %d", issRec.Code)
	}

	scimBody, _ := json.Marshal(map[string]any{
		"tenantId": "t-rev", "issuer": "https://rev-idp.example.com", "subject": "alice-rev", "status": "ACTIVE",
	})
	scimRec := httptest.NewRecorder()
	middlewaretest.As(idMux).ServeHTTP(scimRec, httptest.NewRequest(http.MethodPost, "/api/v1/identity/scim/v2/Users", bytes.NewReader(scimBody)))
	if scimRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 scim user, got %d", scimRec.Code)
	}
	var scimEnv struct {
		Data map[string]any `json:"data"`
	}
	_ = json.Unmarshal(scimRec.Body.Bytes(), &scimEnv)
	uid := scimEnv.Data["id"].(string)

	delRec := httptest.NewRecorder()
	delReq := httptest.NewRequest(http.MethodDelete, "/api/v1/identity/users/"+uid, nil)
	delReq.Header.Set("X-Tenant-Id", "t-rev")
	middlewaretest.As(idMux).ServeHTTP(delRec, delReq)
	if delRec.Code != http.StatusOK {
		t.Fatalf("expected 200 suspend user, got %d body=%s", delRec.Code, delRec.Body.String())
	}
	if !rev.called || rev.sub != "alice-rev" || rev.tenant != "t-rev" {
		t.Fatalf("expected DownstreamRevoker bridge invoked for alice-rev, got %+v", rev)
	}

	bridge.SetDisabled(true)
	if err := bridge.RevokeSessionAndPAMGrants(context.Background(), "t-rev", "alice-rev", "s1", "kill"); err == nil {
		t.Fatal("expected kill-switched IdentityRBACRevocationBridge to fail closed")
	}
}

func TestEnvCostBridge_ResolveAndFailClosed(t *testing.T) {
	costMod := costallocation.BuildModule(costallocation.ModuleDeps{DB: openIdentityTestDB(t)})
	provider := costMod.BridgeProvider()
	if err := provider.UpsertTenantBillingAccount(context.Background(), "tenant-alpha", "012345-6789AB-CDEF01"); err != nil {
		t.Fatalf("seed billing account: %v", err)
	}
	var envBridge environmentmanagement.TenantBillingBridge = bridges.NewEnvCostBridge(provider)
	acct, err := envBridge.ResolveTenantBillingAccount(context.Background(), "tenant-alpha")
	if err != nil || acct != "012345-6789AB-CDEF01" {
		t.Fatalf("expected 012345-6789AB-CDEF01, got acct=%q err=%v", acct, err)
	}
	if _, err := envBridge.ResolveTenantBillingAccount(context.Background(), "tenant-missing"); err == nil {
		t.Fatal("expected fail-closed error for unknown tenant billing account")
	}
	typed := envBridge.(*bridges.EnvCostBridge)
	typed.SetDisabled(true)
	if _, err := envBridge.ResolveTenantBillingAccount(context.Background(), "tenant-alpha"); err == nil {
		t.Fatal("expected kill-switched EnvCostBridge to fail closed")
	}
	if _, err := bridges.NewEnvCostBridge(nil).ResolveTenantBillingAccount(context.Background(), "tenant-alpha"); err == nil {
		t.Fatal("expected nil provider EnvCostBridge to fail closed")
	}
}

type stubEnvImageProvider struct {
	admitted bool
	reason   string
}

func (s *stubEnvImageProvider) AssessWorkloadImage(_ context.Context, _ imagesecurity.AdmissionCheckRequest) (imagesecurity.AdmissionCheckResult, error) {
	return imagesecurity.AdmissionCheckResult{Admitted: s.admitted, BlockReason: s.reason}, nil
}

func TestEnvImageSecurityBridge_VerifyAndFailClosed(t *testing.T) {
	if _, _, err := bridges.NewEnvImageSecurityBridge(nil).VerifyArtifactForPromotion(context.Background(), "t-1", "sha256:abc", "prod"); err == nil {
		t.Fatal("expected nil provider EnvImageSecurityBridge to fail closed")
	}
	br := bridges.NewEnvImageSecurityBridge(&stubEnvImageProvider{admitted: true})
	ok, _, err := br.VerifyArtifactForPromotion(context.Background(), "t-1", "sha256:abc", "prod")
	if err != nil || !ok {
		t.Fatalf("expected admitted=true, got ok=%v err=%v", ok, err)
	}
	br.SetDisabled(true)
	if _, _, err := br.VerifyArtifactForPromotion(context.Background(), "t-1", "sha256:abc", "prod"); err == nil {
		t.Fatal("expected disabled EnvImageSecurityBridge to fail closed")
	}
}
