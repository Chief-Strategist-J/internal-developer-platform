/*
ALGORITHM & ARCHITECTURE BLUEPRINT: APPLICATION DEPLOYMENT EXECUTION TEST (V.3 role 12)

 1. Role:
    - Runs application deployments through the executor with the composed image, policy and identity gates
    on real PostgreSQL, Redis and a real cluster.
 2. Invariants:
    - Runs only when DATABASE_URL, KUBECONFIG and APP_EXECUTION_TEST_IMAGE (repository@digest) are set.
    - Zero Fake/Mock/Stub/InMemory types; namespaces it creates are deleted.
*/
package app

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	_ "github.com/lib/pq"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"internal-developer-platform/src/app/apptest"
	"internal-developer-platform/src/app/bridges"
	deploymentorchestrator "internal-developer-platform/src/features/deployment-orchestrator"
	deploymentstrategies "internal-developer-platform/src/features/deployment-strategies"
	identityintegration "internal-developer-platform/src/features/identity-integration"
	imagesecurity "internal-developer-platform/src/features/image-security"
	policyascode "internal-developer-platform/src/features/policy-as-code"
	k8sclient "internal-developer-platform/src/infra/clients/kubernetes"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/middleware/middlewaretest"
	"internal-developer-platform/src/shared/constants"
)

type deployRun struct {
	mux    *http.ServeMux
	tenant string
	appID  string
	ns     string
}

type deployItem struct {
	Status  string `json:"status"`
	Failure *struct {
		Category string `json:"category"`
		Message  string `json:"message"`
	} `json:"failure"`
}

func executionModule(t *testing.T, client *k8sclient.KubernetesClient) *http.ServeMux {
	t.Helper()
	cfg, err := config.LoadConfig("../../config/default.yaml")
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	cfg.Temporal.OutcomeReaperIntervalSeconds, cfg.Temporal.FinalizeTimeoutSeconds = 1, 10
	cfg.Temporal.ProcessDeadlineSecs = 45
	db, err := sql.Open("postgres", os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	idem := middlewaretest.NewIdempotencyMiddleware()
	strategies := deploymentstrategies.BuildModule(deploymentstrategies.ModuleDeps{DB: db, Config: cfg, RBACMiddleware: bridges.NewRBACMiddlewareFromDB(db, cfg), IdempotencyMiddleware: idem})
	scanner := imagesecurity.BuildModule(imagesecurity.ModuleDeps{DB: db, Config: cfg, IdempotencyMiddleware: idem})
	policy := policyascode.BuildModule(policyascode.ModuleDeps{DB: db, IdempotencyMiddleware: idem})
	identity := identityintegration.BuildModule(identityintegration.ModuleDeps{DB: db, Config: cfg, IdempotencyMiddleware: idem})
	mod := deploymentorchestrator.BuildModule(deploymentorchestrator.ModuleDeps{
		DB: db, Config: cfg, KubeClient: client, IdempotencyMiddleware: idem,
		SecurityGate:  bridges.NewOrchestratorImageSecurityBridge(scanner.BridgeProvider()),
		PolicyGate:    bridges.NewOrchestratorPolicyBridge(policy.BridgeProvider()),
		IdentityGate:  bridges.NewOrchestratorIdentityBridge(identity.BridgeProvider()),
		StrategyPlans: bridges.NewOrchestratorStrategyPlanBridge(strategies.PlanLookup),
	})
	startDeployExecutor(t, mod)
	mux := http.NewServeMux()
	mod.RegisterRoutes(mux)
	strategies.RegisterRoutes(mux)
	return mux
}

func startDeployExecutor(t *testing.T, mod *deploymentorchestrator.DeploymentOrchestratorModule) {
	t.Helper()
	for _, l := range mod.Lifecycles() {
		if l.Name() == "deployment-orchestrator-app-executor" {
			if err := l.Start(context.Background()); err != nil {
				t.Fatalf("start executor: %v", err)
			}
			t.Cleanup(func() { _ = l.Stop(context.Background()) })
			return
		}
	}
	t.Fatal("app executor lifecycle is missing")
}

func (r deployRun) call(t *testing.T, method, path, body string, want int) []byte {
	t.Helper()
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	req.Header.Set(constants.HeaderXTenantID, r.tenant)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "idem-"+uuid.NewString())
	rec := httptest.NewRecorder()
	apptest.As(r.mux).ServeHTTP(rec, req)
	if rec.Code != want {
		t.Fatalf("%s %s: want %d got %d %s", method, path, want, rec.Code, rec.Body.String())
	}
	var env struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return env.Data
}

