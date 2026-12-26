//go:build realcluster

/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Mesh REAL CLUSTER TEST

  - Runs the service with its real adapters against the cluster in KUBECONFIG and the Prometheus in PROMETHEUS_URL.
  - MESH-ENROLL: enrollment labels a throwaway namespace and unenrollment removes both labels.
*/
package tests

import (
	"context"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"internal-developer-platform/src/features/mesh"
	"internal-developer-platform/src/features/mesh/internal/contracts"
	"internal-developer-platform/src/features/mesh/internal/domain/rules"
	"internal-developer-platform/src/features/mesh/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/mesh/internal/service"
	k8sclient "internal-developer-platform/src/infra/clients/kubernetes"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/config"
)

func realService(t *testing.T) (*service.MeshService, *k8sclient.KubernetesClient, *config.AppConfig) {
	t.Helper()
	cfg, err := config.LoadConfig("../../../../config/default.yaml")
	require.NoError(t, err)
	require.NoError(t, cfg.Mesh.Validate())
	kubeconfig := os.Getenv("KUBECONFIG")
	require.NotEmpty(t, kubeconfig, "KUBECONFIG must name the test cluster")
	client, err := k8sclient.NewKubernetesClientFromConfig(kubeconfig, "", resilience.DefaultResilienceConfig())
	require.NoError(t, err)
	dyn, err := k8sclient.NewDynamicClientFromConfig(kubeconfig, "")
	require.NoError(t, err)
	timeout := time.Duration(cfg.Mesh.RequestTimeoutSeconds) * time.Second
	cluster := adapters.NewKubernetesClusterAdapter(client.Clientset(), dyn, resilience.DefaultResilienceConfig(),
		adapters.ClusterOptions{ProxyContainer: cfg.Mesh.ProxyContainerName, MaxItems: cfg.Mesh.MaxItems, Timeout: timeout})
	telemetry, err := adapters.NewPrometheusTelemetryAdapter(adapters.PrometheusOptions{
		URL: os.Getenv("PROMETHEUS_URL"), Timeout: timeout, MaxResponseBytes: cfg.Mesh.MaxResponseBytes,
	}, resilience.DefaultResilienceConfig())
	require.NoError(t, err)
	return service.NewMeshService(cluster, telemetry, adapters.LogAuditAdapter{}, testSettings(cfg)), client, cfg
}

func testSettings(cfg *config.AppConfig) service.Settings {
	m := cfg.Mesh
	return service.Settings{
		ClusterIDs: m.ClusterIDs, ControlPlaneNamespace: m.ControlPlaneNamespace, ControlPlaneSelector: m.ControlPlaneSelector,
		GatewaySelector: m.GatewaySelector, ClusterDomain: m.ClusterDomain,
		DefaultWindowSeconds: m.DefaultWindowSeconds, MaxWindowSeconds: m.MaxWindowSeconds,
		Policy: rules.Policy{
			InjectionKey: m.InjectionLabelKey, InjectionValue: m.InjectionLabelValue,

			TenantLabelKey: cfg.Kubernetes.ClusterInfo.TenantLabelKey,
			Protected:      m.ProtectedNamespaces, ApprovalEnvironments: m.ApprovalEnvironments,
		},
	}
}

func platformScope(cfg *config.AppConfig) contracts.Scope {
	return contracts.Scope{TenantID: uuid.NewString(), ActorID: "mesh-real-test", ClusterID: cfg.Mesh.ClusterIDs[0], Platform: true}
}

func TestMeshReads_RealCluster(t *testing.T) {
	svc, _, cfg := realService(t)
	ctx, scope := context.Background(), platformScope(cfg)
	status, err := svc.Status(ctx, scope)
	require.NoError(t, err)
	require.True(t, status.Installed, "Istio must be installed")
	overview, err := svc.Overview(ctx, scope)
	require.NoError(t, err)
	version, err := svc.Version(ctx, scope)
	require.NoError(t, err)
	capabilities, err := svc.Capabilities(ctx, scope)
	require.NoError(t, err)
	topology, err := svc.Topology(ctx, scope, 0)
	require.NoError(t, err)
	workloads, err := svc.Workloads(ctx, scope, "istio-system")
	require.NoError(t, err)
	require.NotEmpty(t, workloads)
	t.Logf("overview=%+v version=%+v capabilities=%+v telemetry=%+v edges=%d", overview, version, capabilities, topology.Telemetry, len(topology.Edges))
}

func TestMeshServiceReads_RealCluster(t *testing.T) {
	svc, _, cfg := realService(t)
	ctx, scope := context.Background(), platformScope(cfg)
	id := contracts.EncodeServiceID(cfg.Mesh.ControlPlaneNamespace, "istiod")
	found, err := svc.Service(ctx, scope, id)
	require.NoError(t, err)
	require.NotEmpty(t, found.Ports)
	health, err := svc.Health(ctx, scope, id, 0)
	require.NoError(t, err)
	require.Equal(t, contracts.HealthHealthy, health.Status)
	_, err = svc.Routes(ctx, scope, id)
	require.NoError(t, err)
	dependencies, err := svc.Dependencies(ctx, scope, id, 0)
	require.NoError(t, err)
	_, err = svc.Callers(ctx, scope, id, 0)
	require.NoError(t, err)
	t.Logf("health=%+v dependencies=%+v", health, dependencies)
	tenant := contracts.Scope{TenantID: uuid.NewString(), ClusterID: scope.ClusterID}
	_, err = svc.Service(ctx, tenant, id)
	require.Error(t, err, "another tenant must not see the service")
	namespaces, err := svc.Namespaces(ctx, tenant)
	require.NoError(t, err)
	require.Empty(t, namespaces)
}

func TestMeshEnroll_RealCluster(t *testing.T) {
	svc, client, cfg := realService(t)
	ctx, scope := context.Background(), platformScope(cfg)
	name := "mesh-test-" + uuid.NewString()[:8]
	namespaces := client.Clientset().CoreV1().Namespaces()
	_, err := namespaces.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: name}}, metav1.CreateOptions{})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, namespaces.Delete(context.Background(), name, metav1.DeleteOptions{})) })
	_, err = svc.Enroll(ctx, scope, name, contracts.EnrollCommand{})
	require.Error(t, err, "enrollment without the confirmation must fail")
	command := contracts.EnrollCommand{ConfirmNamespace: name}
	enrolled, err := svc.Enroll(ctx, scope, name, command)
	require.NoError(t, err)
	require.True(t, enrolled.Namespace.Enrolled)
	removed, err := svc.Unenroll(ctx, scope, name)
	require.NoError(t, err)
	require.False(t, removed.Namespace.Enrolled)
	_, err = svc.Enroll(ctx, scope, cfg.Mesh.ControlPlaneNamespace,
		contracts.EnrollCommand{ConfirmNamespace: cfg.Mesh.ControlPlaneNamespace})
	require.Error(t, err, "protected namespace")
}

func TestMeshRoutes_RegisterWithoutConflict(t *testing.T) {
	cfg, err := config.LoadConfig("../../../../config/default.yaml")
	require.NoError(t, err)
	module, err := mesh.BuildModule(mesh.ModuleDeps{Config: cfg, ResilienceCfg: resilience.DefaultResilienceConfig()})
	require.NoError(t, err)
	require.NotPanics(t, func() { module.RegisterRoutes(http.NewServeMux()) })
}
