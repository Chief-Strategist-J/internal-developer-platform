/*
ALGORITHM & ARCHITECTURE BLUEPRINT: APP ROLLOUT ENDPOINT TESTS

  - Real Postgres (DATABASE_URL) and the real cluster of the current kubeconfig with Istio; skipped when either is missing.
  - Each run owns a namespace and tenants and removes the namespace afterwards.
*/
package tests

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"

	"internal-developer-platform/src/app/bridges"
	deploymentstrategies "internal-developer-platform/src/features/deployment-strategies"
	"internal-developer-platform/src/features/deployment-strategies/internal/contracts"
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

const (
	testWorkload = "p4-web"
	testImage    = "registry.k8s.io/pause@sha256:bb6ed397957e9ca7c65ada0db5c5d1c707c9c8afc80a94acbe69f3ae76988f0c"
)

type rolloutEnv struct {
	mux                            *http.ServeMux
	dyn                            dynamic.Interface
	tenant, namespace, app, planID string
	cluster                        string
	cfg                            *config.AppConfig
	module                         *deploymentstrategies.DeploymentStrategiesModule
}

func newRolloutEnv(t *testing.T) *rolloutEnv {
	t.Helper()
	t.Setenv("JWT_SECRET", hex26()+hex26())
	db := openDatabase(t)
	cfg, err := config.LoadConfig("../../../../config")
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	cfg.FeatureFlags.EnableMeshRouting = true
	env := &rolloutEnv{tenant: newTenant("p4"), namespace: "p4-test-" + hex26()[:8], app: "app_" + hex26(), cluster: cfg.Mesh.ClusterIDs[0]}
	env.startCluster(t, cfg.Kubernetes.ClusterInfo.TenantLabelKey)
	env.cfg = cfg
	rbacMW := bridges.NewRBACMiddlewareFromDB(db, cfg)
	module := deploymentstrategies.BuildModule(deploymentstrategies.ModuleDeps{DB: db, Config: cfg, RBACMiddleware: rbacMW})
	module.SetAppDirectory(bridges.NewStrategiesAppDirectoryFromDB(db, cfg))
	insertApplication(t, db, env.tenant, env.app)
	env.mux = http.NewServeMux()
	module.RegisterRoutes(env.mux)
	env.module = module
	_, env.planID = newPlanIDs()
	plan := contracts.RolloutPlan{
		ID: env.planID, PublicID: env.planID, TenantID: env.tenant, Name: env.planID,
		StrategyType: contracts.StrategyType("CANARY"), Replicas: 1, FailureThreshold: 1,
		Steps: []contracts.CanaryStep{{WeightPct: 10}}, Version: 1, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}
	if err := newRepo(t).CreatePlan(context.Background(), plan); err != nil {
		t.Fatalf("create plan: %v", err)
	}
	return env
}

func insertApplication(t *testing.T, db *sql.DB, tenant, app string) {
	t.Helper()
	tx, err := db.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec("SELECT set_config('app.current_tenant_id', $1, true)", tenant); err != nil {
		t.Fatalf("set tenant: %v", err)
	}
	if _, err := tx.Exec(`INSERT INTO deployment_orchestrator.applications
		(tenant_id, id, name, display_name, description, status, source_json, owner_team, labels_json, version, created_at, updated_at)
		VALUES ($1, $2, $3, $4, '', 'ACTIVE', '{}'::jsonb, 'platform', '{}'::jsonb, 1, now(), now())`, tenant, app, testWorkload, testWorkload); err != nil {
		t.Fatalf("insert application: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}
}

func (e *rolloutEnv) startCluster(t *testing.T, tenantLabel string) {
	t.Helper()
	restCfg, err := clientcmd.BuildConfigFromFlags("", clientcmd.RecommendedHomeFile)
	if err != nil {
		t.Skipf("no kubeconfig: %v", err)
	}
	kube := kubernetes.NewForConfigOrDie(restCfg)
	e.dyn = dynamic.NewForConfigOrDie(restCfg)
	ns := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: e.namespace, Labels: map[string]string{tenantLabel: e.tenant}}}
	if _, err := kube.CoreV1().Namespaces().Create(context.Background(), ns, metav1.CreateOptions{}); err != nil {
		t.Skipf("cluster unreachable: %v", err)
	}
	t.Cleanup(func() {
		_ = kube.CoreV1().Namespaces().Delete(context.Background(), e.namespace, metav1.DeleteOptions{})
	})
	e.createSubsets(t)
	for _, subset := range []string{contracts.SubsetStable, contracts.SubsetCanary} {
		startPod(t, kube, e.namespace, subset)
	}
}

