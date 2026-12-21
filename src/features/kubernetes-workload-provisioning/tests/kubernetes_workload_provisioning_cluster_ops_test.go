// Package tests verifies Sections 3-10 cluster, node, namespace, workload, pod, network, storage,
// and configmap/secret-metadata APIs, including Go 1.22 ServeMux coexistence, RBAC, Idempotency,
// ETag/If-Match optimistic concurrency, fail-closed exec, and secret-value non-disclosure.
package tests

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	discoveryv1 "k8s.io/api/discovery/v1"
	networkingv1 "k8s.io/api/networking/v1"
	storagev1 "k8s.io/api/storage/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	k8sversion "k8s.io/apimachinery/pkg/version"
	fakediscovery "k8s.io/client-go/discovery/fake"
	"k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"

	restv1 "internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/api/rest/v1"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/infrastructure/ports"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/service"
	k8sclient "internal-developer-platform/src/infra/clients/kubernetes"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/middleware/middlewaretest"
	"internal-developer-platform/src/shared/constants"
	sharedErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

type stubClusterCatalog struct {
	clusters map[string]ports.RegisteredClusterInfo
}

func (s *stubClusterCatalog) UnregisterCluster(context.Context, string) error { return nil }

func (s *stubClusterCatalog) GetRegisteredCluster(_ context.Context, clusterID string) (*ports.RegisteredClusterInfo, error) {
	c, ok := s.clusters[clusterID]
	if !ok {
		return nil, fmt.Errorf("not found")
	}
	return &c, nil
}

type stubAuthorizer struct{}

func (s *stubAuthorizer) Check(context.Context, authz.CheckRequest) (authz.Decision, *kernel.PortError) {
	return authz.DecisionPermit, nil
}

func (s *stubAuthorizer) AuthenticateAndAuthorizeHTTP(_ context.Context, token string, req authz.RouteCheckRequest) (*authz.SubjectContext, error) {
	switch token {
	case "admin-a":
		return &authz.SubjectContext{
			ID: "u-admin-a", TenantID: "tenant-a",
			Permissions: []authz.Permission{{Resource: authz.ResourceAll, Action: authz.ActionAll}},
		}, nil
	case "dev-a":
		if req.Action != authz.ActionRead {
			return nil, sharedErrors.NewForbiddenError("forbidden")
		}
		return &authz.SubjectContext{
			ID: "u-dev-a", TenantID: "tenant-a",
			Permissions: []authz.Permission{{Resource: authz.ResourceInfrastructure, Action: authz.ActionRead}},
		}, nil
	case "writer-a":
		return &authz.SubjectContext{
			ID: "u-writer-a", TenantID: "tenant-a",
			Permissions: []authz.Permission{
				{Resource: authz.ResourceInfrastructure, Action: authz.ActionRead},
				{Resource: authz.ResourceInfrastructure, Action: authz.ActionWrite},
			},
		}, nil
	case "writer-b":
		return &authz.SubjectContext{
			ID: "u-writer-b", TenantID: "tenant-b",
			Permissions: []authz.Permission{
				{Resource: authz.ResourceInfrastructure, Action: authz.ActionRead},
				{Resource: authz.ResourceInfrastructure, Action: authz.ActionWrite},
			},
		}, nil
	default:
		return nil, sharedErrors.NewUnauthorizedError("unauthorized")
	}
}

func (s *stubAuthorizer) VerifyImpersonation(context.Context, bool, bool, bool) error { return nil }
func (s *stubAuthorizer) VerifyDelegationScope(context.Context, bool, string, string) error {
	return nil
}

var opsMetaDB *sql.DB

