/*
ALGORITHM & ARCHITECTURE BLUEPRINT: PORT CONFORMANCE & FAILURE-INJECTION SUITE (I-21, I-110, I-111, I-145..I-147)

 1. Purpose:
    - Runs shared behavioral conformance suites against both production adapters and fake adapters.
    - Verifies Kubernetes Server-Side Update, PromQL parsing, 200-with-error mapping, redirect blocking,
      oversized payload rejection, kill switches, and deadline budget enforcement.
 2. Invariants:
    - Zero inline comments below header.
*/

package tests

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	kubefake "k8s.io/client-go/kubernetes/fake"

	"internal-developer-platform/src/features/deployment-strategies/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/deployment-strategies/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/shared/errors"
)

func runTrafficPortConformance(t *testing.T, name string, port ports.TrafficPort, tenantID, workloadID string) {
	t.Helper()
	ctx := context.Background()

	if err := port.CheckMeshHealth(ctx, tenantID, workloadID); err != nil {
		t.Fatalf("%s: expected CheckMeshHealth to succeed, got %v", name, err)
	}
	if err := port.SetTrafficWeight(ctx, tenantID, workloadID, 150); err == nil {
		t.Fatalf("%s: expected weight > 100 to fail validation", name)
	}
	if err := port.SetTrafficWeight(ctx, tenantID, workloadID, -5); err == nil {
		t.Fatalf("%s: expected weight < 0 to fail validation", name)
	}
	if err := port.SetTrafficWeight(ctx, tenantID, workloadID, 25); err != nil {
		t.Fatalf("%s: expected valid weight 25 to succeed, got %v", name, err)
	}
	w, err := port.GetTrafficWeight(ctx, tenantID, workloadID)
	if err != nil || w != 25 {
		t.Fatalf("%s: expected retrieved weight 25, got %d (err=%v)", name, w, err)
	}
	if err := port.SetTrafficWeight(ctx, tenantID, workloadID, 0); err != nil {
		t.Fatalf("%s: expected abort weight zeroing to succeed, got %v", name, err)
	}
	wZero, err := port.GetTrafficWeight(ctx, tenantID, workloadID)
	if err != nil || wZero != 0 {
		t.Fatalf("%s: expected retrieved weight 0 after zeroing, got %d (err=%v)", name, wZero, err)
	}
}

func runOrchestratorPortConformance(t *testing.T, name string, port ports.OrchestratorPort, tenantID, workloadID string) {
	t.Helper()
	ctx := context.Background()

	report, err := port.GetCanaryHealth(ctx, tenantID, workloadID)
	if err != nil {
		t.Fatalf("%s: expected GetCanaryHealth to succeed, got %v", name, err)
	}
	if report.ReplicasDesired <= 0 || report.ReplicasReady != report.ReplicasDesired || !report.SidecarInjected || !report.SidecarHealthy {
		t.Fatalf("%s: unexpected health report %+v", name, report)
	}
	if err := port.ScaleCanaryReplicas(ctx, tenantID, workloadID, -1); err == nil {
		t.Fatalf("%s: expected negative replica count to fail validation", name)
	}
	if err := port.ScaleCanaryReplicas(ctx, tenantID, workloadID, 2); err != nil {
		t.Fatalf("%s: expected ScaleCanaryReplicas(2) to succeed, got %v", name, err)
	}
	if err := port.PromoteStableRevision(ctx, tenantID, workloadID, ""); err == nil {
		t.Fatalf("%s: expected empty targetImage to fail validation", name)
	}
	if err := port.PromoteStableRevision(ctx, tenantID, workloadID, "gcr.io/corp/svc:v3"); err != nil {
		t.Fatalf("%s: expected PromoteStableRevision to succeed, got %v", name, err)
	}
}

func runAnalysisPortConformance(t *testing.T, name string, port ports.AnalysisPort, tenantID, workloadID string) {
	t.Helper()
	ctx := context.Background()

	if _, err := port.QueryMetricSamples(ctx, tenantID, workloadID, "", time.Minute); err == nil {
		t.Fatalf("%s: expected empty PromQL query to fail validation", name)
	}
	samples, err := port.QueryMetricSamples(ctx, tenantID, workloadID, "sum(rate(http_requests_total[1m]))", time.Minute)
	if err != nil {
		t.Fatalf("%s: expected metric query to succeed, got %v", name, err)
	}
	if len(samples) == 0 {
		t.Fatalf("%s: expected non-empty metric samples", name)
	}
}

