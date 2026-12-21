// Package tests: cluster information (cluster, network, volumes, workloads, events, footprint, creates).
//
// Rules covered: CI-01 tenant isolation, CI-02 no secret or configmap values, CI-03 capacity math,
// CI-04 default deny, CI-05 footprint resolution, CI-06 create validation and dry run, CI-07 bounds,
// CI-08 kill switch, CI-09 cache TTL, CI-10 no cross-feature imports.
package tests

import (
	"context"
	"encoding/json"
	"fmt"
	"go/parser"
	"go/token"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	storagev1 "k8s.io/api/storage/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"

	restv1 "internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/api/rest/v1"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/domain/rules"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/infrastructure/ports"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/service"
	k8sclient "internal-developer-platform/src/infra/clients/kubernetes"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/middleware"
	sharedErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

const (
	ciTenantLabel = "idp.platform/tenant-id"
	ciLegacyLabel = "app.kubernetes.io/part-of"
	ciAppLabel    = "app.kubernetes.io/name"
	ciRunKey      = "idp.platform/deploy-run-id"
)

type ciAudit struct {
	mu      sync.Mutex
	entries []contracts.ClusterAuditEntry
}

func (a *ciAudit) Record(_ context.Context, e contracts.ClusterAuditEntry) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.entries = append(a.entries, e)
}

func ciParams() contracts.ClusterInfoParams {
	return contracts.ClusterInfoParams{
		Enabled: true, Timeout: 5 * time.Second, MaxItems: 50, CacheTTL: time.Minute, CacheMaxEntries: 32,
		EventMessageMaxLen: 40, LabelValueMaxLen: 20, TenantLabelKey: ciTenantLabel, AppNameLabelKey: ciAppLabel,
		DeployRunAnnotation: ciRunKey, QuotaName: "idp-quota", PVCMaxGi: 10,
		LegacyTenantLabel: ciLegacyLabel, DefaultQuotaPreset: "small", MaxNamespaces: 3, ListConcurrency: 4, EventMaxPages: 2,
		PartialCacheTTL: 2 * time.Second, ProtectedNames: []string{"argocd"},
		AccessModes: []string{"ReadWriteOnce"}, ProtectedPrefixes: []string{"kube-", "idp-"},
		QuotaPresets: map[string]contracts.ClusterQuotaPreset{"small": {
			CPU: "2", Memory: "4Gi", Pods: "20", PersistentVolumeClaim: "5", RequestsStorage: "50Gi", LoadBalancers: "1", EphemeralStorage: "10Gi",
		}},
	}
}

func ciService(params contracts.ClusterInfoParams, objs ...runtime.Object) (*service.ClusterInfoService, *fake.Clientset, *ciAudit) {
	cs := fake.NewSimpleClientset(objs...)
	cs.PrependReactor("create", "*", func(a k8stesting.Action) (bool, runtime.Object, error) {
		if ca, ok := a.(k8stesting.CreateActionImpl); ok && len(ca.CreateOptions.DryRun) > 0 {
			return true, ca.GetObject(), nil
		}
		return false, nil, nil
	})
	adapter := adapters.NewClusterInfoAdapter(k8sclient.NewKubernetesClient(cs, resilience.DefaultResilienceConfig()), params)
	audit := &ciAudit{}
	return service.NewClusterInfoService(adapter, adapter, audit, params).WithClock(time.Now), cs, audit
}

func ciNamespace(name, tenant string) *corev1.Namespace {
	return &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: name, Labels: map[string]string{ciTenantLabel: tenant}}}
}

func ciDeployment(ns, name, run string, labels map[string]string) *appsv1.Deployment {
	one := int32(1)
	return &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: name, Labels: labels, Annotations: map[string]string{ciRunKey: run}},
		Spec: appsv1.DeploymentSpec{Replicas: &one, Template: corev1.PodTemplateSpec{Spec: corev1.PodSpec{
			Containers: []corev1.Container{{Name: "app", Image: "repo/app@sha256:abc"}},
			Volumes: []corev1.Volume{
				{Name: "data", VolumeSource: corev1.VolumeSource{PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: "data-pvc"}}},
				{Name: "creds", VolumeSource: corev1.VolumeSource{Secret: &corev1.SecretVolumeSource{SecretName: "db-creds"}}},
			},
		}}},
		Status: appsv1.DeploymentStatus{ReadyReplicas: 1},
	}
}

func TestClusterInfo_CI01_TenantIsolationTwoTenants(t *testing.T) {
	svc, _, _ := ciService(ciParams(),
		ciNamespace("a-ns", "tenant-a"), ciNamespace("b-ns", "tenant-b"), &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "unlabelled"}},
		&corev1.Service{ObjectMeta: metav1.ObjectMeta{Namespace: "a-ns", Name: "svc-a"}},
		&corev1.Service{ObjectMeta: metav1.ObjectMeta{Namespace: "b-ns", Name: "svc-b"}},
		&corev1.Service{ObjectMeta: metav1.ObjectMeta{Namespace: "unlabelled", Name: "svc-x"}},
	)
	got, err := svc.Services(context.Background(), "tenant-a", "")
	require.NoError(t, err)
	require.Len(t, got.Items, 1)
	require.Equal(t, "svc-a", got.Items[0].Name)
	_, err = svc.Services(context.Background(), "tenant-a", "b-ns")
	var appErr *sharedErrors.ApplicationError
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, 404, appErr.StatusCode)
	_, err = svc.Services(context.Background(), "", "")
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, 401, appErr.StatusCode)
}

