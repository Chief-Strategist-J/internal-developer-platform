package kubernetes

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	policyv1 "k8s.io/api/policy/v1"
	k8serrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/util/intstr"
	"k8s.io/client-go/kubernetes/fake"

	"internal-developer-platform/src/infra/clients/resilience"
	apperrors "internal-developer-platform/src/shared/errors"
)

func TestKubernetesClientNamespaceLifecycle(t *testing.T) {
	fakeClientset := fake.NewSimpleClientset()
	cfg := resilience.DefaultResilienceConfig()
	client := NewKubernetesClient(fakeClientset, cfg)

	ctx := context.Background()
	labels := map[string]string{
		"environment": "production",
		"managed-by":  "idp",
	}

	ns, err := client.CreateOrUpdateNamespace(ctx, "tenant-alpha", labels)
	if err != nil {
		t.Fatalf("expected namespace creation to succeed: %v", err)
	}
	if ns.Name != "tenant-alpha" {
		t.Fatalf("expected namespace name 'tenant-alpha', got %s", ns.Name)
	}

	labels["tier"] = "frontend"
	updatedNs, err := client.CreateOrUpdateNamespace(ctx, "tenant-alpha", labels)
	if err != nil {
		t.Fatalf("expected namespace update to succeed: %v", err)
	}
	if updatedNs.Labels["tier"] != "frontend" {
		t.Fatalf("expected label tier=frontend, got %v", updatedNs.Labels)
	}
}

func TestKubernetesClientResourceQuota(t *testing.T) {
	fakeClientset := fake.NewSimpleClientset()
	cfg := resilience.DefaultResilienceConfig()
	client := NewKubernetesClient(fakeClientset, cfg)

	ctx := context.Background()
	quota := &corev1.ResourceQuota{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "compute-quota",
			Namespace: "tenant-alpha",
		},
	}

	created, err := client.CreateOrUpdateResourceQuota(ctx, "tenant-alpha", quota)
	if err != nil {
		t.Fatalf("expected quota create to succeed: %v", err)
	}
	if created.Name != "compute-quota" {
		t.Fatalf("unexpected quota name: %s", created.Name)
	}

	retrieved, err := client.GetResourceQuota(ctx, "tenant-alpha", "compute-quota")
	if err != nil {
		t.Fatalf("expected quota get to succeed: %v", err)
	}
	if retrieved.Name != "compute-quota" {
		t.Fatalf("expected compute-quota, got %s", retrieved.Name)
	}
}

func TestKubernetesClientDeploymentAndPDB(t *testing.T) {
	fakeClientset := fake.NewSimpleClientset()
	cfg := resilience.DefaultResilienceConfig()
	client := NewKubernetesClient(fakeClientset, cfg)

	ctx := context.Background()
	replicas := int32(3)
	deploy := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "web-service",
			Namespace: "tenant-alpha",
		},
		Spec: appsv1.DeploymentSpec{
			Replicas: &replicas,
		},
	}

	created, err := client.CreateOrUpdateDeployment(ctx, "tenant-alpha", deploy)
	if err != nil {
		t.Fatalf("expected deployment creation to succeed: %v", err)
	}
	if *created.Spec.Replicas != 3 {
		t.Fatalf("expected 3 replicas, got %d", *created.Spec.Replicas)
	}

	minAvailable := intstr.FromInt(1)
	pdb := &policyv1.PodDisruptionBudget{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "web-service-pdb",
			Namespace: "tenant-alpha",
		},
		Spec: policyv1.PodDisruptionBudgetSpec{
			MinAvailable: &minAvailable,
		},
	}

	createdPDB, err := client.CreateOrUpdatePDB(ctx, "tenant-alpha", pdb)
	if err != nil {
		t.Fatalf("expected pdb creation to succeed: %v", err)
	}
	if createdPDB.Name != "web-service-pdb" {
		t.Fatalf("expected web-service-pdb, got %s", createdPDB.Name)
	}

	ready, err := client.GetDeploymentReadyReplicas(ctx, "tenant-alpha", "web-service")
	if err != nil {
		t.Fatalf("expected read of ready replicas: %v", err)
	}
	if ready != 0 {
		t.Fatalf("expected 0 ready replicas on newly created deployment, got %d", ready)
	}
}