func setupOpsMux(t *testing.T, objs ...runtime.Object) (*http.ServeMux, *fake.Clientset, *stubClusterCatalog) {
	t.Helper()
	cs := fake.NewSimpleClientset(objs...)
	fd := cs.Discovery().(*fakediscovery.FakeDiscovery)
	fd.FakedServerVersion = &k8sversion.Info{GitVersion: "v1.31.2-gke.100", Major: "1", Minor: "31", Platform: "linux/amd64", GoVersion: "go1.23.0"}
	cs.Resources = []*metav1.APIResourceList{{
		GroupVersion: "apps/v1",
		APIResources: []metav1.APIResource{{Name: "deployments", Kind: "Deployment", Namespaced: true, Verbs: metav1.Verbs{"get", "list", "create", "update", "delete"}}},
	}}
	cs.PrependReactor("create", "*", func(a k8stesting.Action) (bool, runtime.Object, error) {
		if ca, ok := a.(k8stesting.CreateActionImpl); ok && len(ca.CreateOptions.DryRun) > 0 {
			return true, ca.GetObject(), nil
		}
		if a.GetSubresource() == "eviction" {
			return true, &corev1.Pod{}, nil
		}
		return false, nil, nil
	})
	params := ciParams()
	adapter := adapters.NewClusterInfoAdapter(k8sclient.NewKubernetesClient(cs, resilience.DefaultResilienceConfig()), params)
	svc := service.NewClusterInfoService(adapter, adapter, &ciAudit{}, params).WithClock(time.Now)
	catalog := &stubClusterCatalog{clusters: map[string]ports.RegisteredClusterInfo{}}
	svc.WithCatalogPort(catalog)
	if db, err := openTestDatabase(); err == nil {
		t.Cleanup(func() { _ = db.Close() })
		svc.WithMetadataPort(adapters.NewPostgresClusterMetadataAdapter(db))
		opsMetaDB = db
	}

	rbacMW := middleware.NewRBACMiddleware(&stubAuthorizer{})
	idempMW := middlewaretest.NewIdempotencyMiddleware()
	ciRouter := restv1.NewClusterInfoRouter(restv1.NewClusterInfoHandler(svc), rbacMW, idempMW)

	mux := http.NewServeMux()
	require.NotPanics(t, func() {
		ciRouter.RegisterRoutes(mux)
	})
	return mux, cs, catalog
}