func TestClusterInfo_CI02_NoSecretOrConfigMapValuesReturned(t *testing.T) {
	events := &corev1.Event{
		ObjectMeta: metav1.ObjectMeta{Namespace: "a-ns", Name: "ev"}, Type: "Warning", Reason: "Failed",
		Message: "pull failed password=hunter2 for image", InvolvedObject: corev1.ObjectReference{Kind: "Pod", Name: "p"},
	}
	svc, _, _ := ciService(ciParams(), ciNamespace("a-ns", "tenant-a"), ciDeployment("a-ns", "api", "run-1", map[string]string{ciAppLabel: "api"}), events,
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "a-ns", Name: "db-creds"}, Data: map[string][]byte{"k": []byte("supersecretvalue")}},
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: "a-ns", Name: "cfg"}, Data: map[string]string{"k": "configmapvalue"}},
	)
	work, err := svc.Workloads(context.Background(), "tenant-a", contracts.ListQuery{})
	require.NoError(t, err)
	ev, err := svc.Events(context.Background(), "tenant-a", "")
	require.NoError(t, err)
	raw, _ := json.Marshal([]any{work, ev})
	for _, banned := range []string{"supersecretvalue", "configmapvalue", "hunter2"} {
		require.False(t, strings.Contains(string(raw), banned), banned)
	}
	require.Contains(t, string(raw), "db-creds")
}

func TestClusterInfo_CI03_CapacityAndQuotaMath(t *testing.T) {
	node := &corev1.Node{
		ObjectMeta: metav1.ObjectMeta{Name: "n1", Labels: map[string]string{"node-role.kubernetes.io/worker": "", "topology.kubernetes.io/zone": "z1"}},
		Status: corev1.NodeStatus{
			Capacity:    corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("4"), corev1.ResourceMemory: resource.MustParse("8Gi"), corev1.ResourcePods: resource.MustParse("110")},
			Allocatable: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("3500m")},
			Conditions:  []corev1.NodeCondition{{Type: corev1.NodeReady, Status: corev1.ConditionTrue}},
		},
	}
	quota := &corev1.ResourceQuota{
		ObjectMeta: metav1.ObjectMeta{Namespace: "a-ns", Name: "q"},
		Status:     corev1.ResourceQuotaStatus{Hard: corev1.ResourceList{corev1.ResourcePods: resource.MustParse("20")}, Used: corev1.ResourceList{corev1.ResourcePods: resource.MustParse("7")}},
	}
	svc, _, _ := ciService(ciParams(), node, ciNamespace("a-ns", "tenant-a"), quota)
	nodes, err := svc.Nodes(context.Background(), true)
	require.NoError(t, err)
	require.Equal(t, int64(4000), nodes.Items[0].Capacity.CPUMillis)
	require.Equal(t, int64(3500), nodes.Items[0].Allocatable.CPUMillis)
	require.Equal(t, int64(8<<30), nodes.Items[0].Capacity.MemoryBytes)
	require.Equal(t, []string{"worker"}, nodes.Items[0].Roles)
	require.True(t, nodes.Items[0].Ready)
	nss, err := svc.Namespaces(context.Background(), "tenant-a")
	require.NoError(t, err)
	require.Equal(t, contracts.QuotaUsage{Name: "q", Resource: "pods", Hard: "20", Used: "7"}, nss.Items[0].Quotas[0])
}

func TestClusterInfo_CI04_DefaultDenyDetection(t *testing.T) {
	policies := []contracts.NetworkPolicyInfo{
		{Namespace: "a", Name: "deny", SelectsAllPods: true, PolicyTypes: []string{"Ingress", "Egress"}},
		{Namespace: "b", Name: "allow", SelectsAllPods: true, PolicyTypes: []string{"Ingress"}, IngressRules: 1},
		{Namespace: "c", Name: "scoped", SelectsAllPods: false, PolicyTypes: []string{"Ingress"}},
	}
	got := rules.ClusterIsolation([]string{"a", "b", "c", "d"}, policies)
	require.True(t, got[0].DefaultDenyIngress && got[0].DefaultDenyEgress)
	require.False(t, got[1].DefaultDenyIngress)
	require.False(t, got[2].DefaultDenyIngress)
	require.False(t, got[3].DefaultDenyIngress)
}