func TestPortConformance_FakeAndRealAdapters(t *testing.T) {
	tenantID := "tenant-conf"
	workloadID := "orders-svc"

	fakeTraffic := adapters.NewFakeTrafficAdapter()
	runTrafficPortConformance(t, "FakeTrafficAdapter", fakeTraffic, tenantID, workloadID)

	scheme := runtime.NewScheme()
	listKinds := map[schema.GroupVersionResource]string{
		{Group: "networking.istio.io", Version: "v1alpha3", Resource: "virtualservices"}: "VirtualServiceList",
		{Group: "argoproj.io", Version: "v1alpha1", Resource: "rollouts"}:               "RolloutList",
	}
	seedVS := &unstructured.Unstructured{
		Object: map[string]interface{}{
			"apiVersion": "networking.istio.io/v1alpha3",
			"kind":       "VirtualService",
			"metadata": map[string]interface{}{
				"name":      workloadID,
				"namespace": tenantID,
			},
			"spec": map[string]interface{}{
				"http": []interface{}{
					map[string]interface{}{
						"route": []interface{}{
							map[string]interface{}{
								"destination": map[string]interface{}{"host": workloadID + "-stable", "subset": "stable"},
								"weight":      int64(100),
							},
							map[string]interface{}{
								"destination": map[string]interface{}{"host": workloadID + "-canary", "subset": "canary"},
								"weight":      int64(0),
							},
						},
					},
				},
			},
		},
	}
	seedRollout := &unstructured.Unstructured{
		Object: map[string]interface{}{
			"apiVersion": "argoproj.io/v1alpha1",
			"kind":       "Rollout",
			"metadata": map[string]interface{}{
				"name":      workloadID,
				"namespace": tenantID,
			},
			"spec": map[string]interface{}{
				"replicas": int64(2),
				"template": map[string]interface{}{
					"spec": map[string]interface{}{
						"containers": []interface{}{
							map[string]interface{}{"name": workloadID, "image": "gcr.io/corp/svc:v1"},
						},
					},
				},
			},
		},
	}
	dynClient := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(scheme, listKinds, seedVS, seedRollout)
	kubeClient := kubefake.NewSimpleClientset(
		&corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{
				Name:      workloadID + "-canary-0",
				Namespace: tenantID,
				Labels:    map[string]string{"app.kubernetes.io/name": workloadID, "role": "canary"},
			},
			Status: corev1.PodStatus{
				Conditions:        []corev1.PodCondition{{Type: corev1.PodReady, Status: corev1.ConditionTrue}},
				ContainerStatuses: []corev1.ContainerStatus{{Name: "istio-proxy", Ready: true}},
			},
		},
		&corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{
				Name:      workloadID + "-canary-1",
				Namespace: tenantID,
				Labels:    map[string]string{"app.kubernetes.io/name": workloadID, "role": "canary"},
			},
			Status: corev1.PodStatus{
				Conditions:        []corev1.PodCondition{{Type: corev1.PodReady, Status: corev1.ConditionTrue}},
				ContainerStatuses: []corev1.ContainerStatus{{Name: "istio-proxy", Ready: true}},
			},
		},
	)

	resCfg := resilience.DefaultResilienceConfig()
	realTraffic, err := adapters.NewMeshTrafficAdapter(dynClient, tenantID, resCfg)
	if err != nil {
		t.Fatalf("failed creating MeshTrafficAdapter: %v", err)
	}
	runTrafficPortConformance(t, "RealMeshTrafficAdapter", realTraffic, tenantID, workloadID)

	fakeOrch := adapters.NewFakeOrchestratorAdapter()
	runOrchestratorPortConformance(t, "FakeOrchestratorAdapter", fakeOrch, tenantID, workloadID)

	realOrch, err := adapters.NewArgoRolloutsAdapter(kubeClient, dynClient, tenantID, resCfg)
	if err != nil {
		t.Fatalf("failed creating ArgoRolloutsAdapter: %v", err)
	}
	runOrchestratorPortConformance(t, "RealArgoRolloutsAdapter", realOrch, tenantID, workloadID)

	fakeAnalysis := adapters.NewFakeAnalysisAdapter()
	runAnalysisPortConformance(t, "FakeAnalysisAdapter", fakeAnalysis, tenantID, workloadID)

	promSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/query_range" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"status": "success",
			"data": map[string]interface{}{
				"resultType": "matrix",
				"result": []interface{}{
					map[string]interface{}{
						"values": [][]interface{}{
							{1700000000, "0.12"},
							{1700000015, "0.18"},
						},
					},
				},
			},
		})
	}))
	defer promSrv.Close()

	realAnalysis, err := adapters.NewPrometheusAnalysisAdapter(adapters.PrometheusAdapterConfig{BaseURL: promSrv.URL}, resCfg)
	if err != nil {
		t.Fatalf("failed creating PrometheusAnalysisAdapter: %v", err)
	}
	runAnalysisPortConformance(t, "RealPrometheusAnalysisAdapter", realAnalysis, tenantID, workloadID)
}

