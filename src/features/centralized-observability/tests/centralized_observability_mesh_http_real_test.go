//go:build realcluster

/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY MESH ENDPOINT REAL TEST

  - Calls all fourteen mesh endpoints over HTTP with a token issued by the real RBAC module, against the real
    Prometheus, Tempo, Loki and Kubernetes named by PROMETHEUS_URL, TEMPO_URL, LOKI_URL and KUBECONFIG.
*/
package tests

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"internal-developer-platform/src/app/apptest"
	restv1 "internal-developer-platform/src/features/centralized-observability/internal/api/rest/v1"
	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/features/centralized-observability/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/centralized-observability/internal/service"
	k8sclient "internal-developer-platform/src/infra/clients/kubernetes"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/shared/constants"
)

const testMaxItems = 50

func testLimits(context.Context) (contracts.MeshLimits, error) {
	return contracts.MeshLimits{MaxWindow: time.Hour, SampleWindow: 5 * time.Minute, MaxItems: testMaxItems}, nil
}

func realMeshHandler(t *testing.T, cfg *config.AppConfig) *restv1.MeshObservabilityHandler {
	t.Helper()
	o, opts := cfg.CentralizedObservability, realOptions(cfg)
	client, err := k8sclient.NewKubernetesClientFromConfig(realEnv(t, "KUBECONFIG"), "", resilience.DefaultResilienceConfig())
	require.NoError(t, err)
	bounds := contracts.TraceBounds{
		MaxSpans: o.MaxSpans, MaxAttributesPerSpan: o.MaxAttributesPerSpan,
		MaxAttributeValueBytes: o.MaxAttributeValueBytes, MaxBottlenecks: o.MaxBottlenecks,
	}
	tempo := adapters.NewTempoAdapter(realEnv(t, "TEMPO_URL"), http.DefaultClient, opts)
	logs := service.NewObservabilityService(adapters.NewLokiAdapter(realEnv(t, "LOKI_URL"), http.DefaultClient, opts), tempo, bounds)
	mesh := service.NewMeshObservabilityService(service.MeshPorts{
		Metrics: adapters.NewMeshPrometheusAdapter(realEnv(t, "PROMETHEUS_URL"), http.DefaultClient, opts), Traces: tempo,
		Cluster: adapters.NewMeshNamespaceAdapter(client.Clientset(), cfg.Kubernetes.ClusterInfo.TenantLabelKey, opts),
		Limits:  testLimits,
	}, logs, contracts.MeshSettings{
		ClusterIDs:         cfg.Mesh.ClusterIDs,
		DefaultStepSeconds: o.DefaultStepSeconds, MaxStepSeconds: o.MaxStepSeconds,
	})
	limits := contracts.Limits{DefaultStepSeconds: o.DefaultStepSeconds, MaxSearchLength: o.MaxSearchLength}
	return restv1.NewMeshObservabilityHandler(mesh, restv1.NewObservabilityHandler(logs, limits))
}

func meshPath(pattern, cluster string) string {
	id := contracts.MeshServiceID("istio-system", "istiod")
	return strings.NewReplacer("{clusterId}", cluster, "{id}", id, "{traceId}", strings.ReplaceAll(uuid.NewString(), "-", "")).Replace(pattern)
}

func TestMeshEndpoints_Real(t *testing.T) {
	cfg := realMeshConfig(t)
	mux := http.NewServeMux()
	for pattern, handler := range realMeshHandler(t, cfg).Handlers() {
		mux.Handle(pattern, handler)
	}
	signed, tenant := apptest.As(mux), uuid.NewString()
	now := time.Now().UTC()
	window := url.Values{"from": {now.Add(-5 * time.Minute).Format(time.RFC3339)}, "to": {now.Format(time.RFC3339)}}.Encode()
	for _, route := range meshRoutes() {
		cluster := cfg.Mesh.ClusterIDs[0]
		if route == constants.EndpointNetMeshObsTraceByID {
			require.Equal(t, http.StatusNotFound, callObsMux(t, signed, tenant, meshPath(route, cluster)).Code, route)
			continue
		}
		ok := callObsMux(t, signed, tenant, meshPath(route, cluster)+"?"+window)
		require.Equal(t, http.StatusOK, ok.Code, route+" "+ok.Body.String())
		require.Equal(t, http.StatusBadRequest, callObsMux(t, signed, tenant, meshPath(route, cluster)).Code, route)
		require.Equal(t, http.StatusBadRequest, callObsMux(t, signed, tenant, meshPath(route, cluster)+"?"+window+"&x=1").Code, route)
		require.Equal(t, http.StatusNotFound, callObsMux(t, signed, tenant, meshPath(route, "no-such")+"?"+window).Code, route)
		t.Logf("%s %s", route, ok.Body.String())
	}
}

func meshRoutes() []string {
	return []string{
		constants.EndpointNetMeshObsOverview, constants.EndpointNetMeshObsTopology, constants.EndpointNetMeshObsTraffic,
		constants.EndpointNetMeshObsLatency, constants.EndpointNetMeshObsErrors, constants.EndpointNetMeshObsThroughput,
		constants.EndpointNetMeshObsConnections, constants.EndpointNetMeshObsTraces, constants.EndpointNetMeshObsTraceByID,
		constants.EndpointNetMeshObsServiceMetrics, constants.EndpointNetMeshObsServiceVersions,
		constants.EndpointNetMeshServiceMetrics, constants.EndpointNetMeshServiceTraces, constants.EndpointNetMeshServiceLogs,
	}
}