func TestClusterInfo_CI05_FootprintByRunAndByService(t *testing.T) {
	labels := map[string]string{ciAppLabel: "api"}
	ing := networkingv1.Ingress{ObjectMeta: metav1.ObjectMeta{Namespace: "a-ns", Name: "ing"}, Spec: networkingv1.IngressSpec{Rules: []networkingv1.IngressRule{{Host: "api.example", IngressRuleValue: networkingv1.IngressRuleValue{HTTP: &networkingv1.HTTPIngressRuleValue{Paths: []networkingv1.HTTPIngressPath{{Path: "/", Backend: networkingv1.IngressBackend{Service: &networkingv1.IngressServiceBackend{Name: "api"}}}}}}}}}}
	svc, _, _ := ciService(ciParams(), ciNamespace("a-ns", "tenant-a"), ciNamespace("b-ns", "tenant-b"),
		ciDeployment("a-ns", "api", "run-1", labels), ciDeployment("b-ns", "api", "run-2", labels),
		&corev1.Service{ObjectMeta: metav1.ObjectMeta{Namespace: "a-ns", Name: "api"}, Spec: corev1.ServiceSpec{Selector: labels}},
		&corev1.PersistentVolumeClaim{ObjectMeta: metav1.ObjectMeta{Namespace: "a-ns", Name: "data-pvc"}},
		&ing,
		&corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: "a-ns", Name: "api-abc-1", OwnerReferences: []metav1.OwnerReference{{Kind: "ReplicaSet", Name: "api-abc"}}}},
	)
	byRun, err := svc.Footprint(context.Background(), "tenant-a", contracts.FootprintQuery{RunID: "run-1"})
	require.NoError(t, err)
	require.Equal(t, contracts.ResolveByRunID, byRun.ResolvedBy)
	require.Len(t, byRun.Services, 1)
	require.Len(t, byRun.Claims, 1)
	require.Len(t, byRun.Ingresses, 1)
	require.Len(t, byRun.Pods, 1)
	_, err = svc.Footprint(context.Background(), "tenant-a", contracts.FootprintQuery{RunID: "run-2"})
	var appErr *sharedErrors.ApplicationError
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, 404, appErr.StatusCode)
	byService, err := svc.Footprint(context.Background(), "tenant-a", contracts.FootprintQuery{Service: "api"})
	require.NoError(t, err)
	require.Equal(t, "a-ns", byService.Namespace)
}

func TestClusterInfo_CI06_CreateNamespaceDryRunApplyAndValidation(t *testing.T) {
	svc, cs, audit := ciService(ciParams())
	who := service.CreateActor{TenantID: "tenant-a", ActorID: "u1", DryRun: true}
	res, err := svc.CreateNamespace(context.Background(), who, contracts.CreateNamespaceRequest{Name: "team-a", QuotaPreset: "small"})
	require.NoError(t, err)
	require.False(t, res.Created)
	_, getErr := cs.CoreV1().Namespaces().Get(context.Background(), "team-a", metav1.GetOptions{})
	require.Error(t, getErr)
	who.DryRun = false
	res, err = svc.CreateNamespace(context.Background(), who, contracts.CreateNamespaceRequest{Name: "team-b", QuotaPreset: "small"})
	require.NoError(t, err)
	require.True(t, res.Created)
	ns, _ := cs.CoreV1().Namespaces().Get(context.Background(), "team-b", metav1.GetOptions{})
	require.Equal(t, "tenant-a", ns.Labels[ciTenantLabel])
	_, err = cs.CoreV1().ResourceQuotas("team-b").Get(context.Background(), "idp-quota", metav1.GetOptions{})
	require.NoError(t, err)
	require.NotEmpty(t, audit.entries)
	for _, bad := range []contracts.CreateNamespaceRequest{{Name: "kube-x"}, {Name: "Bad_Name"}, {Name: "ok", QuotaPreset: "huge"}} {
		_, err = svc.CreateNamespace(context.Background(), who, bad)
		var appErr *sharedErrors.ApplicationError
		require.ErrorAs(t, err, &appErr)
		require.Equal(t, 400, appErr.StatusCode)
	}
}

func TestClusterInfo_CI06_CreateNamespaceQuotaFailureRemovesNamespace(t *testing.T) {
	svc, cs, _ := ciService(ciParams())
	cs.PrependReactor("create", "resourcequotas", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, context.DeadlineExceeded
	})
	_, err := svc.CreateNamespace(context.Background(), service.CreateActor{TenantID: "tenant-a"}, contracts.CreateNamespaceRequest{Name: "team-c", QuotaPreset: "small"})
	require.Error(t, err)
	_, getErr := cs.CoreV1().Namespaces().Get(context.Background(), "team-c", metav1.GetOptions{})
	require.Error(t, getErr)
}

func TestClusterInfo_CI06_CreateClaimValidation(t *testing.T) {
	class := &storagev1.StorageClass{ObjectMeta: metav1.ObjectMeta{Name: "standard"}}
	svc, cs, _ := ciService(ciParams(), ciNamespace("a-ns", "tenant-a"), ciNamespace("b-ns", "tenant-b"), class)
	who := service.CreateActor{TenantID: "tenant-a"}
	ok := contracts.CreateClaimRequest{Namespace: "a-ns", Name: "data", Size: "5Gi", StorageClass: "standard", AccessMode: "ReadWriteOnce"}
	res, err := svc.CreateClaim(context.Background(), who, ok)
	require.NoError(t, err)
	require.True(t, res.Created)
	_, err = cs.CoreV1().PersistentVolumeClaims("a-ns").Get(context.Background(), "data", metav1.GetOptions{})
	require.NoError(t, err)
	cases := map[string]contracts.CreateClaimRequest{
		"too big":  {Namespace: "a-ns", Name: "x", Size: "11Gi", StorageClass: "standard", AccessMode: "ReadWriteOnce"},
		"no class": {Namespace: "a-ns", Name: "x", Size: "1Gi", StorageClass: "missing", AccessMode: "ReadWriteOnce"},
		"bad mode": {Namespace: "a-ns", Name: "x", Size: "1Gi", StorageClass: "standard", AccessMode: "ReadWriteMany"},
		"negative": {Namespace: "a-ns", Name: "x", Size: "-1Gi", StorageClass: "standard", AccessMode: "ReadWriteOnce"},
	}
	for name, req := range cases {
		_, err = svc.CreateClaim(context.Background(), who, req)
		var appErr *sharedErrors.ApplicationError
		require.ErrorAs(t, err, &appErr, name)
		require.Equal(t, 400, appErr.StatusCode, name)
	}
	ok.Namespace = "b-ns"
	_, err = svc.CreateClaim(context.Background(), who, ok)
	var appErr *sharedErrors.ApplicationError
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, 404, appErr.StatusCode)
}

