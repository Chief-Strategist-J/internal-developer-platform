/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR TESTS (V.3 role 12)

 1. Role:
    - Verifies end-to-end single-command orchestration against live Kubernetes adapter
    (backed by client-go fake clientset in tests), verifying Deployment & Service creation,
    parallel gate blocking, and fail-closed behavior when cluster client is nil.
 2. Invariants:
    - Zero inline comments below this header.
*/
package tests

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"internal-developer-platform/src/infra/middleware/middlewaretest"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	k8sfake "k8s.io/client-go/kubernetes/fake"

	deploymentorchestrator "internal-developer-platform/src/features/deployment-orchestrator"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/domain/rules"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/service"
	k8sclient "internal-developer-platform/src/infra/clients/kubernetes"
	"internal-developer-platform/src/infra/clients/resilience"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

type stubSecurityGate struct {
	admitted bool
	reason   string
}

func (s stubSecurityGate) AssessWorkloadImage(_ context.Context, _ deploymentorchestrator.SecurityGateRequest) (deploymentorchestrator.SecurityGateResult, error) {
	return deploymentorchestrator.SecurityGateResult{
		Admitted:    s.admitted,
		ScanStatus:  "COMPLETED",
		BlockReason: s.reason,
	}, nil
}

type stubPolicyGate struct {
	allowed bool
	reason  string
}

func (p stubPolicyGate) CheckWorkloadPolicy(_ context.Context, _ deploymentorchestrator.PolicyGateRequest) (deploymentorchestrator.PolicyGateResult, error) {
	return deploymentorchestrator.PolicyGateResult{
		Allowed:     p.allowed,
		BlockReason: p.reason,
	}, nil
}

type stubEcosystem struct{}

func (e stubEcosystem) EvaluatePreDeployGovernance(_ context.Context, _ deploymentorchestrator.EcosystemRequest) ([]deploymentorchestrator.EcosystemStageReport, string, error) {
	return []deploymentorchestrator.EcosystemStageReport{
		{Module: "platform-regime", Allowed: true, Status: "PASSED", Message: "regime compliance verified"},
		{Module: "disaster-recovery", Allowed: true, Status: "PASSED", Message: "not fenced"},
	}, "", nil
}

func (e stubEcosystem) EvaluatePostDeployGovernance(_ context.Context, _ deploymentorchestrator.EcosystemRequest) ([]deploymentorchestrator.EcosystemStageReport, error) {
	return []deploymentorchestrator.EcosystemStageReport{
		{Module: "autoscaling", Allowed: true, Status: "PASSED", Message: "autoscaling allowed=true violations=0"},
	}, nil
}

