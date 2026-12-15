package adapters

import (
	"context"
	"testing"
	"time"

	k8sclient "internal-developer-platform/src/infra/clients/kubernetes"
	"internal-developer-platform/src/infra/clients/resilience"

	appsv1 "k8s.io/api/apps/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

func TestKubernetesInventory_HidesOtherTenantsAndFailsClosed(t *testing.T) {
	deployment := func(name, tenant string) *appsv1.Deployment {
		return &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "dev", Labels: map[string]string{tenantLabel: tenant}}}
	}
	client := k8sclient.NewKubernetesClient(fake.NewClientset(deployment("mine", "tenant-a"), deployment("theirs", "tenant-b"), deployment("platform", "")), resilience.DefaultResilienceConfig())
	got, err := NewKubernetesInventoryAdapter(client, time.Second, 10).ListWorkloads(context.Background(), "tenant-a")
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, w := range got.Workloads {
		names[w.Name] = w.Managed
	}
	if len(names) != 2 || !names["mine"] || names["platform"] {
		t.Fatalf("want own managed plus unmanaged platform workload, got %v", names)
	}
	if _, err := NewKubernetesInventoryAdapter(nil, time.Second, 10).ListWorkloads(context.Background(), "tenant-a"); err == nil {
		t.Fatal("missing client must fail closed")
	}
}