func TestClusterInfo_CI07_BoundsTruncate(t *testing.T) {
	params := ciParams()
	params.MaxItems = 2
	objs := []runtime.Object{}
	for _, n := range []string{"n1", "n2", "n3"} {
		objs = append(objs, ciNamespace(n, "tenant-a"), &corev1.Service{ObjectMeta: metav1.ObjectMeta{Namespace: n, Name: "s-" + n}})
	}
	svc, _, _ := ciService(params, objs...)
	page, err := svc.Services(context.Background(), "tenant-a", "")
	require.NoError(t, err)
	require.True(t, page.Truncated)
	require.LessOrEqual(t, len(page.Items), 2)
}

func TestClusterInfo_CI07_AllNamespacesFailing(t *testing.T) {
	params := ciParams()
	svc, cs, _ := ciService(params, ciNamespace("a-ns", "tenant-a"))
	cs.PrependReactor("list", "endpointslices", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, context.DeadlineExceeded
	})
	_, err := svc.Services(context.Background(), "tenant-a", "")
	require.Error(t, err, "every namespace failed, so the read fails closed")
}

func TestClusterInfo_CI08_KillSwitchReturnsDependencyUnavailable(t *testing.T) {
	params := ciParams()
	params.Enabled = false
	svc, _, _ := ciService(params)
	_, err := svc.Nodes(context.Background(), true)
	var appErr *sharedErrors.ApplicationError
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, 503, appErr.StatusCode)
	require.Equal(t, "DEPENDENCY_UNAVAILABLE", appErr.CanonicalCode)
}

func TestClusterInfo_CI08_OverviewFlagsUnreachableCluster(t *testing.T) {
	svc, cs, _ := ciService(ciParams(), ciNamespace("a-ns", "tenant-a"))
	cs.PrependReactor("list", "nodes", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, context.DeadlineExceeded
	})
	out, err := svc.Overview(context.Background(), "tenant-a", false)
	require.NoError(t, err)
	require.True(t, out.Partial)
}

func TestClusterInfo_CI09_CacheServesWithinTTLAndExpires(t *testing.T) {
	now := time.Unix(1000, 0)
	params := ciParams()
	params.LegacyTenantLabel = ""
	svc, cs, _ := ciService(params, ciNamespace("a-ns", "tenant-a"))
	svc.WithClock(func() time.Time { return now })
	calls := 0
	cs.PrependReactor("list", "namespaces", func(k8stesting.Action) (bool, runtime.Object, error) {
		calls++
		return false, nil, nil
	})
	_, _ = svc.Namespaces(context.Background(), "tenant-a")
	_, _ = svc.Namespaces(context.Background(), "tenant-a")
	require.Equal(t, 1, calls)
	now = now.Add(2 * time.Minute)
	_, _ = svc.Namespaces(context.Background(), "tenant-a")
	require.Equal(t, 2, calls)
}

func TestClusterInfo_CI10_NoCrossFeatureImports(t *testing.T) {
	root := filepath.Join("..")
	own := "internal-developer-platform/src/features/kubernetes-workload-provisioning"
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		file, perr := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		require.NoError(t, perr)
		for _, imp := range file.Imports {
			p := strings.Trim(imp.Path.Value, `"`)
			if strings.Contains(p, "/src/features/") {
				require.True(t, strings.HasPrefix(p, own), path+" imports "+p)
			}
		}
		return nil
	})
	require.NoError(t, err)
}

func ciRequest(method, target, tenant string, admin bool) *http.Request {
	r := httptest.NewRequest(method, target, strings.NewReader(`{"name":"team-d"}`))
	r.Header.Set("Content-Type", "application/json")
	perms := []authz.Permission{}
	if admin {
		perms = append(perms, authz.Permission{Resource: authz.ResourceAll, Action: authz.ActionAll})
	}
	sub := &authz.SubjectContext{ID: "u-" + tenant, TenantID: tenant, Permissions: perms}
	return r.WithContext(context.WithValue(r.Context(), middleware.SubjectContextKey, sub))
}

func ciNode(name string, ready bool) *corev1.Node {
	status := corev1.ConditionFalse
	if ready {
		status = corev1.ConditionTrue
	}
	return &corev1.Node{
		ObjectMeta: metav1.ObjectMeta{Name: name},
		Status: corev1.NodeStatus{
			Allocatable: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("2")},
			Conditions:  []corev1.NodeCondition{{Type: corev1.NodeReady, Status: status}},
		},
	}
}

func TestClusterInfo_CI11_NodeDetailIsPlatformOnlyTwoTenants(t *testing.T) {
	svc, _, _ := ciService(ciParams(), ciNode("secret-node-1", true), ciNode("secret-node-2", false), ciNamespace("a-ns", "tenant-a"), ciNamespace("b-ns", "tenant-b"))
	h := restv1.NewClusterInfoHandler(svc)
	for _, tenant := range []string{"tenant-a", "tenant-b"} {
		rec := httptest.NewRecorder()
		h.Nodes(rec, ciRequest(http.MethodGet, "/api/v1/cluster/nodes", tenant, false))
		require.Equal(t, http.StatusOK, rec.Code)
		require.NotContains(t, rec.Body.String(), "secret-node")
		require.Contains(t, rec.Body.String(), `"nodesReady":1`)
		require.Contains(t, rec.Body.String(), `"nodesNotReady":1`)
	}
	rec := httptest.NewRecorder()
	h.Nodes(rec, ciRequest(http.MethodGet, "/api/v1/cluster/nodes", "tenant-a", true))
	require.Equal(t, http.StatusOK, rec.Code)
	require.Contains(t, rec.Body.String(), "secret-node-1")
	_, err := svc.Nodes(context.Background(), false)
	var appErr *sharedErrors.ApplicationError
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, 403, appErr.StatusCode)
}

