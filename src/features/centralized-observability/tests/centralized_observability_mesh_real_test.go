//go:build realcluster

/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY MESH REAL CLUSTER TEST

  - Sends every mesh query to the real Prometheus, Tempo, Loki and Kubernetes named by
    PROMETHEUS_URL, TEMPO_URL, LOKI_URL and KUBECONFIG, so a query the store rejects fails here.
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

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/features/centralized-observability/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/centralized-observability/internal/infrastructure/ports"
	k8sclient "internal-developer-platform/src/infra/clients/kubernetes"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/config"
)

func realEnv(t *testing.T, name string) string {
	t.Helper()
	value := os.Getenv(name)
	require.NotEmpty(t, value, name+" must name the real system under test")
	return value
}

func realMeshConfig(t *testing.T) *config.AppConfig {
	t.Helper()
	cfg, err := config.LoadConfig("../../../../config/default.yaml")
	require.NoError(t, err)
	return cfg
}

func realOptions(cfg *config.AppConfig) adapters.VendorOptions {
	o := cfg.CentralizedObservability
	return adapters.VendorOptions{Timeout: time.Duration(o.RequestTimeoutSeconds) * time.Second, MaxBytes: int64(o.MaxResponseBytes)}
}

func realWindow(cfg *config.AppConfig) ports.MeshWindow {
	span := 5 * time.Minute
	step := time.Duration(cfg.CentralizedObservability.DefaultStepSeconds) * time.Second
	now := time.Now().UTC()
	return ports.MeshWindow{From: now.Add(-span), To: now, Step: step, Rate: step}
}

func realScopes(cfg *config.AppConfig) []ports.MeshScope {
	ns := cfg.Mesh.ControlPlaneNamespace
	return []ports.MeshScope{
		{TenantID: uuid.NewString()},
		{TenantID: uuid.NewString(), Namespaces: []string{ns}},
		{TenantID: uuid.NewString(), Namespaces: []string{ns}, ServiceName: "istiod"},
	}
}

func TestMeshPrometheusQueries_Real(t *testing.T) {
	cfg := realMeshConfig(t)
	prom := adapters.NewMeshPrometheusAdapter(realEnv(t, "PROMETHEUS_URL"), http.DefaultClient, realOptions(cfg))
	ctx, window := context.Background(), realWindow(cfg)
	signals := []string{
		contracts.SignalOverview, contracts.SignalTraffic, contracts.SignalLatency, contracts.SignalErrors,
		contracts.SignalThroughput, contracts.SignalConnections, contracts.SignalService,
	}
	for _, scope := range realScopes(cfg) {
		for _, signal := range signals {
			series, err := prom.Series(ctx, scope, window, signal)
			require.NoError(t, err, signal)
			t.Logf("%s namespaces=%v service=%q series=%d", signal, scope.Namespaces, scope.ServiceName, len(series))
		}
		topology, err := prom.Topology(ctx, scope, window)
		require.NoError(t, err)
		versions, err := prom.ServiceVersions(ctx, scope, window)
		require.NoError(t, err)
		t.Logf("topology nodes=%d edges=%d versions=%d", len(topology.Nodes), len(topology.Edges), len(versions))
	}
}

func TestMeshTraceSearch_Real(t *testing.T) {
	cfg := realMeshConfig(t)
	tempo := adapters.NewTempoAdapter(realEnv(t, "TEMPO_URL"), http.DefaultClient, realOptions(cfg))
	for _, scope := range realScopes(cfg) {
		found, err := tempo.SearchTraces(context.Background(), scope, realWindow(cfg), testMaxItems)
		require.NoError(t, err)
		require.Empty(t, found, "a tenant that never sent a span sees no trace")
	}
}

func TestMeshLogSearch_Real(t *testing.T) {
	cfg := realMeshConfig(t)
	loki := adapters.NewLokiAdapter(realEnv(t, "LOKI_URL"), http.DefaultClient, realOptions(cfg))
	window := realWindow(cfg)
	found, err := loki.SearchLogs(context.Background(), contracts.LogQuery{
		TenantID: uuid.NewString(), Service: "istiod", Namespace: cfg.Mesh.ControlPlaneNamespace, Level: "ERROR",
		Contains: "x", From: window.From, To: window.To, Limit: testMaxItems,
	})
	require.NoError(t, err)
	require.Empty(t, found, "a tenant that never logged sees no line")
}

func TestMeshNamespaces_Real(t *testing.T) {
	cfg := realMeshConfig(t)
	client, err := k8sclient.NewKubernetesClientFromConfig(realEnv(t, "KUBECONFIG"), "", resilience.DefaultResilienceConfig())
	require.NoError(t, err)
	lookup := adapters.NewMeshNamespaceAdapter(client.Clientset(), cfg.Kubernetes.ClusterInfo.TenantLabelKey, realOptions(cfg))
	all, err := lookup.Namespaces(context.Background(), "", true)
	require.NoError(t, err)
	require.Contains(t, all, cfg.Mesh.ControlPlaneNamespace)
	own, err := lookup.Namespaces(context.Background(), uuid.NewString(), false)
	require.NoError(t, err)
	require.Empty(t, own, "a tenant without a namespace sees none")
}