func newDeployRun(t *testing.T) deployRun {
	t.Helper()
	if os.Getenv("DATABASE_URL") == "" || os.Getenv("KUBECONFIG") == "" || !strings.Contains(os.Getenv("APP_EXECUTION_TEST_IMAGE"), "@") {
		t.Skip("DATABASE_URL, KUBECONFIG and APP_EXECUTION_TEST_IMAGE are required")
	}
	client, err := k8sclient.NewKubernetesClientFromConfig(os.Getenv("KUBECONFIG"), "", resilience.DefaultResilienceConfig())
	if err != nil {
		t.Fatalf("cluster client: %v", err)
	}
	r := deployRun{mux: executionModule(t, client), tenant: "do-exec-" + uuid.NewString()[:12], ns: "do-it-" + uuid.NewString()[:8]}
	api := client.Clientset().CoreV1().Namespaces()
	if _, err := api.Create(context.Background(), &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: r.ns}}, metav1.CreateOptions{}); err != nil {
		t.Fatalf("create namespace: %v", err)
	}
	t.Cleanup(func() { _ = api.Delete(context.Background(), r.ns, metav1.DeleteOptions{}) })
	var app struct {
		ID string `json:"id"`
	}
	data := r.call(t, http.MethodPost, "/api/v1/apps", `{"name":"exec-`+uuid.NewString()[:8]+`"}`, http.StatusCreated)
	if err := json.Unmarshal(data, &app); err != nil {
		t.Fatalf("decode app: %v", err)
	}
	r.appID = app.ID
	return r
}

func (r deployRun) deploy(t *testing.T, environment, digest string) {
	t.Helper()
	repository, _, _ := strings.Cut(os.Getenv("APP_EXECUTION_TEST_IMAGE"), "@")
	body := `{"environment":"` + environment + `","image":{"repository":"` + repository + `","digest":"` + digest + `"},"runtime":{"replicas":1},"strategy":{"type":"ROLLING"}}`
	r.call(t, http.MethodPost, "/api/v1/apps/"+r.appID+"/deployments", body, http.StatusAccepted)
}

func (r deployRun) finished(t *testing.T, count int) []deployItem {
	t.Helper()
	var page struct {
		Items []deployItem `json:"items"`
	}
	for end := time.Now().Add(2 * time.Minute); time.Now().Before(end); time.Sleep(time.Second) {
		if err := json.Unmarshal(r.call(t, http.MethodGet, "/api/v1/apps/"+r.appID+"/deployments", "", http.StatusOK), &page); err != nil {
			t.Fatalf("decode list: %v", err)
		}
		done := 0
		for _, d := range page.Items {
			if d.Status == "SUCCEEDED" || d.Status == "FAILED" || d.Status == "CANCELLED" {
				done++
			}
		}
		if done == count {
			return page.Items
		}
	}
	t.Fatalf("deployments did not finish: %+v", page.Items)
	return nil
}

func (r deployRun) environment(t *testing.T, name string) {
	t.Helper()
	body := `{"name":"` + name + `","target":{"type":"KUBERNETES","clusterId":"kind","namespace":"` + r.ns + `"},"requiresApproval":false}`
	r.call(t, http.MethodPost, "/api/v1/apps/"+r.appID+"/environments", body, http.StatusCreated)
}

func TestAppDeploymentSupersededThenSucceeded(t *testing.T) {
	r := newDeployRun(t)
	r.environment(t, "live")
	_, digest, _ := strings.Cut(os.Getenv("APP_EXECUTION_TEST_IMAGE"), "@")
	r.deploy(t, "live", digest)
	r.deploy(t, "live", digest)
	got := map[string]int{}
	for _, d := range r.finished(t, 2) {
		got[d.Status]++
	}
	if got["SUCCEEDED"] != 1 || got["CANCELLED"] != 1 {
		t.Fatalf("want one succeeded and one cancelled, got %v", got)
	}
}

func TestAppDeploymentBadImageReportsReason(t *testing.T) {
	r := newDeployRun(t)
	r.environment(t, "broken")
	r.deploy(t, "broken", "sha256:"+strings.Repeat("0", 64))
	d := r.finished(t, 1)[0]
	if d.Status != "FAILED" || d.Failure == nil || !strings.Contains(d.Failure.Message, "Image") {
		t.Fatalf("want an image failure reason, got %s %+v", d.Status, d.Failure)
	}
	t.Logf("%s: %s", d.Failure.Category, d.Failure.Message)
}

func TestStrategyDeployAnswersAccepted(t *testing.T) {
	r := newDeployRun(t)
	var created struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	}
	decode := func(data []byte) {
		if err := json.Unmarshal(data, &created); err != nil {
			t.Fatalf("decode: %v", err)
		}
	}
	decode(r.call(t, http.MethodPost, constants.EndpointDeploymentStrategiesPlans,
		`{"name":"plan-`+uuid.NewString()[:8]+`","strategyType":"CANARY","replicas":1,"failureThreshold":1,"steps":[{"weightPct":10}]}`, http.StatusCreated))
	repository, digest, _ := strings.Cut(os.Getenv("APP_EXECUTION_TEST_IMAGE"), "@")
	decode(r.call(t, http.MethodPost, "/api/v1/deployments",
		`{"service_name":"strategy-svc","namespace":"`+r.ns+`","environment":"dev","image_repository":"`+repository+`","image_digest":"`+digest+`","port":8080,"replicas":1,"strategy_id":"`+created.ID+`"}`, http.StatusAccepted))
	for end := time.Now().Add(2 * time.Minute); time.Now().Before(end); time.Sleep(time.Second) {
		decode(r.call(t, http.MethodGet, constants.EndpointDeploymentsPrefix+created.ID, "", http.StatusOK))
		if created.Status != "PENDING" {
			return
		}
	}
	t.Fatalf("strategy deployment stayed %s", created.Status)
}