func doOpsReq(mux http.Handler, method, path, token, idemp string, body any, headers ...[2]string) *httptest.ResponseRecorder {
	var raw []byte
	if body != nil {
		switch v := body.(type) {
		case string:
			raw = []byte(v)
		default:
			raw, _ = json.Marshal(v)
		}
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(raw))
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if idemp != "" {
		req.Header.Set("Idempotency-Key", idemp)
	}
	for _, h := range headers {
		req.Header.Set(h[0], h[1])
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func TestClusterOps_Section3_ClusterLifecycleDiscoveryAndServeMuxCoexistence(t *testing.T) {
	node := ciNode("n1", true)
	node.Status.Addresses = []corev1.NodeAddress{{Type: corev1.NodeInternalIP, Address: "10.0.0.10"}}
	ev := &corev1.Event{
		ObjectMeta: metav1.ObjectMeta{Namespace: "a-ns", Name: "ev1"}, Type: "Warning", Reason: "BackOff",
		Message: "token=secretvalue123 backoff", InvolvedObject: corev1.ObjectReference{Kind: "Pod", Name: "p1"},
	}
	opsMetaDB = nil
	mux, _, catalog := setupOpsMux(t, node, ciNamespace("a-ns", "tenant-a"), ciNamespace("b-ns", "tenant-b"), ev)
	if opsMetaDB == nil {
		t.Skip("skipping cluster metadata persistence test: live postgres not reachable")
	}
	cleanup := func() {
		_, _ = opsMetaDB.Exec("DELETE FROM kubernetes_workload_provisioning.cluster_metadata WHERE cluster_id IN ('default', 'reg-cluster-a')")
		_, _ = opsMetaDB.Exec("DELETE FROM kubernetes_workload_provisioning.cluster_outbox_events WHERE tenant_id = 'tenant-a' AND aggregate_id IN ('default', 'reg-cluster-a')")
	}
	cleanup()
	t.Cleanup(cleanup)

	catalog.clusters["reg-cluster-a"] = ports.RegisteredClusterInfo{
		ClusterID: "reg-cluster-a", ProjectID: "tenant-a", Location: "us-central1", Status: "READY", Version: 1,
	}

	for _, cid := range []string{"default", "local", "reg-cluster-a"} {
		rec := doOpsReq(mux, http.MethodGet, "/api/v1/clusters/"+cid, "writer-a", "", nil)
		require.Equal(t, http.StatusOK, rec.Code, cid)
		require.NotEmpty(t, rec.Header().Get("ETag"))
	}
	require.Equal(t, http.StatusNotFound, doOpsReq(mux, http.MethodGet, "/api/v1/clusters/reg-cluster-a", "writer-b", "", nil).Code)
	require.Equal(t, http.StatusNotFound, doOpsReq(mux, http.MethodGet, "/api/v1/clusters/unknown-id", "admin-a", "", nil).Code)
	require.Equal(t, http.StatusMethodNotAllowed, doOpsReq(mux, http.MethodPut, "/api/v1/clusters/default", "admin-a", "", nil).Code)

	noIfMatch := doOpsReq(mux, http.MethodPatch, "/api/v1/clusters/default", "admin-a", "k-patch-1", map[string]any{"displayName": "Main"})
	require.Equal(t, http.StatusPreconditionRequired, noIfMatch.Code)

	staleIfMatch := doOpsReq(mux, http.MethodPatch, "/api/v1/clusters/default", "admin-a", "k-patch-2", map[string]any{"displayName": "Main"}, [2]string{"If-Match", `"99"`})
	require.Equal(t, http.StatusPreconditionFailed, staleIfMatch.Code)

	okPatch := doOpsReq(mux, http.MethodPatch, "/api/v1/clusters/default", "admin-a", "k-patch-3", map[string]any{"displayName": "Prod Primary", "labels": map[string]string{"env": "prod"}}, [2]string{"If-Match", `"1"`})
	require.Equal(t, http.StatusOK, okPatch.Code, okPatch.Body.String())
	require.Equal(t, `"2"`, okPatch.Header().Get("ETag"))
	require.Contains(t, okPatch.Body.String(), "Prod Primary")
	var updatedEvents int
	require.NoError(t, opsMetaDB.QueryRow("SELECT count(*) FROM kubernetes_workload_provisioning.cluster_outbox_events WHERE tenant_id = 'tenant-a' AND aggregate_id = 'default' AND event_type = $1", contracts.EventTypeClusterUpdated).Scan(&updatedEvents))
	require.Equal(t, 1, updatedEvents)

	require.Equal(t, http.StatusConflict, doOpsReq(mux, http.MethodDelete, "/api/v1/clusters/default", "admin-a", "", nil).Code)
	require.Equal(t, http.StatusOK, doOpsReq(mux, http.MethodDelete, "/api/v1/clusters/reg-cluster-a", "admin-a", "", nil).Code)
	require.Equal(t, http.StatusNotFound, doOpsReq(mux, http.MethodGet, "/api/v1/clusters/reg-cluster-a", "admin-a", "", nil).Code)

	connRec := doOpsReq(mux, http.MethodPost, "/api/v1/clusters/default/connect", "writer-a", "k-conn-1", nil)
	require.Equal(t, http.StatusOK, connRec.Code)
	require.Contains(t, connRec.Body.String(), `"connected":true`)

	require.Equal(t, http.StatusOK, doOpsReq(mux, http.MethodGet, "/api/v1/clusters/default/health", "dev-a", "", nil).Code)
	verRec := doOpsReq(mux, http.MethodGet, "/api/v1/clusters/default/version", "dev-a", "", nil)
	require.Equal(t, http.StatusOK, verRec.Code)
	require.Contains(t, verRec.Body.String(), "v1.31.2-gke.100")

	capRec := doOpsReq(mux, http.MethodGet, "/api/v1/clusters/default/capabilities", "dev-a", "", nil)
	require.Equal(t, http.StatusOK, capRec.Code)
	require.Contains(t, capRec.Body.String(), "apps/v1")

	evRec := doOpsReq(mux, http.MethodGet, "/api/v1/clusters/default/events", "dev-a", "", nil)
	require.Equal(t, http.StatusOK, evRec.Code)
	require.NotContains(t, evRec.Body.String(), "secretvalue123")

	require.Contains(t, doOpsReq(mux, http.MethodGet, "/api/v1/clusters/default/nodes", "dev-a", "", nil).Body.String(), `"nodesReady":1`)
	require.Contains(t, doOpsReq(mux, http.MethodGet, "/api/v1/clusters/default/nodes", "admin-a", "", nil).Body.String(), "n1")
	require.Equal(t, http.StatusOK, doOpsReq(mux, http.MethodGet, "/api/v1/clusters/default/namespaces", "dev-a", "", nil).Code)

	refRec := doOpsReq(mux, http.MethodPost, "/api/v1/clusters/default/refresh", "writer-a", "k-ref-1", nil)
	require.Equal(t, http.StatusOK, refRec.Code)
	require.Contains(t, refRec.Body.String(), `"reachable":true`)
}

func TestClusterOps_Section4_NodeManagementAndDrain(t *testing.T) {
	node := ciNode("worker-1", true)
	node.Status.Capacity = corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("4"), corev1.ResourceMemory: resource.MustParse("8Gi"), corev1.ResourcePods: resource.MustParse("110")}
	node.Status.Allocatable = corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("4"), corev1.ResourceMemory: resource.MustParse("8Gi"), corev1.ResourcePods: resource.MustParse("110")}
	appPod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Namespace: "a-ns", Name: "web-1"},
		Spec:       corev1.PodSpec{NodeName: "worker-1", Containers: []corev1.Container{{Name: "app", Image: "nginx", Resources: corev1.ResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("1"), corev1.ResourceMemory: resource.MustParse("1Gi")}}}}},
		Status:     corev1.PodStatus{Phase: corev1.PodRunning},
	}
	dsPod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Namespace: "kube-system", Name: "ds-1", OwnerReferences: []metav1.OwnerReference{{Kind: "DaemonSet", Name: "fluentbit"}}},
		Spec:       corev1.PodSpec{NodeName: "worker-1", Containers: []corev1.Container{{Name: "agent", Image: "fluent"}}},
		Status:     corev1.PodStatus{Phase: corev1.PodRunning},
	}
	ev := &corev1.Event{ObjectMeta: metav1.ObjectMeta{Namespace: "default", Name: "nev"}, Type: "Normal", Reason: "NodeReady", InvolvedObject: corev1.ObjectReference{Kind: "Node", Name: "worker-1"}}
	mux, _, _ := setupOpsMux(t, node, appPod, dsPod, ev)

	require.Equal(t, http.StatusForbidden, doOpsReq(mux, http.MethodGet, "/api/v1/clusters/default/nodes/worker-1", "dev-a", "", nil).Code)
	require.Equal(t, http.StatusOK, doOpsReq(mux, http.MethodGet, "/api/v1/clusters/default/nodes/worker-1", "admin-a", "", nil).Code)
	require.Contains(t, doOpsReq(mux, http.MethodGet, "/api/v1/clusters/default/nodes/worker-1/pods", "admin-a", "", nil).Body.String(), "web-1")
	metricsRec := doOpsReq(mux, http.MethodGet, "/api/v1/clusters/default/nodes/worker-1/metrics", "admin-a", "", nil)
	require.Equal(t, http.StatusOK, metricsRec.Code)
	require.Contains(t, metricsRec.Body.String(), `"cpuUtilizationPct":25`)
	require.Equal(t, http.StatusOK, doOpsReq(mux, http.MethodGet, "/api/v1/clusters/default/nodes/worker-1/events", "admin-a", "", nil).Code)

	cordonRec := doOpsReq(mux, http.MethodPost, "/api/v1/clusters/default/nodes/worker-1/cordon", "admin-a", "k-cordon-1", nil)
	require.Equal(t, http.StatusOK, cordonRec.Code)
	require.Contains(t, cordonRec.Body.String(), `"schedulable":false`)

	uncordonRec := doOpsReq(mux, http.MethodPost, "/api/v1/clusters/default/nodes/worker-1/uncordon", "admin-a", "k-uncordon-1", nil)
	require.Equal(t, http.StatusOK, uncordonRec.Code)
	require.Contains(t, uncordonRec.Body.String(), `"schedulable":true`)

	drainRec := doOpsReq(mux, http.MethodPost, "/api/v1/clusters/default/nodes/worker-1/drain", "admin-a", "k-drain-1", map[string]any{})
	require.Equal(t, http.StatusOK, drainRec.Code)
	require.Contains(t, drainRec.Body.String(), `"a-ns/web-1"`)
	require.Contains(t, drainRec.Body.String(), `"kube-system/ds-1"`)
}