func (e *rolloutEnv) createSubsets(t *testing.T) {
	t.Helper()
	subset := func(name string) interface{} {
		return map[string]interface{}{"name": name, "labels": map[string]interface{}{"version": name}}
	}
	rule := &unstructured.Unstructured{Object: map[string]interface{}{
		"apiVersion": "networking.istio.io/v1alpha3", "kind": "DestinationRule",
		"metadata": map[string]interface{}{"name": testWorkload},
		"spec":     map[string]interface{}{"host": testWorkload, "subsets": []interface{}{subset(contracts.SubsetStable), subset(contracts.SubsetCanary)}},
	}}
	gvr := schema.GroupVersionResource{Group: "networking.istio.io", Version: "v1alpha3", Resource: "destinationrules"}
	if _, err := e.dyn.Resource(gvr).Namespace(e.namespace).Create(context.Background(), rule, metav1.CreateOptions{}); err != nil {
		t.Skipf("istio not installed: %v", err)
	}
}

func startPod(t *testing.T, kube kubernetes.Interface, namespace, subset string) {
	t.Helper()
	pods := kube.CoreV1().Pods(namespace)
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: testWorkload + "-" + subset, Labels: map[string]string{"version": subset}},
		Spec:       restrictedPod(),
	}
	if _, err := pods.Create(context.Background(), pod, metav1.CreateOptions{}); err != nil {
		t.Fatalf("create pod: %v", err)
	}
	for deadline := time.Now().Add(time.Minute); time.Now().Before(deadline); time.Sleep(time.Second) {
		got, err := pods.Get(context.Background(), pod.Name, metav1.GetOptions{})
		if err == nil && len(got.Status.ContainerStatuses) == 1 && got.Status.ContainerStatuses[0].Ready {
			return
		}
	}
	t.Fatalf("pod %s not ready", pod.Name)
}

func restrictedPod() corev1.PodSpec {
	yes, no, user := true, false, int64(65535)
	limits := corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("10m"), corev1.ResourceMemory: resource.MustParse("16Mi")}
	return corev1.PodSpec{
		AutomountServiceAccountToken: &no,
		SecurityContext:              &corev1.PodSecurityContext{RunAsNonRoot: &yes, RunAsUser: &user, SeccompProfile: &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeRuntimeDefault}},
		Containers: []corev1.Container{{
			Name: "app", Image: testImage, Resources: corev1.ResourceRequirements{Requests: limits, Limits: limits},
			SecurityContext: &corev1.SecurityContext{AllowPrivilegeEscalation: &no, ReadOnlyRootFilesystem: &yes, Capabilities: &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}}},
		}},
	}
}

func (e *rolloutEnv) call(tenant, method, path, body string, headers ...string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "/api/v1/apps/"+e.app+"/rollouts"+path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	id := "p4-tester-" + tenant
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"sub": id, "jti": hex26(), "tenantId": tenant, "roles": []string{authz.RolePlatformAdmin},
		"iss": e.cfg.Auth.Issuer, "exp": time.Now().Add(time.Minute).Unix(),
	}).SignedString([]byte(e.cfg.Auth.JWTSecret))
	if err != nil {
		panic(err)
	}
	req.Header.Set(constants.HeaderAuthorization, constants.BearerPrefix+token)
	req.Header.Set(constants.HeaderXTenantID, tenant)
	rec := httptest.NewRecorder()
	e.mux.ServeHTTP(rec, req)
	return rec
}

func expectStatus(t *testing.T, rec *httptest.ResponseRecorder, want int, what string) {
	t.Helper()
	if rec.Code != want {
		t.Errorf("%s: status %d, want %d: %s", what, rec.Code, want, rec.Body.String())
	}
}

func (e *rolloutEnv) seed(t *testing.T) string {
	t.Helper()
	_, id := newExecIDs()
	now := time.Now().UTC()
	err := newRepo(t).CreateExecution(context.Background(), contracts.RolloutExecution{
		ID: id, PublicID: id, TenantID: e.tenant, PlanID: e.planID, WorkloadID: testWorkload, TargetImage: testImage,
		Status: contracts.RolloutStatusRoutingStep, AppID: e.app, Environment: "dev", Namespace: e.namespace,
		ClusterID: e.cluster, CurrentWeightPct: 0, Version: 1, CreatedAt: now, UpdatedAt: now,
	})
	if err != nil {
		t.Fatalf("seed execution: %v", err)
	}
	return "/" + id
}

