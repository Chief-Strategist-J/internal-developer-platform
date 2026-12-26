/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR APP EXECUTION TESTS (V.3 role 12)

 1. Role:
    - Drives application deployments through the REST API and the executor against real PostgreSQL and a real cluster.
 2. Invariants:
    - Runs only when DATABASE_URL and APP_EXECUTION_TEST_IMAGE (repository@digest) are set; namespaces it creates are deleted.
    - Zero Fake/Mock/Stub/InMemory types.
*/
package tests

import (
	"context"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	deploymentorchestrator "internal-developer-platform/src/features/deployment-orchestrator"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/infra/config"
	k8sclient "internal-developer-platform/src/infra/clients/kubernetes"
	"internal-developer-platform/src/infra/middleware/middlewaretest"
	"internal-developer-platform/src/infra/resilience"
)

type appExecEnv struct {
	mux    *http.ServeMux
	tenant string
	appID  string
	ns     string
	image  contracts.ImageRef
}

func appExecImage(t *testing.T) contracts.ImageRef {
	t.Helper()
	repo, digest, ok := strings.Cut(os.Getenv("APP_EXECUTION_TEST_IMAGE"), "@")
	if !ok {
		t.Skip("APP_EXECUTION_TEST_IMAGE not set")
	}
	return contracts.ImageRef{Repository: repo, Digest: digest}
}

func appExecNamespace(t *testing.T, client *k8sclient.KubernetesClient) string {
	t.Helper()
	ns := "do-it-" + uuid.NewString()[:8]
	api := client.Clientset().CoreV1().Namespaces()
	if _, err := api.Create(context.Background(), &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: ns}}, metav1.CreateOptions{}); err != nil {
		t.Fatalf("create namespace: %v", err)
	}
	t.Cleanup(func() { _ = api.Delete(context.Background(), ns, metav1.DeleteOptions{}) })
	return ns
}

func startAppExecutor(t *testing.T, client *k8sclient.KubernetesClient) *http.ServeMux {
	t.Helper()
	cfg := &config.AppConfig{DeploymentOrchestrator: config.DeploymentOrchestratorConfig{MaxAppEnvironments: 10, AsyncOperationPathPrefix: "/api/v1/operations/", ProtectedNamespaces: []string{"istio-system"}}}
	cfg.Temporal.OutcomeReaperIntervalSeconds, cfg.Temporal.FinalizeTimeoutSeconds = 1, 10
	cfg.Temporal.OutcomeReaperBatchSize, cfg.Temporal.ProcessDeadlineSecs = 50, 45
	mod := deploymentorchestrator.BuildModule(deploymentorchestrator.ModuleDeps{DB: openDatabase(t), Config: cfg, KubeClient: client, IdempotencyMiddleware: middlewaretest.NewIdempotencyMiddleware()})
	mux := http.NewServeMux()
	mod.RegisterRoutes(mux)
	for _, l := range mod.Lifecycles() {
		if l.Name() == "deployment-orchestrator-app-executor" {
			if err := l.Start(context.Background()); err != nil {
				t.Fatalf("start executor: %v", err)
			}
			t.Cleanup(func() { _ = l.Stop(context.Background()) })
			return mux
		}
	}
	t.Fatal("app executor lifecycle is missing")
	return nil
}

func newAppExecEnv(t *testing.T) appExecEnv {
	t.Helper()
	image := appExecImage(t)
	client, err := k8sclient.NewKubernetesClientFromConfig(os.Getenv("KUBECONFIG"), "", resilience.ResilienceConfig{})
	if err != nil {
		t.Skipf("no cluster: %v", err)
	}
	mux := startAppExecutor(t, client)
	tenant := "do-exec-" + uuid.NewString()[:12]
	app := registerTestApp(t, mux, tenant, "exec-"+uuid.NewString()[:8])
	return appExecEnv{mux: mux, tenant: tenant, appID: app.ID, ns: appExecNamespace(t, client), image: image}
}

func (e appExecEnv) environment(t *testing.T, name, namespace string, approval bool) {
	t.Helper()
	body := contracts.CreateAppEnvironmentRequest{Name: name, Target: contracts.DeploymentTarget{Type: "KUBERNETES", ClusterID: "kind", Namespace: namespace}, RequiresApproval: approval}
	rec := sendAppsReq(t, e.mux, appsReqSpec{tenant: e.tenant, method: http.MethodPost, path: "/api/v1/apps/" + e.appID + "/environments", body: body})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create environment: %d %s", rec.Code, rec.Body.String())
	}
}