func TestClusterInfo_CI11_OverviewAndStorageClassesHideInternalsFromTenants(t *testing.T) {
	class := &storagev1.StorageClass{ObjectMeta: metav1.ObjectMeta{Name: "standard"}, Provisioner: "internal.csi.vendor.io"}
	svc, _, _ := ciService(ciParams(), ciNode("n1", true), class, ciNamespace("a-ns", "tenant-a"))
	tenantView, err := svc.Overview(context.Background(), "tenant-a", false)
	require.NoError(t, err)
	require.Empty(t, tenantView.Identity.Name)
	require.Empty(t, tenantView.Identity.ServerVersion)
	require.Empty(t, tenantView.Identity.Provider)
	require.Equal(t, 1, tenantView.Health.NodesReady)
	scs, err := svc.StorageClasses(context.Background(), false)
	require.NoError(t, err)
	require.Equal(t, "standard", scs.Items[0].Name)
	require.Empty(t, scs.Items[0].Provisioner)
	admin, err := svc.StorageClasses(context.Background(), true)
	require.NoError(t, err)
	require.Equal(t, "internal.csi.vendor.io", admin.Items[0].Provisioner)
}

type identityOverrideReader struct {
	ports.ClusterReadPort
	identity contracts.ClusterIdentity
}

func (r identityOverrideReader) Identity(context.Context) (contracts.ClusterIdentity, error) {
	return r.identity, nil
}

func decodeOverview(t *testing.T, h *restv1.ClusterInfoHandler, req *http.Request) contracts.ClusterOverview {
	t.Helper()
	rec := httptest.NewRecorder()
	h.Overview(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	var resp struct {
		Data contracts.ClusterOverview `json:"data"`
	}
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&resp))
	return resp.Data
}

func TestClusterInfo_CI11_OverviewPreservesIdentityForPlatformAdminRole(t *testing.T) {
	params := ciParams()
	cs := fake.NewSimpleClientset(ciNode("n1", true), ciNamespace("a-ns", "tenant-a"))
	base := adapters.NewClusterInfoAdapter(k8sclient.NewKubernetesClient(cs, resilience.DefaultResilienceConfig()), params)
	want := contracts.ClusterIdentity{
		Name: "gke-prod-us", ServerVersion: "v1.30.2-gke.1", Platform: "linux/amd64", Provider: "GKE", Reachable: true,
	}
	reader := identityOverrideReader{ClusterReadPort: base, identity: want}
	h := restv1.NewClusterInfoHandler(service.NewClusterInfoService(reader, base, &ciAudit{}, params).WithClock(time.Now))

	adminReq := httptest.NewRequest(http.MethodGet, "/api/v1/cluster/overview", nil)
	adminSub := &authz.SubjectContext{ID: "u-admin", TenantID: "tenant-a", Roles: []string{authz.RolePlatformAdmin}}
	adminReq = adminReq.WithContext(context.WithValue(adminReq.Context(), middleware.SubjectContextKey, adminSub))
	require.Equal(t, want, decodeOverview(t, h, adminReq).Identity)

	tenant := decodeOverview(t, h, ciRequest(http.MethodGet, "/api/v1/cluster/overview", "tenant-a", false))
	require.Empty(t, tenant.Identity.Name)
	require.Empty(t, tenant.Identity.ServerVersion)
	require.Empty(t, tenant.Identity.Platform)
	require.Empty(t, tenant.Identity.Provider)
	require.True(t, tenant.Identity.Reachable)
}

func TestClusterInfo_CI12_DryRunParsingTable(t *testing.T) {
	cases := map[string]struct {
		dry     bool
		invalid bool
	}{"True": {dry: true}, "1": {dry: true}, "yes": {invalid: true}, "true": {dry: true}, "false": {}, "": {}, "junk": {invalid: true}}
	for raw, want := range cases {
		dry, err := rules.ClusterParseDryRun(raw)
		if want.invalid {
			var appErr *sharedErrors.ApplicationError
			require.ErrorAs(t, err, &appErr, raw)
			require.Equal(t, 400, appErr.StatusCode, raw)
			continue
		}
		require.NoError(t, err, raw)
		require.Equal(t, want.dry, dry, raw)
	}
}

func TestClusterInfo_CI12_HandlerRejectsJunkDryRunWithoutCreating(t *testing.T) {
	svc, cs, _ := ciService(ciParams())
	h := restv1.NewClusterInfoHandler(svc)
	for raw, status := range map[string]int{"junk": 400, "yes": 400, "true": 200, "1": 200, "": 201} {
		rec := httptest.NewRecorder()
		h.CreateNamespace(rec, ciRequest(http.MethodPost, "/api/v1/cluster/namespaces?dryRun="+raw, "tenant-a", false))
		require.Equal(t, status, rec.Code, raw)
	}
	list, err := cs.CoreV1().Namespaces().List(context.Background(), metav1.ListOptions{})
	require.NoError(t, err)
	require.Len(t, list.Items, 1, "only the empty dryRun value applied a real create")
}