func TestKubernetesClientResilienceIntegration(t *testing.T) {
	fakeClientset := fake.NewSimpleClientset()
	cfg := resilience.DefaultResilienceConfig()
	cfg.MinDeadlineMargin = 50 * time.Millisecond
	cfg.ConnectTimeout = 100 * time.Millisecond
	client := NewKubernetesClient(fakeClientset, cfg)

	expiredCtx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()

	_, err := client.GetResourceQuota(expiredCtx, "tenant-alpha", "compute-quota")
	if err == nil {
		t.Fatalf("expected error when context deadline budget is insufficient")
	}
}

func TestIsInClusterEndpoint(t *testing.T) {
	cases := []struct {
		url  string
		want bool
	}{
		{"", true},
		{"https://kubernetes.default.svc:443", true},
		{"https://kubernetes.default.svc", true},
		{"https://k8s-api.internal:6443", true},
		{"https://127.0.0.1:6443", false},
	}
	for _, tc := range cases {
		if got := isInClusterEndpoint(tc.url); got != tc.want {
			t.Fatalf("isInClusterEndpoint(%q) = %v, want %v", tc.url, got, tc.want)
		}
	}
}

func TestKubernetesClientTooManyRequestsAndFailClosedConfig(t *testing.T) {
	c := NewKubernetesClient(fake.NewSimpleClientset(), resilience.DefaultResilienceConfig())
	err429 := k8serrors.NewTooManyRequests("throttled", 5)
	mapped := c.mapKubernetesError(err429)
	appErr, ok := apperrors.AsApplicationError(mapped)
	if !ok || appErr.StatusCode != http.StatusTooManyRequests || appErr.CanonicalCode != "RATE_LIMITED" {
		t.Fatalf("expected 429 RATE_LIMITED for IsTooManyRequests, got %+v", mapped)
	}
	if _, err := resolveRestConfig("", ""); err == nil {
		t.Fatal("expected resolveRestConfig(\"\", \"\") to fail closed without ~/.kube/config fallback outside cluster")
	}
	statusErr := k8serrors.NewNotFound(schema.GroupResource{Resource: "pods"}, "p1")
	if mappedNF := c.mapKubernetesError(statusErr); !apperrors.IsNotFoundError(mappedNF) {
		t.Fatalf("expected 404 NotFound, got %v", mappedNF)
	}
	kcPath := filepath.Join(t.TempDir(), "kubeconfig")
	kcYAML := "apiVersion: v1\nkind: Config\nclusters:\n- name: kind\n  cluster:\n    server: https://127.0.0.1:6443\ncontexts:\n- name: kind\n  context:\n    cluster: kind\n    user: kind\ncurrent-context: kind\nusers:\n- name: kind\n  user:\n    token: test-token\n"
	if err := os.WriteFile(kcPath, []byte(kcYAML), 0o600); err != nil {
		t.Fatalf("write kubeconfig: %v", err)
	}
	rc, err := resolveRestConfig(kcPath, "https://k8s-api.internal:6443")
	if err != nil || rc.Host != "https://127.0.0.1:6443" {
		t.Fatalf("expected kubeconfig server preserved when masterURL is in-cluster placeholder, got host=%q err=%v", rc.Host, err)
	}
	rcExplicit, err := resolveRestConfig(kcPath, "https://10.0.0.2:6443")
	if err != nil || rcExplicit.Host != "https://10.0.0.2:6443" {
		t.Fatalf("expected explicit masterURL override preserved, got host=%q err=%v", rcExplicit.Host, err)
	}
}