func version(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var body struct {
		Data struct {
			Version int `json:"version"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return strconv.Quote(strconv.Itoa(body.Data.Version))
}

func TestAppRolloutEndpoints(t *testing.T) {
	env := newRolloutEnv(t)
	t.Run("create rejects", env.testCreateRejects)
	t.Run("create", env.testCreate)
	t.Run("lifecycle", env.testLifecycle)
	t.Run("rollback stops the active rollout", env.testStopForRollback)
}

func (e *rolloutEnv) createBody(namespace, cluster string) string {
	body, _ := json.Marshal(contracts.CreateAppRolloutRequest{
		PlanID: e.planID, Environment: "dev", ClusterID: cluster, Namespace: namespace, WorkloadID: testWorkload, TargetImage: testImage,
	})
	return string(body)
}

func (e *rolloutEnv) testCreateRejects(t *testing.T) {
	expectStatus(t, e.call(e.tenant, http.MethodPost, "", `{"bogus":1}`), http.StatusBadRequest, "unknown field")
	expectStatus(t, e.call(e.tenant, http.MethodPost, "", `{}`), http.StatusBadRequest, "missing fields")
	expectStatus(t, e.call(e.tenant, http.MethodPost, "", e.createBody(e.namespace, "nowhere")), http.StatusNotFound, "unknown cluster")
	expectStatus(t, e.call(newTenant("p4other"), http.MethodPost, "", e.createBody(e.namespace, e.cluster)), http.StatusNotFound, "foreign namespace")
}

func (e *rolloutEnv) testCreate(t *testing.T) {
	rec := e.call(e.tenant, http.MethodPost, "", e.createBody(e.namespace, e.cluster))
	expectStatus(t, rec, http.StatusAccepted, "create")
	if rec.Header().Get("Location") == "" {
		t.Error("create: no Location header")
	}
}

func (e *rolloutEnv) testLifecycle(t *testing.T) {
	id := e.seed(t)
	other := newTenant("p4other")
	for _, path := range []string{id, id + "/status", id + "/metrics", id + "/events"} {
		expectStatus(t, e.call(e.tenant, http.MethodGet, path, ""), http.StatusOK, "get "+path)
		expectStatus(t, e.call(other, http.MethodGet, path, ""), http.StatusNotFound, "other tenant get "+path)
	}
	expectStatus(t, e.call(e.tenant, http.MethodGet, "", ""), http.StatusOK, "list")
	for _, action := range []string{"pause", "resume", "promote"} {
		expectStatus(t, e.call(other, http.MethodPost, id+"/"+action, ""), http.StatusNotFound, "other tenant "+action)
	}
	e.testTraffic(t, id, other)
	expectStatus(t, e.call(e.tenant, http.MethodPost, id+"/pause", ""), http.StatusOK, "pause")
	expectStatus(t, e.call(e.tenant, http.MethodPost, id+"/pause", ""), http.StatusConflict, "pause twice")
	expectStatus(t, e.call(e.tenant, http.MethodPost, id+"/abort", `{}`), http.StatusBadRequest, "abort without reason")
	expectStatus(t, e.call(other, http.MethodPost, id+"/abort", `{"reason":"x"}`), http.StatusNotFound, "other tenant abort")
	expectStatus(t, e.call(other, http.MethodPost, id+"/rollback", `{"reason":"x"}`), http.StatusNotFound, "other tenant rollback")
	expectStatus(t, e.call(e.tenant, http.MethodPost, id+"/abort", `{"reason":"test"}`), http.StatusOK, "abort")
	expectStatus(t, e.call(e.tenant, http.MethodPost, id+"/rollback", `{"reason":"test"}`), http.StatusConflict, "rollback after abort")
}

func (e *rolloutEnv) testStopForRollback(t *testing.T) {
	id := e.seed(t)
	if err := e.module.StopDeployRollout(context.Background(), e.tenant, e.namespace, testWorkload, "bad release"); err != nil {
		t.Fatalf("stop: %v", err)
	}
	if got := e.call(e.tenant, http.MethodGet, id, "").Body.String(); !strings.Contains(got, string(contracts.RolloutStatusAborted)) {
		t.Errorf("rollout still active: %s", got)
	}
}

func (e *rolloutEnv) testTraffic(t *testing.T, id, other string) {
	body := `{"destinations":[{"subset":"stable","weight":80},{"subset":"canary","weight":20}]}`
	current := version(t, e.call(e.tenant, http.MethodGet, id, ""))
	expectStatus(t, e.call(e.tenant, http.MethodPut, id+"/traffic", body), http.StatusPreconditionRequired, "no If-Match")
	expectStatus(t, e.call(e.tenant, http.MethodPut, id+"/traffic", body, "If-Match", `"999"`), http.StatusPreconditionFailed, "stale If-Match")
	expectStatus(t, e.call(other, http.MethodPut, id+"/traffic", body, "If-Match", current), http.StatusNotFound, "other tenant traffic")
	expectStatus(t, e.call(e.tenant, http.MethodPut, id+"/traffic", body, "If-Match", current), http.StatusOK, "traffic")
}
