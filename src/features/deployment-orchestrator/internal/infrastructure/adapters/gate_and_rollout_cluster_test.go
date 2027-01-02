/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ROLLOUT ADAPTER CLUSTER TESTS (V.3 role 20)

 1. Role:
    - Proves compensation, lookup, Service ownership and namespace label rules on a real Kubernetes cluster.
 2. Invariants:
    - Needs KUBECONFIG; each test owns one unique namespace and deletes it; zero inline comments below this header.
*/
package adapters

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	k8serrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	k8sclient "internal-developer-platform/src/infra/clients/kubernetes"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/shared/kernel"
)

type clusterEnv struct {
	rollout *LiveKubernetesRolloutAdapter
	cs      kubernetes.Interface
	ns      string
}

func newClusterEnv(t *testing.T) clusterEnv {
	t.Helper()
	kubeconfig := os.Getenv("KUBECONFIG")
	if kubeconfig == "" {
		t.Skip("KUBECONFIG not set")
	}
	client, err := k8sclient.NewKubernetesClientFromConfig(kubeconfig, "", resilience.DefaultResilienceConfig())
	require.NoError(t, err)
	env := clusterEnv{rollout: NewLiveKubernetesRolloutAdapter(client), cs: client.Clientset(), ns: "do-it-" + uuid.NewString()[:8]}
	t.Cleanup(func() {
		err := env.cs.CoreV1().Namespaces().Delete(context.Background(), env.ns, metav1.DeleteOptions{})
		if err != nil && !k8serrors.IsNotFound(err) {
			t.Errorf("delete namespace %s: %v", env.ns, err)
		}
	})
	return env
}

func (e clusterEnv) request(runID string) contracts.DeployRequest {
	return contracts.DeployRequest{
		TenantID: "tenant-a", ServiceName: "orders", Namespace: e.ns, Environment: "dev", RunID: runID,
		ImageRepository: "registry.invalid/orders", ImageDigest: "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", Port: 8080,
	}
}

func (e clusterEnv) deploy(t *testing.T, runID string) {
	t.Helper()
	_, err := e.rollout.ProvisionAndDeploy(context.Background(), e.request(runID))
	require.NoError(t, err)
}

func (e clusterEnv) objectErrors() (error, error) {
	_, depErr := e.cs.AppsV1().Deployments(e.ns).Get(context.Background(), "orders", metav1.GetOptions{})
	_, svcErr := e.cs.CoreV1().Services(e.ns).Get(context.Background(), "orders", metav1.GetOptions{})
	return depErr, svcErr
}

func TestCluster_CompensatingFailedUpdateKeepsWorkload(t *testing.T) {
	env := newClusterEnv(t)
	env.deploy(t, "run-1")
	env.deploy(t, "run-2")
	require.ErrorContains(t, env.rollout.CompensateWorkload(context.Background(), env.request("run-2")), "still applied")
	require.NoError(t, env.rollout.CompensateWorkload(context.Background(), env.request("")))
	depErr, svcErr := env.objectErrors()
	require.NoError(t, depErr)
	require.NoError(t, svcErr)
}

func TestCluster_CompensatingFailedFirstDeployRemovesWorkload(t *testing.T) {
	env := newClusterEnv(t)
	env.deploy(t, "run-1")
	require.NoError(t, env.rollout.CompensateWorkload(context.Background(), env.request("run-1")))
	depErr, svcErr := env.objectErrors()
	require.True(t, k8serrors.IsNotFound(svcErr), "service: %v", svcErr)
	require.True(t, k8serrors.IsNotFound(depErr), "deployment: %v", depErr)
}

func TestCluster_LookupReportsOnlyThisRun(t *testing.T) {
	env := newClusterEnv(t)
	env.deploy(t, "run-1")
	_, found, err := env.rollout.LookupWorkload(context.Background(), env.request("run-2"))
	require.NoError(t, err)
	require.False(t, found)
	_, found, err = env.rollout.LookupWorkload(context.Background(), env.request("run-1"))
	require.NoError(t, err)
	require.True(t, found)
}

