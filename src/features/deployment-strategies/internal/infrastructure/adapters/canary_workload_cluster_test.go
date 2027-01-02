/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CANARY WORKLOAD CLUSTER TEST (V.3 role 20)

 1. Role:
    - Proves canary creation, mesh split, sidecar health and promotion on a real Istio cluster.
 2. Invariants:
    - Needs KUBECONFIG and CANARY_TEST_IMAGE (a long-running image the cluster already holds);
    the test owns one unique namespace and deletes it; zero inline comments below this header.
*/
package adapters

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"

	"internal-developer-platform/src/features/deployment-strategies/internal/contracts"
	"internal-developer-platform/src/features/deployment-strategies/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/shared/kernel"
)

func TestCluster_CanaryObjectsSplitAndPromotion(t *testing.T) {
	kubeconfig, image := os.Getenv("KUBECONFIG"), os.Getenv("CANARY_TEST_IMAGE")
	if kubeconfig == "" || image == "" {
		t.Skip("KUBECONFIG or CANARY_TEST_IMAGE not set")
	}
	cfg, err := clientcmd.BuildConfigFromFlags("", kubeconfig)
	require.NoError(t, err)
	kube, dyn := kubernetes.NewForConfigOrDie(cfg), dynamic.NewForConfigOrDie(cfg)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	target := ports.RolloutTarget{TenantID: "tenant-a", Namespace: "do-it-" + uuid.NewString()[:8], WorkloadID: "orders"}
	_, err = kube.CoreV1().Namespaces().Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{
		Name: target.Namespace, Labels: map[string]string{kernel.WorkloadTenantLabelKey: target.TenantID},
	}}, metav1.CreateOptions{})
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, kube.CoreV1().Namespaces().Delete(context.Background(), target.Namespace, metav1.DeleteOptions{}))
	})
	selector := map[string]string{appNameLabel: target.WorkloadID}
	replicas := int32(1)
	_, err = kube.AppsV1().Deployments(target.Namespace).Create(ctx, &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{Name: target.WorkloadID, Labels: map[string]string{kernel.WorkloadTenantLabelKey: target.TenantID}},
		Spec: appsv1.DeploymentSpec{Replicas: &replicas, Selector: &metav1.LabelSelector{MatchLabels: selector}, Template: corev1.PodTemplateSpec{
			ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{appNameLabel: target.WorkloadID}},
			Spec:       corev1.PodSpec{Containers: []corev1.Container{{Name: target.WorkloadID, Image: image, ImagePullPolicy: corev1.PullIfNotPresent}}},
		}},
	}, metav1.CreateOptions{})
	require.NoError(t, err)

	canary := NewCanaryWorkloadAdapter(kube, dyn)
	mesh, err := NewMeshTrafficAdapter(dyn, target.Namespace, resilience.DefaultResilienceConfig())
	require.NoError(t, err)
	mesh.SetGuard(contracts.MeshGuard{TenantLabelKey: kernel.WorkloadTenantLabelKey})
	require.NoError(t, canary.EnsureCanary(ctx, target, image, 1, ""))
	require.NoError(t, mesh.SetDestinationWeights(ctx, target, []contracts.WeightedDestination{{Subset: contracts.SubsetStable, Weight: 100}, {Subset: contracts.SubsetCanary}}))
	require.NoError(t, mesh.SetTrafficWeight(ctx, target.Namespace, target.WorkloadID, 10))
	weight, err := mesh.GetTrafficWeight(ctx, target.Namespace, target.WorkloadID)
	require.NoError(t, err)
	require.Equal(t, 10, weight)
	health, err := canary.GetCanaryHealth(ctx, target.Namespace, target.WorkloadID)
	require.NoError(t, err)
	require.Equal(t, contracts.PodHealthReport{ReplicasDesired: 1, ReplicasReady: 1, SidecarInjected: true, SidecarHealthy: true}, health)
	require.NoError(t, canary.PromoteStableRevision(ctx, target.Namespace, target.WorkloadID, image))
	require.NoError(t, canary.ScaleCanaryReplicas(ctx, target.Namespace, target.WorkloadID, 0))
	rule, err := dyn.Resource(destinationRuleGVR).Namespace(target.Namespace).Get(ctx, target.WorkloadID, metav1.GetOptions{})
	require.NoError(t, err)
	require.Equal(t, meshFieldManager, rule.GetLabels()[managedByLabel])
}