func TestClusterInfo_CI13_QuotaCarriesStorageAndLoadBalancerKeysAndDefaultsPreset(t *testing.T) {
	svc, cs, _ := ciService(ciParams())
	_, err := svc.CreateNamespace(context.Background(), service.CreateActor{TenantID: "tenant-a"}, contracts.CreateNamespaceRequest{Name: "team-q"})
	require.NoError(t, err)
	quota, err := cs.CoreV1().ResourceQuotas("team-q").Get(context.Background(), "idp-quota", metav1.GetOptions{})
	require.NoError(t, err)
	want := map[corev1.ResourceName]string{
		corev1.ResourceLimitsCPU: "2", corev1.ResourceLimitsMemory: "4Gi", corev1.ResourcePods: "20",
		corev1.ResourcePersistentVolumeClaims: "5", corev1.ResourceRequestsStorage: "50Gi",
		corev1.ResourceServicesLoadBalancers: "1", corev1.ResourceRequestsEphemeralStorage: "10Gi",
	}
	require.Len(t, quota.Spec.Hard, len(want))
	for name, value := range want {
		got := quota.Spec.Hard[name]
		require.Equal(t, value, got.String(), string(name))
	}
	ns, err := cs.CoreV1().Namespaces().Get(context.Background(), "team-q", metav1.GetOptions{})
	require.NoError(t, err)
	require.Equal(t, "tenant-a", ns.Labels[ciTenantLabel])
	require.NotContains(t, ns.Labels, ciLegacyLabel)
}

func TestClusterInfo_CI13_NoDeclaredDefaultPresetRejectsCreate(t *testing.T) {
	params := ciParams()
	params.DefaultQuotaPreset = ""
	svc, _, _ := ciService(params)
	_, err := svc.CreateNamespace(context.Background(), service.CreateActor{TenantID: "tenant-a"}, contracts.CreateNamespaceRequest{Name: "team-q"})
	var appErr *sharedErrors.ApplicationError
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, 400, appErr.StatusCode)
}

func TestClusterInfo_CI14_PerTenantNamespaceCapTwoTenants(t *testing.T) {
	svc, _, _ := ciService(ciParams(), ciNamespace("a1", "tenant-a"), ciNamespace("a2", "tenant-a"), ciNamespace("a3", "tenant-a"), ciNamespace("b1", "tenant-b"))
	_, err := svc.CreateNamespace(context.Background(), service.CreateActor{TenantID: "tenant-a"}, contracts.CreateNamespaceRequest{Name: "a4"})
	var appErr *sharedErrors.ApplicationError
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, 422, appErr.StatusCode)
	res, err := svc.CreateNamespace(context.Background(), service.CreateActor{TenantID: "tenant-b"}, contracts.CreateNamespaceRequest{Name: "b2"})
	require.NoError(t, err)
	require.True(t, res.Created)
}

func TestClusterInfo_CI15_ProtectedPrefixesAndNamesTable(t *testing.T) {
	svc, _, _ := ciService(ciParams())
	for _, name := range []string{"kube-system", "idp-system", "idp-anything", "argocd"} {
		_, err := svc.CreateNamespace(context.Background(), service.CreateActor{TenantID: "tenant-a"}, contracts.CreateNamespaceRequest{Name: name})
		var appErr *sharedErrors.ApplicationError
		require.ErrorAs(t, err, &appErr, name)
		require.Equal(t, 400, appErr.StatusCode, name)
		require.Equal(t, contracts.MsgNamespaceReserved, appErr.Message, name)
	}
	_, err := svc.CreateNamespace(context.Background(), service.CreateActor{TenantID: "tenant-a"}, contracts.CreateNamespaceRequest{Name: "argocd-team"})
	require.NoError(t, err, "protected names are exact matches, only prefixes are prefix matches")
}

func TestClusterInfo_CI16_ExistingForeignOrUnlabelledNamespaceGivesGenericError(t *testing.T) {
	svc, _, _ := ciService(ciParams(), ciNamespace("b-ns", "tenant-b"), &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "legacy-ns"}})
	for _, name := range []string{"b-ns", "legacy-ns"} {
		_, err := svc.CreateNamespace(context.Background(), service.CreateActor{TenantID: "tenant-a"}, contracts.CreateNamespaceRequest{Name: name})
		var appErr *sharedErrors.ApplicationError
		require.ErrorAs(t, err, &appErr, name)
		require.Equal(t, 400, appErr.StatusCode, name)
		require.Equal(t, contracts.MsgNamespaceReserved, appErr.Message, name)
	}
}

func TestClusterInfo_CI17_LegacyLabelNamespacesStayVisibleToTheirTenantOnly(t *testing.T) {
	legacy := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "old-a", Labels: map[string]string{ciLegacyLabel: "tenant-a"}}}
	svc, _, _ := ciService(ciParams(), legacy, ciNamespace("new-a", "tenant-a"), ciNamespace("new-b", "tenant-b"))
	got, err := svc.Namespaces(context.Background(), "tenant-a")
	require.NoError(t, err)
	require.Len(t, got.Items, 2)
	require.Equal(t, "new-a", got.Items[0].Name)
	require.Equal(t, "old-a", got.Items[1].Name)
	other, err := svc.Namespaces(context.Background(), "tenant-b")
	require.NoError(t, err)
	require.Len(t, other.Items, 1)
}