func TestCluster_ForeignServiceIsRefusedBeforeAnyChange(t *testing.T) {
	env := newClusterEnv(t)
	env.deploy(t, "run-1")
	services := env.cs.CoreV1().Services(env.ns)
	svc, err := services.Get(context.Background(), "orders", metav1.GetOptions{})
	require.NoError(t, err)
	svc.Labels[tenantLabel] = "tenant-b"
	_, err = services.Update(context.Background(), svc, metav1.UpdateOptions{})
	require.NoError(t, err)
	req := env.request("run-2")
	req.ImageRepository = "registry.invalid/other"
	_, err = env.rollout.ProvisionAndDeploy(context.Background(), req)
	require.Error(t, err)
	dep, err := env.cs.AppsV1().Deployments(env.ns).Get(context.Background(), "orders", metav1.GetOptions{})
	require.NoError(t, err)
	require.Contains(t, dep.Spec.Template.Spec.Containers[0].Image, "registry.invalid/orders@")
}

func TestCluster_ExistingNamespaceLabelsAreUnchanged(t *testing.T) {
	env := newClusterEnv(t)
	namespaces := env.cs.CoreV1().Namespaces()
	before, err := namespaces.Create(context.Background(), &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: env.ns}}, metav1.CreateOptions{})
	require.NoError(t, err)
	env.deploy(t, "run-1")
	after, err := namespaces.Get(context.Background(), env.ns, metav1.GetOptions{})
	require.NoError(t, err)
	require.Equal(t, before.Labels, after.Labels)
}

func TestCluster_OlderRunCannotCompensateNewerRun(t *testing.T) {
	env := newClusterEnv(t)
	env.deploy(t, "run-1")
	env.deploy(t, "run-2")
	require.NoError(t, env.rollout.CompensateWorkload(context.Background(), env.request("run-1")))
	depErr, svcErr := env.objectErrors()
	require.NoError(t, depErr)
	require.NoError(t, svcErr)
}

func TestCluster_LookupRefusesMismatchedServicePort(t *testing.T) {
	env := newClusterEnv(t)
	env.deploy(t, "run-1")
	req := env.request("run-1")
	req.Port++
	_, found, err := env.rollout.LookupWorkload(context.Background(), req)
	require.NoError(t, err)
	require.False(t, found)
}

func TestCluster_RedeployRestampsRunAndKeepsSubsetLabels(t *testing.T) {
	env := newClusterEnv(t)
	env.deploy(t, "run-1")
	deployments := env.cs.AppsV1().Deployments(env.ns)
	patch := []byte(`{"spec":{"template":{"metadata":{"labels":{"` + kernel.WorkloadVersionLabelKey + `":"stable"}}}}}`)
	_, err := deployments.Patch(context.Background(), "orders", types.StrategicMergePatchType, patch, metav1.PatchOptions{})
	require.NoError(t, err)
	env.deploy(t, "run-2")
	dep, err := deployments.Get(context.Background(), "orders", metav1.GetOptions{})
	require.NoError(t, err)
	require.Equal(t, "run-2", dep.Annotations[annotationDeployRunID])
	require.Equal(t, "run-1", dep.Annotations[annotationCreatorRun])
	require.Equal(t, "stable", dep.Spec.Template.Labels[kernel.WorkloadVersionLabelKey])
}

func TestCluster_StrategyDeployNeverRollsTheRunningDeployment(t *testing.T) {
	env := newClusterEnv(t)
	env.deploy(t, "run-1")
	req := env.request("run-2")
	req.StrategyID, req.ImageRepository = "plan-1", "registry.invalid/other"
	_, err := env.rollout.ProvisionAndDeploy(context.Background(), req)
	require.ErrorContains(t, err, "rollout engine unavailable")
	dep, err := env.cs.AppsV1().Deployments(env.ns).Get(context.Background(), "orders", metav1.GetOptions{})
	require.NoError(t, err)
	require.Contains(t, dep.Spec.Template.Spec.Containers[0].Image, "registry.invalid/orders@")
}
