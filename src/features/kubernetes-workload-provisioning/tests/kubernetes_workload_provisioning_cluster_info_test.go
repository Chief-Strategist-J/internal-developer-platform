// Package tests: cluster information (cluster, network, volumes, workloads, events, footprint, creates).
//
// Rules covered: CI-01 tenant isolation, CI-02 no secret or configmap values, CI-03 capacity math,
// CI-04 default deny, CI-05 footprint resolution, CI-06 create validation and dry run, CI-07 bounds,
// CI-08 kill switch, CI-09 cache TTL, CI-10 no cross-feature imports.
package tests

import (
	"context"
	"encoding/json"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"sync"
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

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/domain/rules"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/service"
	k8sclient "internal-developer-platform/src/infra/clients/kubernetes"
	"internal-developer-platform/src/infra/clients/resilience"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

const (
	ciTenantLabel = "app.kubernetes.io/part-of"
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
		AccessModes: []string{"ReadWriteOnce"}, ProtectedPrefixes: []string{"kube-"},
		QuotaPresets: map[string]contracts.ClusterQuotaPreset{"small": {CPU: "2", Memory: "4Gi", Pods: "20"}},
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
	return service.NewClusterInfoService(adapter, adapter, audit, params), cs, audit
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
	nodes, err := svc.Nodes(context.Background(), "tenant-a")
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
	_, err := svc.Nodes(context.Background(), "tenant-a")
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
	out, err := svc.Overview(context.Background(), "tenant-a")
	require.NoError(t, err)
	require.True(t, out.Partial)
}

func TestClusterInfo_CI09_CacheServesWithinTTLAndExpires(t *testing.T) {
	now := time.Unix(1000, 0)
	svc, cs, _ := ciService(ciParams(), ciNamespace("a-ns", "tenant-a"))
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

func FuzzClusterEventRedaction(f *testing.F) {
	f.Add("password=hunter2 failed")
	f.Add("Authorization: Bearer abc.def.ghi")
	f.Fuzz(func(t *testing.T, msg string) {
		out := contracts.EventRedactionPattern.ReplaceAllString(msg, contracts.RedactedPlaceholder)
		if strings.Contains(strings.ToLower(msg), "password=hunter2") {
			require.NotContains(t, out, "hunter2")
		}
	})
}