func TestClusterInfo_CI18_VolumesResolveFromClaimsBeyondTheListBound(t *testing.T) {
	params := ciParams()
	params.MaxItems = 5
	objs := []runtime.Object{ciNamespace("a-ns", "tenant-a"), ciNamespace("b-ns", "tenant-b")}
	for i := 0; i < 60; i++ {
		objs = append(objs, &corev1.PersistentVolume{
			ObjectMeta: metav1.ObjectMeta{Name: fmt.Sprintf("pv-%02d", i)},
			Spec:       corev1.PersistentVolumeSpec{ClaimRef: &corev1.ObjectReference{Namespace: "other", Name: "c"}},
		})
	}
	objs = append(objs,
		&corev1.PersistentVolume{ObjectMeta: metav1.ObjectMeta{Name: "zz-mine"}, Spec: corev1.PersistentVolumeSpec{ClaimRef: &corev1.ObjectReference{Namespace: "a-ns", Name: "data"}}},
		&corev1.PersistentVolume{ObjectMeta: metav1.ObjectMeta{Name: "zz-theirs"}, Spec: corev1.PersistentVolumeSpec{ClaimRef: &corev1.ObjectReference{Namespace: "b-ns", Name: "data"}}},
		&corev1.PersistentVolumeClaim{ObjectMeta: metav1.ObjectMeta{Namespace: "a-ns", Name: "data"}, Spec: corev1.PersistentVolumeClaimSpec{VolumeName: "zz-mine"}},
		&corev1.PersistentVolumeClaim{ObjectMeta: metav1.ObjectMeta{Namespace: "a-ns", Name: "stolen"}, Spec: corev1.PersistentVolumeClaimSpec{VolumeName: "zz-theirs"}},
		&corev1.PersistentVolumeClaim{ObjectMeta: metav1.ObjectMeta{Namespace: "b-ns", Name: "data"}, Spec: corev1.PersistentVolumeClaimSpec{VolumeName: "zz-theirs"}},
	)
	svc, _, _ := ciService(params, objs...)
	got, err := svc.PersistentVolumes(context.Background(), "tenant-a", "")
	require.NoError(t, err)
	require.False(t, got.Partial)
	require.Len(t, got.Items, 1)
	require.Equal(t, "zz-mine", got.Items[0].Name)
	theirs, err := svc.PersistentVolumes(context.Background(), "tenant-b", "")
	require.NoError(t, err)
	require.Len(t, theirs.Items, 1)
	require.Equal(t, "zz-theirs", theirs.Items[0].Name)
}

func TestClusterInfo_CI19_EventsKeepNewestWarningsWithinTheBound(t *testing.T) {
	params := ciParams()
	params.MaxItems = 2
	base := time.Unix(10_000, 0)
	event := func(name, kind string, age time.Duration) *corev1.Event {
		return &corev1.Event{
			ObjectMeta: metav1.ObjectMeta{Namespace: "a-ns", Name: name}, Type: kind, Reason: name,
			InvolvedObject: corev1.ObjectReference{Kind: "Pod", Name: "p"}, LastTimestamp: metav1.NewTime(base.Add(-age)),
		}
	}
	svc, _, _ := ciService(params, ciNamespace("a-ns", "tenant-a"),
		event("warn-old", "Warning", 3*time.Hour), event("warn-new", "Warning", time.Minute), event("warn-mid", "Warning", time.Hour), event("normal-newest", "Normal", time.Second))
	got, err := svc.Events(context.Background(), "tenant-a", "")
	require.NoError(t, err)
	require.True(t, got.Truncated)
	require.Len(t, got.Items, 2)
	require.Equal(t, "warn-new", got.Items[0].Reason)
	require.Equal(t, "warn-mid", got.Items[1].Reason)
}

func TestClusterInfo_CI20_PartialResultsAreNotCachedForTheFullTTL(t *testing.T) {
	now := time.Unix(1000, 0)
	svc, cs, _ := ciService(ciParams(), ciNamespace("a-ns", "tenant-a"), ciNamespace("b-ns", "tenant-a"))
	svc.WithClock(func() time.Time { return now })
	var failing atomic.Bool
	failing.Store(true)
	var calls atomic.Int32
	cs.PrependReactor("list", "endpointslices", func(a k8stesting.Action) (bool, runtime.Object, error) {
		calls.Add(1)
		if failing.Load() && a.GetNamespace() == "b-ns" {
			return true, nil, context.DeadlineExceeded
		}
		return false, nil, nil
	})
	first, err := svc.Services(context.Background(), "tenant-a", "")
	require.NoError(t, err)
	require.True(t, first.Partial)
	afterFirst := calls.Load()
	_, err = svc.Services(context.Background(), "tenant-a", "")
	require.NoError(t, err)
	require.Equal(t, afterFirst, calls.Load(), "within the short partial TTL the answer is served from cache")
	failing.Store(false)
	now = now.Add(3 * time.Second)
	healed, err := svc.Services(context.Background(), "tenant-a", "")
	require.NoError(t, err)
	require.False(t, healed.Partial)
	require.Greater(t, calls.Load(), afterFirst, "after the partial TTL the cluster is read again, not after the full TTL")
}