func (e appExecEnv) deploy(t *testing.T, environment string, image contracts.ImageRef, wantCode int) string {
	t.Helper()
	body := contracts.CreateDeploymentRequest{Environment: environment, Image: image, Runtime: contracts.RuntimeSpec{Replicas: 1}, Strategy: contracts.DeploymentStrategy{Type: "ROLLING"}}
	rec := sendAppsReq(t, e.mux, appsReqSpec{tenant: e.tenant, method: http.MethodPost, path: "/api/v1/apps/" + e.appID + "/deployments", body: body})
	if rec.Code != wantCode {
		t.Fatalf("create deployment: want %d got %d %s", wantCode, rec.Code, rec.Body.String())
	}
	return rec.Body.String()
}

func (e appExecEnv) await(t *testing.T, environment string, count int) []contracts.ApplicationDeployment {
	t.Helper()
	var items []contracts.ApplicationDeployment
	for end := time.Now().Add(2 * time.Minute); time.Now().Before(end); time.Sleep(time.Second) {
		rec := sendAppsReq(t, e.mux, appsReqSpec{tenant: e.tenant, method: http.MethodGet, path: "/api/v1/apps/" + e.appID + "/deployments?environment=" + environment})
		items = decodeAppsEnvelope[struct {
			Items []contracts.ApplicationDeployment `json:"items"`
		}](t, rec, http.StatusOK).Items
		done := 0
		for _, d := range items {
			if d.Status == contracts.DeploymentSucceeded || d.Status == contracts.DeploymentFailed || d.Status == contracts.DeploymentCancelled {
				done++
			}
		}
		if done == count {
			return items
		}
	}
	t.Fatalf("deployments of %s did not finish: %+v", environment, items)
	return nil
}

func TestAppExecutionSupersededAndSucceeded(t *testing.T) {
	e := newAppExecEnv(t)
	e.environment(t, "live", e.ns, false)
	e.deploy(t, "live", e.image, http.StatusAccepted)
	e.deploy(t, "live", e.image, http.StatusAccepted)
	got := map[string]int{}
	for _, d := range e.await(t, "live", 2) {
		got[d.Status]++
	}
	if got[contracts.DeploymentSucceeded] != 1 || got[contracts.DeploymentCancelled] != 1 {
		t.Fatalf("want one succeeded and one cancelled, got %v", got)
	}
}

func TestAppExecutionFailuresAreTerminal(t *testing.T) {
	e := newAppExecEnv(t)
	e.environment(t, "reserved", "istio-system", false)
	e.environment(t, "broken", e.ns, false)
	e.environment(t, "gated", e.ns, true)
	e.deploy(t, "gated", e.image, http.StatusUnprocessableEntity)
	e.deploy(t, "reserved", e.image, http.StatusAccepted)
	bad := e.image
	bad.Digest = "sha256:" + strings.Repeat("0", 64)
	e.deploy(t, "broken", bad, http.StatusAccepted)
	for environment, category := range map[string]string{"reserved": contracts.FailurePolicyRejected, "broken": contracts.FailureTimeout} {
		d := e.await(t, environment, 1)[0]
		if d.Failure == nil || d.Failure.Category != category {
			t.Fatalf("%s: want %s, got %+v", environment, category, d.Failure)
		}
		t.Logf("%s: %s %s", environment, d.Failure.Category, d.Failure.Message)
	}
}

func TestAppExecutionNetworkNeedsKubernetes(t *testing.T) {
	e := newAppExecEnv(t)
	docker := contracts.CreateAppEnvironmentRequest{Name: "host", Target: contracts.DeploymentTarget{Type: "DOCKER", HostID: "host-1"}}
	rec := sendAppsReq(t, e.mux, appsReqSpec{tenant: e.tenant, method: http.MethodPost, path: "/api/v1/apps/" + e.appID + "/environments", body: docker})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create environment: %d %s", rec.Code, rec.Body.String())
	}
	e.environment(t, "meshed", e.ns, false)
	network := &contracts.DeploymentNetwork{MeshEnabled: true, Path: "/shop"}
	for environment, want := range map[string]int{"host": http.StatusUnprocessableEntity, "meshed": http.StatusAccepted} {
		body := contracts.CreateDeploymentRequest{Environment: environment, Image: e.image, Runtime: contracts.RuntimeSpec{Replicas: 1}, Strategy: contracts.DeploymentStrategy{Type: "ROLLING"}, Network: network}
		rec = sendAppsReq(t, e.mux, appsReqSpec{tenant: e.tenant, method: http.MethodPost, path: "/api/v1/apps/" + e.appID + "/deployments", body: body})
		if rec.Code != want {
			t.Fatalf("%s: want %d got %d %s", environment, want, rec.Code, rec.Body.String())
		}
	}
	e.await(t, "meshed", 1)
}