func TestClusterOps_Section5_NamespaceCRUDAndProtection(t *testing.T) {
	quota := &corev1.ResourceQuota{ObjectMeta: metav1.ObjectMeta{Namespace: "a-ns", Name: "q"}, Status: corev1.ResourceQuotaStatus{Hard: corev1.ResourceList{corev1.ResourcePods: resource.MustParse("10")}}}
	lr := &corev1.LimitRange{ObjectMeta: metav1.ObjectMeta{Namespace: "a-ns", Name: "lr"}, Spec: corev1.LimitRangeSpec{Limits: []corev1.LimitRangeItem{{Type: corev1.LimitTypeContainer}}}}
	mux, cs, _ := setupOpsMux(t, ciNamespace("a-ns", "tenant-a"), ciNamespace("b-ns", "tenant-b"), &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "kube-system"}}, quota, lr)

	createRec := doOpsReq(mux, http.MethodPost, "/api/v1/clusters/default/namespaces", "writer-a", "k-ns-1", map[string]any{"name": "team-new", "quotaPreset": "small"})
	require.Equal(t, http.StatusCreated, createRec.Code)
	require.Equal(t, http.StatusOK, doOpsReq(mux, http.MethodGet, "/api/v1/clusters/default/namespaces/team-new", "dev-a", "", nil).Code)
	require.Equal(t, http.StatusNotFound, doOpsReq(mux, http.MethodGet, "/api/v1/clusters/default/namespaces/b-ns", "dev-a", "", nil).Code)

	patchRec := doOpsReq(mux, http.MethodPatch, "/api/v1/clusters/default/namespaces/team-new", "writer-a", "k-ns-2", map[string]any{
		"labels": map[string]string{"tier": "backend", ciTenantLabel: "spoofed"},
	})
	require.Equal(t, http.StatusOK, patchRec.Code)
	nsObj, _ := cs.CoreV1().Namespaces().Get(context.Background(), "team-new", metav1.GetOptions{})
	require.Equal(t, "tenant-a", nsObj.Labels[ciTenantLabel])
	require.Equal(t, "backend", nsObj.Labels["tier"])

	require.Equal(t, http.StatusOK, doOpsReq(mux, http.MethodGet, "/api/v1/clusters/default/namespaces/a-ns/quotas", "dev-a", "", nil).Code)
	require.Equal(t, http.StatusOK, doOpsReq(mux, http.MethodGet, "/api/v1/clusters/default/namespaces/a-ns/limits", "dev-a", "", nil).Code)
	require.Equal(t, http.StatusOK, doOpsReq(mux, http.MethodGet, "/api/v1/clusters/default/namespaces/a-ns/events", "dev-a", "", nil).Code)

	require.Equal(t, http.StatusUnprocessableEntity, doOpsReq(mux, http.MethodDelete, "/api/v1/clusters/default/namespaces/kube-system", "admin-a", "", nil).Code)
	require.Equal(t, http.StatusOK, doOpsReq(mux, http.MethodDelete, "/api/v1/clusters/default/namespaces/team-new", "writer-a", "", nil).Code)
}