func TestDeploymentOrchestratorEndToEndHappyBlockedAndFailClosed(t *testing.T) {
	fakeCS := k8sfake.NewSimpleClientset()
	kubeClient := k8sclient.NewKubernetesClient(fakeCS, resilience.DefaultResilienceConfig())

	db := openDatabase(t)
	tenant := "do-e2e-" + hex8()
	mod := deploymentorchestrator.BuildModule(deploymentorchestrator.ModuleDeps{
		DB:           db,
		KubeClient:   kubeClient,
		SecurityGate: stubSecurityGate{admitted: true},
		PolicyGate:   stubPolicyGate{allowed: true},
		Ecosystem:    stubEcosystem{},
	})
	mux := http.NewServeMux()
	mod.RegisterRoutes(mux)

	payload := map[string]any{
		"tenant_id":        tenant,
		"service_name":     "demo-orders-service",
		"environment":      "staging",
		"image_repository": "ghcr.io/org/demo-orders-service",
		"image_digest":     "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		"port":             8080,
		"replicas":         2,
		"strategy":         "rolling",
		"wait":             true,
	}
	raw, _ := json.Marshal(payload)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/deployments", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	middlewaretest.As(mux).ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}

	var createResp struct {
		Success bool `json:"success"`
		Data    struct {
			ID          string `json:"id"`
			Status      string `json:"status"`
			EndpointURL string `json:"endpoint_url"`
			Stages      []struct {
				Stage  string `json:"stage"`
				Status string `json:"status"`
			} `json:"stages"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &createResp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if !createResp.Success || createResp.Data.Status != "READY" {
		t.Fatalf("expected READY deployment run, got %+v", createResp)
	}
	if len(createResp.Data.Stages) != 6 {
		t.Fatalf("expected 6 stages, got %d", len(createResp.Data.Stages))
	}

	dep, err := fakeCS.AppsV1().Deployments("staging").Get(context.Background(), "demo-orders-service", metav1.GetOptions{})
	if err != nil {
		t.Fatalf("expected Kubernetes Deployment created, got %v", err)
	}
	if *dep.Spec.Replicas != 2 {
		t.Fatalf("expected 2 replicas, got %d", *dep.Spec.Replicas)
	}
	svc, err := fakeCS.CoreV1().Services("staging").Get(context.Background(), "demo-orders-service", metav1.GetOptions{})
	if err != nil {
		t.Fatalf("expected Kubernetes Service created, got %v", err)
	}
	if svc.Spec.Ports[0].Port != 8080 {
		t.Fatalf("expected Service port 8080, got %d", svc.Spec.Ports[0].Port)
	}

	getReq := httptest.NewRequest(http.MethodGet, "/api/v1/deployments/"+createResp.Data.ID+"?tenant_id="+tenant, nil)
	getRec := httptest.NewRecorder()
	middlewaretest.As(mux).ServeHTTP(getRec, getReq)
	if getRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on get by id, got %d", getRec.Code)
	}

	blockedMod := deploymentorchestrator.BuildModule(deploymentorchestrator.ModuleDeps{
		DB:           db,
		KubeClient:   kubeClient,
		SecurityGate: stubSecurityGate{admitted: false, reason: "critical CVE-2026-0001 detected"},
		PolicyGate:   stubPolicyGate{allowed: true},
	})
	blockedMux := http.NewServeMux()
	blockedMod.RegisterRoutes(blockedMux)

	bReq := httptest.NewRequest(http.MethodPost, "/api/v1/deployments", bytes.NewReader(raw))
	bRec := httptest.NewRecorder()
	middlewaretest.As(blockedMux).ServeHTTP(bRec, bReq)
	if bRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when security gate blocks, got %d: %s", bRec.Code, bRec.Body.String())
	}

	noClusterMod := deploymentorchestrator.BuildModule(deploymentorchestrator.ModuleDeps{
		DB:           db,
		SecurityGate: stubSecurityGate{admitted: true},
		PolicyGate:   stubPolicyGate{allowed: true},
	})
	noClusterMux := http.NewServeMux()
	noClusterMod.RegisterRoutes(noClusterMux)

	nReq := httptest.NewRequest(http.MethodPost, "/api/v1/deployments", bytes.NewReader(raw))
	nRec := httptest.NewRecorder()
	middlewaretest.As(noClusterMux).ServeHTTP(nRec, nReq)
	if nRec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 fail-closed when k8s client unavailable, got %d: %s", nRec.Code, nRec.Body.String())
	}
	if err := mod.VerifyChainOrder(); err != nil {
		t.Fatalf("H-63 step chain order verification failed: %v", err)
	}
	mnaReq := httptest.NewRequest(http.MethodPost, "/api/v1/deployments/settings", nil)
	mnaRec := httptest.NewRecorder()
	middlewaretest.As(mux).ServeHTTP(mnaRec, mnaReq)
	if mnaRec.Code != http.StatusMethodNotAllowed || mnaRec.Header().Get("Allow") != "GET, PUT" || !strings.Contains(mnaRec.Header().Get("Content-Type"), "application/problem+json") {
		t.Fatalf("AP-01/AP-31: expected 405 problem+json with Allow: GET, PUT, got %d ct=%q allow=%q", mnaRec.Code, mnaRec.Header().Get("Content-Type"), mnaRec.Header().Get("Allow"))
	}
	assertTemporalEngineEndToEnd(t, db, tenant, raw)
}

func assertTemporalEngineEndToEnd(t *testing.T, db *sql.DB, tenant string, raw []byte) {
	t.Helper()
	fakeCS := k8sfake.NewSimpleClientset()
	engine := &testTemporalProcessEngine{}
	mod := deploymentorchestrator.BuildModule(deploymentorchestrator.ModuleDeps{
		DB:            db,
		KubeClient:    k8sclient.NewKubernetesClient(fakeCS, resilience.DefaultResilienceConfig()),
		SecurityGate:  stubSecurityGate{admitted: true},
		PolicyGate:    stubPolicyGate{allowed: true},
		Ecosystem:     stubEcosystem{},
		ProcessEngine: engine,
	})
	engine.bindSteps(mod.Steps())
	mux := http.NewServeMux()
	mod.RegisterRoutes(mux)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/deployments", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	middlewaretest.As(mux).ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 via injected Temporal ProcessEngine, got %d: %s", rec.Code, rec.Body.String())
	}
	assertPersistedRunReady(t, mux, tenant, rec.Body.Bytes())
}

func assertPersistedRunReady(t *testing.T, mux *http.ServeMux, tenant string, created []byte) {
	t.Helper()
	var resp struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(created, &resp); err != nil || resp.Data.ID == "" {
		t.Fatalf("decode created run: %v", err)
	}
	rec := httptest.NewRecorder()
	middlewaretest.As(mux).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/deployments/"+resp.Data.ID+"?tenant_id="+tenant, nil))
	var got struct {
		Data struct {
			Status string `json:"status"`
		} `json:"data"`
	}
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &got) != nil || got.Data.Status != "READY" {
		t.Fatalf("expected persisted READY run, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestDeploymentOrchestrator_StrictRequiredFieldsDC03(t *testing.T) {
	assertDC03RulesAndServiceRejection(t)
	fakeCS := k8sfake.NewSimpleClientset()
	mod := deploymentorchestrator.BuildModule(deploymentorchestrator.ModuleDeps{
		KubeClient:   k8sclient.NewKubernetesClient(fakeCS, resilience.DefaultResilienceConfig()),
		SecurityGate: stubSecurityGate{admitted: true},
		PolicyGate:   stubPolicyGate{allowed: true},
	})
	mux := http.NewServeMux()
	mod.RegisterRoutes(mux)

	cases := []struct {
		name    string
		method  string
		target  string
		payload map[string]any
	}{
		{
			name:   "empty_tenant_id_post",
			method: http.MethodPost,
			target: "/api/v1/deployments",
			payload: map[string]any{
				"tenant_id":        "",
				"service_name":     "demo-orders-service",
				"environment":      "staging",
				"image_repository": "ghcr.io/org/demo-orders-service",
				"image_digest":     "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
			},
		},
		{
			name:   "empty_environment_post",
			method: http.MethodPost,
			target: "/api/v1/deployments",
			payload: map[string]any{
				"tenant_id":        "acme-corp",
				"service_name":     "demo-orders-service",
				"environment":      "",
				"image_repository": "ghcr.io/org/demo-orders-service",
				"image_digest":     "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
			},
		},
		{
			name:   "missing_tenant_id_list",
			method: http.MethodGet,
			target: "/api/v1/deployments",
		},
		{
			name:   "missing_tenant_id_get",
			method: http.MethodGet,
			target: "/api/v1/deployments/drun_missing",
		},
	}

	for _, tc := range cases {
		var body *bytes.Reader
		if tc.payload != nil {
			raw, _ := json.Marshal(tc.payload)
			body = bytes.NewReader(raw)
		} else {
			body = bytes.NewReader(nil)
		}
		req := httptest.NewRequest(tc.method, tc.target, body)
		if tc.payload != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		middlewaretest.As(mux).ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("%s: expected 400 Bad Request, got %d: %s", tc.name, rec.Code, rec.Body.String())
		}
	}
}

func hex8() string {
	return strings.ReplaceAll(uuid.NewString(), "-", "")[:8]
}

func isValidationError(err error) bool {
	appErr, ok := sharedErrors.AsApplicationError(err)
	return ok && appErr.StatusCode == http.StatusBadRequest && appErr.CanonicalCode == "VALIDATION_FAILED"
}

func assertDC03RulesAndServiceRejection(t *testing.T) {
	t.Helper()
	valid := contracts.DeployRequest{
		TenantID: "acme", ServiceName: "orders-api", Environment: "prod",
		ImageRepository: "ghcr.io/org/orders", ImageDigest: "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
	}
	noTenant := valid
	noTenant.TenantID = ""
	if _, err := rules.NormalizeAndValidate(noTenant); !isValidationError(err) {
		t.Fatalf("expected ValidationError for empty tenant_id, got %v", err)
	}
	noEnv := valid
	noEnv.Environment = ""
	if _, err := rules.NormalizeAndValidate(noEnv); !isValidationError(err) {
		t.Fatalf("expected ValidationError for empty environment, got %v", err)
	}
	norm, err := rules.NormalizeAndValidate(valid)
	if err != nil || norm.Namespace != "prod" || norm.Port != 8080 || norm.Replicas != 1 || norm.Strategy != "rolling" {
		t.Fatalf("expected optional defaults preserved, got norm=%+v err=%v", norm, err)
	}
	svc := service.NewDeploymentOrchestratorService(adapters.NewPostgresOrchestratorRepository(nil), nil, nil, nil)
	if _, err := svc.GetRun(context.Background(), "", "drun_1"); !isValidationError(err) {
		t.Fatalf("expected ValidationError on GetRun with empty tenant_id, got %v", err)
	}
	if _, err := svc.ListRuns(context.Background(), ""); !isValidationError(err) {
		t.Fatalf("expected ValidationError on ListRuns with empty tenant_id, got %v", err)
	}
}
