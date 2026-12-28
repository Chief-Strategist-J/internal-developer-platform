package tests

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"internal-developer-platform/src/features/deployment-strategies/internal/contracts"
	"internal-developer-platform/src/features/deployment-strategies/internal/domain/workflows"
	"internal-developer-platform/src/features/deployment-strategies/internal/infrastructure/adapters"
	"internal-developer-platform/src/infra/clients/resilience"
)

// The live half needs a mesh workload with traffic: MESH_TEST_NAMESPACE and MESH_TEST_WORKLOAD.
func TestCanaryMeshQueriesAgainstPrometheus(t *testing.T) {
	url := os.Getenv("PROMETHEUS_URL")
	if url == "" {
		t.Skip("PROMETHEUS_URL is not set")
	}
	prom, err := adapters.NewPrometheusAnalysisAdapter(adapters.PrometheusAdapterConfig{BaseURL: url}, resilience.ResilienceConfig{})
	require.NoError(t, err)
	sample := func(namespace, workload string, build func(*contracts.RolloutExecution) (string, error)) []float64 {
		query, err := build(&contracts.RolloutExecution{Namespace: namespace, WorkloadID: workload})
		require.NoError(t, err)
		out, err := prom.QueryMetricSamples(context.Background(), "", workload, query, time.Minute)
		require.NoError(t, err)
		return out
	}

	missing := sample("no-such-namespace", "no-such-workload", workflows.CanaryDrainQuery)
	assert.False(t, workflows.IsZeroRPS(missing), "missing data must never allow teardown")

	namespace, workload := os.Getenv("MESH_TEST_NAMESPACE"), os.Getenv("MESH_TEST_WORKLOAD")
	if namespace == "" || workload == "" {
		t.Skip("MESH_TEST_NAMESPACE and MESH_TEST_WORKLOAD are not set")
	}
	drain := sample(namespace, workload, workflows.CanaryDrainQuery)
	require.NotEmpty(t, drain)
	assert.False(t, workflows.IsZeroRPS(drain), "canary with traffic is not drained")
	require.NotEmpty(t, sample(namespace, workload, workflows.ErrorRateQuery))
	t.Log("drain", drain, "error rate", sample(namespace, workload, workflows.ErrorRateQuery))
}