func TestClusterOps_Section6_WorkloadLifecycleScaleRestartRollback(t *testing.T) {
	repOne := int32(1)
	rs1 := &appsv1.ReplicaSet{
		ObjectMeta: metav1.ObjectMeta{Namespace: "a-ns", Name: "api-rs-1", Annotations: map[string]string{"deployment.kubernetes.io/revision": "1"}, OwnerReferences: []metav1.OwnerReference{{Kind: "Deployment", Name: "api"}}},
		Spec:       appsv1.ReplicaSetSpec{Replicas: &repOne, Template: corev1.PodTemplateSpec{Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "api", Image: "repo/api:v1"}}}}},
	}
	rs2 := &appsv1.ReplicaSet{
		ObjectMeta: metav1.ObjectMeta{Namespace: "a-ns", Name: "api-rs-2", Annotations: map[string]string{"deployment.kubernetes.io/revision": "2"}, OwnerReferences: []metav1.OwnerReference{{Kind: "Deployment", Name: "api"}}},
		Spec:       appsv1.ReplicaSetSpec{Replicas: &repOne, Template: corev1.PodTemplateSpec{Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "api", Image: "repo/api:v2"}}}}},
	}
	sts := &appsv1.StatefulSet{ObjectMeta: metav1.ObjectMeta{Namespace: "a-ns", Name: "db"}, Spec: appsv1.StatefulSetSpec{Replicas: &repOne, Template: corev1.PodTemplateSpec{Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "pg", Image: "postgres:16"}}}}}}
	cron := &batchv1.CronJob{ObjectMeta: metav1.ObjectMeta{Namespace: "a-ns", Name: "nightly"}, Spec: batchv1.CronJobSpec{Schedule: "0 2 * * *", JobTemplate: batchv1.JobTemplateSpec{Spec: batchv1.JobSpec{Template: corev1.PodTemplateSpec{Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "job", Image: "busybox"}}}}}}}}
	mux, cs, _ := setupOpsMux(t, ciNamespace("a-ns", "tenant-a"), ciNamespace("b-ns", "tenant-b"), rs1, rs2, sts, cron)

	createRec := doOpsReq(mux, http.MethodPost, "/api/v1/clusters/default/workloads", "writer-a", "k-wl-1", map[string]any{
		"kind": "Deployment", "namespace": "a-ns", "name": "api", "image": "repo/api:v2", "replicas": 2,
	})
	require.Equal(t, http.StatusCreated, createRec.Code)
	d, _ := cs.AppsV1().Deployments("a-ns").Get(context.Background(), "api", metav1.GetOptions{})
	d.Annotations = map[string]string{"deployment.kubernetes.io/revision": "2"}
	_, _ = cs.AppsV1().Deployments("a-ns").Update(context.Background(), d, metav1.UpdateOptions{})

	require.Equal(t, http.StatusOK, doOpsReq(mux, http.MethodGet, "/api/v1/clusters/default/workloads", "dev-a", "", nil).Code)
	require.Equal(t, http.StatusOK, doOpsReq(mux, http.MethodGet, "/api/v1/clusters/default/workloads/Deployment/a-ns/api", "dev-a", "", nil).Code)
	require.Equal(t, http.StatusNotFound, doOpsReq(mux, http.MethodGet, "/api/v1/clusters/default/workloads/Deployment/b-ns/api", "dev-a", "", nil).Code)

	patchRec := doOpsReq(mux, http.MethodPatch, "/api/v1/clusters/default/workloads/Deployment/a-ns/api", "writer-a", "k-wl-2", map[string]any{"replicas": 3})
	require.Equal(t, http.StatusOK, patchRec.Code)
	require.Contains(t, patchRec.Body.String(), `"desired":3`)

	scaleRec := doOpsReq(mux, http.MethodPost, "/api/v1/clusters/default/workloads/Deployment/a-ns/api/scale", "writer-a", "k-wl-3", map[string]any{"replicas": 5})
	require.Equal(t, http.StatusOK, scaleRec.Code)
	require.Contains(t, scaleRec.Body.String(), `"desired":5`)
	require.Equal(t, http.StatusUnprocessableEntity, doOpsReq(mux, http.MethodPost, "/api/v1/clusters/default/workloads/CronJob/a-ns/nightly/scale", "writer-a", "k-wl-3b", map[string]any{"replicas": 2}).Code)

	restartRec := doOpsReq(mux, http.MethodPost, "/api/v1/clusters/default/workloads/Deployment/a-ns/api/restart", "writer-a", "k-wl-4", nil)
	require.Equal(t, http.StatusOK, restartRec.Code)
	require.Equal(t, http.StatusOK, doOpsReq(mux, http.MethodGet, "/api/v1/clusters/default/workloads/Deployment/a-ns/api/history", "dev-a", "", nil).Code)
	require.Equal(t, http.StatusOK, doOpsReq(mux, http.MethodGet, "/api/v1/clusters/default/workloads/Deployment/a-ns/api/status", "dev-a", "", nil).Code)

	rbRec := doOpsReq(mux, http.MethodPost, "/api/v1/clusters/default/workloads/Deployment/a-ns/api/rollback", "writer-a", "k-wl-5", map[string]any{"revision": 1})
	require.Equal(t, http.StatusOK, rbRec.Code)
	dAfter, _ := cs.AppsV1().Deployments("a-ns").Get(context.Background(), "api", metav1.GetOptions{})
	require.Equal(t, "repo/api:v1", dAfter.Spec.Template.Spec.Containers[0].Image)

	require.Equal(t, http.StatusOK, doOpsReq(mux, http.MethodDelete, "/api/v1/clusters/default/workloads/Deployment/a-ns/api", "writer-a", "", nil).Code)
}