func TestClusterInfo_CI21_ConcurrentMissesMakeOneClusterCall(t *testing.T) {
	svc, cs, _ := ciService(ciParams(), ciNode("n1", true))
	var calls atomic.Int32
	cs.PrependReactor("list", "nodes", func(k8stesting.Action) (bool, runtime.Object, error) {
		calls.Add(1)
		time.Sleep(100 * time.Millisecond)
		return false, nil, nil
	})
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := svc.NodeAggregate(context.Background())
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		require.NoError(t, err)
	}
	require.Equal(t, int32(1), calls.Load())
}

func TestClusterInfo_CI22_EvictionKeepsRecentlyUsedEntriesOfOtherTenants(t *testing.T) {
	params := ciParams()
	params.CacheMaxEntries = 3
	svc, cs, _ := ciService(params, ciNode("n1", true), ciNamespace("a-ns", "tenant-a"), ciNamespace("b-ns", "tenant-b"), ciNamespace("c-ns", "tenant-c"))
	var lists atomic.Int32
	cs.PrependReactor("list", "namespaces", func(k8stesting.Action) (bool, runtime.Object, error) {
		lists.Add(1)
		return false, nil, nil
	})
	ctx := context.Background()
	for _, tenant := range []string{"tenant-b", "tenant-a"} {
		_, err := svc.Namespaces(ctx, tenant)
		require.NoError(t, err)
	}
	_, err := svc.NodeAggregate(ctx)
	require.NoError(t, err)
	_, err = svc.Namespaces(ctx, "tenant-b")
	require.NoError(t, err)
	_, err = svc.Namespaces(ctx, "tenant-c")
	require.NoError(t, err)
	before := lists.Load()
	_, err = svc.Namespaces(ctx, "tenant-b")
	require.NoError(t, err)
	require.Equal(t, before, lists.Load(), "the entry used most recently survived the eviction")
	_, err = svc.Namespaces(ctx, "tenant-a")
	require.NoError(t, err)
	require.Greater(t, lists.Load(), before, "only the least recently used entry was evicted")
}

func TestClusterInfo_CI23_EventRedactionTable(t *testing.T) {
	cases := map[string]string{
		"dial postgres://user:pw0rd1@db.internal:5432/app failed": "pw0rd1",
		"mysql://root:Passw0rd@db:3306 refused":                   "Passw0rd",
		"password=hunter2 rejected":                               "hunter2",
		"passwd: hunter2":                                         "hunter2",
		"token=abc123 expired":                                    "abc123",
		"SECRET: s3cr3t":                                          "s3cr3t",
		`{"password":"hunter2"}`:                                  "hunter2",
		"Authorization: Bearer abc.def.ghi":                       "abc.def.ghi",
		"retry with Bearer abc.def.ghi":                           "abc.def.ghi",
		"client_secret=xyz789":                                    "xyz789",
		"api_key=K123456":                                         "K123456",
		"x-api-key: K123456":                                      "K123456",
		`password="two words"`:                                    "words",
	}
	for message, secret := range cases {
		out := contracts.EventRedactionPattern.ReplaceAllString(message, contracts.RedactedPlaceholder)
		require.NotContains(t, out, secret, message)
	}
	plain := "pull failed for image repo/app"
	require.Equal(t, plain, contracts.EventRedactionPattern.ReplaceAllString(plain, contracts.RedactedPlaceholder))
}

func TestClusterInfo_CI24_LimitAndCursorPageThroughTenantNamespaces(t *testing.T) {
	svc, _, _ := ciService(ciParams(), ciNamespace("a1", "tenant-a"), ciNamespace("a2", "tenant-a"), ciNamespace("a3", "tenant-a"), ciNamespace("b1", "tenant-b"))
	h := restv1.NewClusterInfoHandler(svc)
	rec := httptest.NewRecorder()
	h.ListNamespaces(rec, ciRequest(http.MethodGet, "/api/v1/cluster/namespaces?limit=2", "tenant-a", false))
	require.Equal(t, http.StatusOK, rec.Code)
	require.Contains(t, rec.Body.String(), `"hasMore":true`)
	require.NotContains(t, rec.Body.String(), `"name":"b1"`)
	match := regexp.MustCompile(`"nextCursor":"([^"]+)"`).FindStringSubmatch(rec.Body.String())
	require.Len(t, match, 2)
	next := httptest.NewRecorder()
	h.ListNamespaces(next, ciRequest(http.MethodGet, "/api/v1/cluster/namespaces?limit=2&cursor="+url.QueryEscape(match[1]), "tenant-a", false))
	require.Equal(t, http.StatusOK, next.Code)
	require.Contains(t, next.Body.String(), "a3")
	require.NotContains(t, next.Body.String(), `"nextCursor"`)
	over := httptest.NewRecorder()
	h.ListNamespaces(over, ciRequest(http.MethodGet, "/api/v1/cluster/namespaces?limit=100000", "tenant-a", false))
	require.Equal(t, http.StatusBadRequest, over.Code)
}

func FuzzClusterEventRedaction(f *testing.F) {
	f.Add("password=hunter2 failed")
	f.Add("Authorization: Bearer abc.def.ghi")
	f.Add("dial postgres://user:s3cr3tpw@db.internal:5432/app failed")
	f.Add(`{"token":"tok-123"} rejected`)
	f.Add("client_secret=abcDEF123 token: xyz")
	f.Fuzz(func(t *testing.T, msg string) {
		out := contracts.EventRedactionPattern.ReplaceAllString(msg+" password=hunter2", contracts.RedactedPlaceholder)
		require.NotContains(t, out, "hunter2")
	})
}