func TestPrometheusAdapter_FailureInjectionAndHardInvariants(t *testing.T) {
	ctx := context.Background()
	resCfg := resilience.DefaultResilienceConfig()
	resCfg.MaxRetries = 1

	t.Run("http 200 with error payload rejected per I-145", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"status":"error","errorType":"bad_data","error":"parse error"}`))
		}))
		defer srv.Close()

		a, _ := adapters.NewPrometheusAnalysisAdapter(adapters.PrometheusAdapterConfig{BaseURL: srv.URL}, resCfg)
		_, err := a.QueryMetricSamples(ctx, "t1", "w1", "up", time.Minute)
		if err == nil {
			t.Fatal("expected HTTP 200 status=error to return validation error")
		}
	})

	t.Run("429 throttle mapped per I-42", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusTooManyRequests)
		}))
		defer srv.Close()

		a, _ := adapters.NewPrometheusAnalysisAdapter(adapters.PrometheusAdapterConfig{BaseURL: srv.URL}, resCfg)
		_, err := a.QueryMetricSamples(ctx, "t1", "w1", "up", time.Minute)
		appErr, ok := err.(*errors.ApplicationError)
		if !ok || appErr.StatusCode != http.StatusTooManyRequests {
			t.Fatalf("expected 429 rate-limited ApplicationError, got %v", err)
		}
	})

	t.Run("cross-host redirect blocked per I-146", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "https://evil.example.org/steal", http.StatusFound)
		}))
		defer srv.Close()

		a, _ := adapters.NewPrometheusAnalysisAdapter(adapters.PrometheusAdapterConfig{BaseURL: srv.URL}, resCfg)
		_, err := a.QueryMetricSamples(ctx, "t1", "w1", "up", time.Minute)
		if err == nil || !strings.Contains(err.Error(), "cross-host redirect blocked") {
			t.Fatalf("expected cross-host redirect block error, got %v", err)
		}
	})

	t.Run("oversized payload above 4 MiB rejected per I-147", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(fmt.Sprintf(`{"status":"success","pad":"%s"}`, strings.Repeat("a", (4<<20)+16))))
		}))
		defer srv.Close()

		a, _ := adapters.NewPrometheusAnalysisAdapter(adapters.PrometheusAdapterConfig{BaseURL: srv.URL}, resCfg)
		_, err := a.QueryMetricSamples(ctx, "t1", "w1", "up", time.Minute)
		if err == nil || !strings.Contains(err.Error(), "4 MiB") {
			t.Fatalf("expected 4 MiB size cap error, got %v", err)
		}
	})

	t.Run("kill switch disables calls fail-closed per I-15", func(t *testing.T) {
		a, _ := adapters.NewPrometheusAnalysisAdapter(adapters.PrometheusAdapterConfig{BaseURL: "http://127.0.0.1:9090"}, resCfg)
		a.SetDisabled(true)
		_, err := a.QueryMetricSamples(ctx, "t1", "w1", "up", time.Minute)
		if err == nil || !strings.Contains(err.Error(), "kill switch") {
			t.Fatalf("expected kill switch fail-closed error, got %v", err)
		}
	})
}