func TestClusterOps_Section7_PodOpsLogsAndFailClosedExec(t *testing.T) {
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Namespace: "a-ns", Name: "pod-1"},
		Spec:       corev1.PodSpec{NodeName: "n1", Containers: []corev1.Container{{Name: "main", Image: "app:1", Resources: corev1.ResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("100m")}}}}},
		Status:     corev1.PodStatus{Phase: corev1.PodRunning, ContainerStatuses: []corev1.ContainerStatus{{Name: "main", Ready: true}}},
	}
	mux, _, _ := setupOpsMux(t, ciNamespace("a-ns", "tenant-a"), ciNamespace("b-ns", "tenant-b"), pod)

	require.Equal(t, http.StatusOK, doOpsReq(mux, http.MethodGet, "/api/v1/clusters/default/pods?namespace=a-ns&phase=Running", "dev-a", "", nil).Code)
	require.Equal(t, http.StatusOK, doOpsReq(mux, http.MethodGet, "/api/v1/clusters/default/pods/a-ns/pod-1", "dev-a", "", nil).Code)
	require.Equal(t, http.StatusOK, doOpsReq(mux, http.MethodGet, "/api/v1/clusters/default/pods/a-ns/pod-1/containers", "dev-a", "", nil).Code)
	require.Equal(t, http.StatusOK, doOpsReq(mux, http.MethodGet, "/api/v1/clusters/default/pods/a-ns/pod-1/logs?container=main&tailLines=50&timestamps=true", "dev-a", "", nil).Code)
	require.Equal(t, http.StatusBadRequest, doOpsReq(mux, http.MethodGet, "/api/v1/clusters/default/pods/a-ns/pod-1/logs?tailLines=99999", "dev-a", "", nil).Code)
	require.Equal(t, http.StatusOK, doOpsReq(mux, http.MethodGet, "/api/v1/clusters/default/pods/a-ns/pod-1/events", "dev-a", "", nil).Code)
	require.Equal(t, http.StatusOK, doOpsReq(mux, http.MethodGet, "/api/v1/clusters/default/pods/a-ns/pod-1/metrics", "dev-a", "", nil).Code)

	execRec := doOpsReq(mux, http.MethodPost, "/api/v1/clusters/default/pods/a-ns/pod-1/exec", "admin-a", "k-exec-1", map[string]any{"container": "main", "command": []string{"sh"}})
	require.Equal(t, http.StatusForbidden, execRec.Code)
	require.Contains(t, execRec.Body.String(), constants.ErrCodeForbidden)

	require.Equal(t, http.StatusOK, doOpsReq(mux, http.MethodPost, "/api/v1/clusters/default/pods/a-ns/pod-1/delete", "writer-a", "k-pod-del", nil).Code)
}

func TestClusterOps_Sections8And9And10_NetworkStorageConfigAndSecretMetadataOnly(t *testing.T) {
	sc := &storagev1.StorageClass{ObjectMeta: metav1.ObjectMeta{Name: "standard"}, Provisioner: "internal.csi.io"}
	ing := &networkingv1.Ingress{ObjectMeta: metav1.ObjectMeta{Namespace: "a-ns", Name: "web-ing"}, Spec: networkingv1.IngressSpec{TLS: []networkingv1.IngressTLS{{Hosts: []string{"app.example"}, SecretName: "tls-cert"}}}}
	np := &networkingv1.NetworkPolicy{ObjectMeta: metav1.ObjectMeta{Namespace: "a-ns", Name: "deny-all"}, Spec: networkingv1.NetworkPolicySpec{PolicyTypes: []networkingv1.PolicyType{networkingv1.PolicyTypeIngress}}}
	epPort := int32(80)
	epSlice := &discoveryv1.EndpointSlice{
		ObjectMeta:  metav1.ObjectMeta{Namespace: "a-ns", Name: "svc-1-abc", Labels: map[string]string{contracts.LabelServiceName: "svc-1"}},
		AddressType: discoveryv1.AddressTypeIPv4, Endpoints: []discoveryv1.Endpoint{{Addresses: []string{"10.1.0.2"}}}, Ports: []discoveryv1.EndpointPort{{Port: &epPort}},
	}
	secret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Namespace: "a-ns", Name: "db-creds", CreationTimestamp: metav1.NewTime(time.Now().UTC())},
		Type:       corev1.SecretTypeOpaque, Data: map[string][]byte{"username": []byte("admin"), "password": []byte("TOP_SECRET_VALUE_999")},
	}
	mux, _, _ := setupOpsMux(t, ciNamespace("a-ns", "tenant-a"), sc, ing, np, epSlice, secret)

	svcCreate := doOpsReq(mux, http.MethodPost, "/api/v1/clusters/default/services", "writer-a", "k-svc-1", map[string]any{
		"namespace": "a-ns", "name": "svc-1", "type": "ClusterIP", "ports": []map[string]any{{"name": "http", "port": 80, "targetPort": 8080}},
	})
	require.Equal(t, http.StatusCreated, svcCreate.Code)
	require.Equal(t, http.StatusOK, doOpsReq(mux, http.MethodGet, "/api/v1/clusters/default/services", "dev-a", "", nil).Code)
	require.Equal(t, http.StatusOK, doOpsReq(mux, http.MethodGet, "/api/v1/clusters/default/services/a-ns/svc-1", "dev-a", "", nil).Code)
	require.Equal(t, http.StatusOK, doOpsReq(mux, http.MethodPatch, "/api/v1/clusters/default/services/a-ns/svc-1", "writer-a", "k-svc-2", map[string]any{"labels": map[string]string{"v": "2"}}).Code)
	require.Equal(t, http.StatusOK, doOpsReq(mux, http.MethodGet, "/api/v1/clusters/default/ingresses", "dev-a", "", nil).Code)
	require.Equal(t, http.StatusOK, doOpsReq(mux, http.MethodGet, "/api/v1/clusters/default/ingresses/a-ns/web-ing", "dev-a", "", nil).Code)
	require.Equal(t, http.StatusOK, doOpsReq(mux, http.MethodGet, "/api/v1/clusters/default/network-policies", "dev-a", "", nil).Code)
	require.Contains(t, doOpsReq(mux, http.MethodGet, "/api/v1/clusters/default/endpoints", "dev-a", "", nil).Body.String(), "10.1.0.2")
	require.Equal(t, http.StatusOK, doOpsReq(mux, http.MethodDelete, "/api/v1/clusters/default/services/a-ns/svc-1", "writer-a", "", nil).Code)

	require.NotContains(t, doOpsReq(mux, http.MethodGet, "/api/v1/clusters/default/storage/classes", "dev-a", "", nil).Body.String(), "internal.csi.io")
	require.Equal(t, http.StatusOK, doOpsReq(mux, http.MethodGet, "/api/v1/clusters/default/storage/persistent-volumes", "dev-a", "", nil).Code)
	pvcCreate := doOpsReq(mux, http.MethodPost, "/api/v1/clusters/default/storage/persistent-volume-claims", "writer-a", "k-pvc-1", map[string]any{
		"namespace": "a-ns", "name": "data-pvc", "size": "2Gi", "storageClass": "standard", "accessMode": "ReadWriteOnce",
	})
	require.Equal(t, http.StatusCreated, pvcCreate.Code)
	require.Equal(t, http.StatusOK, doOpsReq(mux, http.MethodGet, "/api/v1/clusters/default/storage/persistent-volume-claims/a-ns/data-pvc", "dev-a", "", nil).Code)
	require.Equal(t, http.StatusOK, doOpsReq(mux, http.MethodDelete, "/api/v1/clusters/default/storage/persistent-volume-claims/a-ns/data-pvc", "writer-a", "", nil).Code)

	cmCreate := doOpsReq(mux, http.MethodPost, "/api/v1/clusters/default/config-maps", "writer-a", "k-cm-1", map[string]any{
		"namespace": "a-ns", "name": "app-cfg", "data": map[string]string{"LOG_LEVEL": "info"},
	})
	require.Equal(t, http.StatusCreated, cmCreate.Code)
	require.Equal(t, http.StatusOK, doOpsReq(mux, http.MethodGet, "/api/v1/clusters/default/config-maps", "dev-a", "", nil).Code)
	require.Contains(t, doOpsReq(mux, http.MethodGet, "/api/v1/clusters/default/config-maps/a-ns/app-cfg", "dev-a", "", nil).Body.String(), "LOG_LEVEL")
	require.Equal(t, http.StatusOK, doOpsReq(mux, http.MethodPatch, "/api/v1/clusters/default/config-maps/a-ns/app-cfg", "writer-a", "k-cm-2", map[string]any{"data": map[string]string{"LOG_LEVEL": "debug"}}).Code)
	require.Equal(t, http.StatusOK, doOpsReq(mux, http.MethodDelete, "/api/v1/clusters/default/config-maps/a-ns/app-cfg", "writer-a", "", nil).Code)

	secList := doOpsReq(mux, http.MethodGet, "/api/v1/clusters/default/secrets", "dev-a", "", nil)
	require.Equal(t, http.StatusOK, secList.Code)
	require.Contains(t, secList.Body.String(), "db-creds")
	require.NotContains(t, secList.Body.String(), "TOP_SECRET_VALUE_999")

	secGet := doOpsReq(mux, http.MethodGet, "/api/v1/clusters/default/secrets/a-ns/db-creds", "dev-a", "", nil)
	require.Equal(t, http.StatusOK, secGet.Code)
	require.Contains(t, secGet.Body.String(), `"password"`)
	require.Contains(t, secGet.Body.String(), `"username"`)
	require.NotContains(t, secGet.Body.String(), "TOP_SECRET_VALUE_999")

	secCreate := doOpsReq(mux, http.MethodPost, "/api/v1/clusters/default/secrets", "writer-a", "k-sec-1", map[string]any{
		"namespace": "a-ns", "name": "api-token", "stringData": map[string]string{"apiKey": "NEVER_ECHO_ME_777"},
	})
	require.Equal(t, http.StatusCreated, secCreate.Code)
	require.Contains(t, secCreate.Body.String(), `"apiKey"`)
	require.NotContains(t, secCreate.Body.String(), "NEVER_ECHO_ME_777")

	secReplay := doOpsReq(mux, http.MethodPost, "/api/v1/clusters/default/secrets", "writer-a", "k-sec-1", map[string]any{
		"namespace": "a-ns", "name": "api-token", "stringData": map[string]string{"apiKey": "NEVER_ECHO_ME_777"},
	})
	require.Equal(t, http.StatusCreated, secReplay.Code)
	require.Equal(t, "true", secReplay.Header().Get(constants.HeaderXIdempotencyReplay))

	secMismatch := doOpsReq(mux, http.MethodPost, "/api/v1/clusters/default/secrets", "writer-a", "k-sec-1", map[string]any{
		"namespace": "a-ns", "name": "other-token", "stringData": map[string]string{"apiKey": "x"},
	})
	require.Equal(t, http.StatusUnprocessableEntity, secMismatch.Code)
	require.Equal(t, http.StatusForbidden, doOpsReq(mux, http.MethodPost, "/api/v1/clusters/default/config-maps", "dev-a", "k-forb", map[string]any{"namespace": "a-ns", "name": "x"}).Code)
	require.Equal(t, http.StatusUnauthorized, doOpsReq(mux, http.MethodGet, "/api/v1/clusters/default/secrets", "", "", nil).Code)
	require.Equal(t, http.StatusBadRequest, doOpsReq(mux, http.MethodPost, "/api/v1/clusters/default/config-maps", "writer-a", "", map[string]any{"namespace": "a-ns", "name": "x"}).Code)
	var secResp struct {
		Data map[string]any `json:"data"`
	}
	require.NoError(t, json.Unmarshal(secGet.Body.Bytes(), &secResp))
	_, hasNestedData := secResp.Data["data"]
	_, hasNestedStringData := secResp.Data["stringData"]
	require.False(t, hasNestedData)
	require.False(t, hasNestedStringData)
}
