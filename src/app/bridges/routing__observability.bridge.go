/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ROUTING TO CENTRALIZED-OBSERVABILITY BRIDGE (X-03)

  - Field mapping only.
*/
package bridges

import (
	"context"

	"internal-developer-platform/src/features/routing"
)

type trafficSampleProvider interface {
	TrafficSample(ctx context.Context, tenantID, clusterID, namespace, service string) (errorRatio, p99LatencyMs float64, err error)
}

type routingTrafficHealth struct {
	provider trafficSampleProvider
}

func NewRoutingTrafficHealth(provider trafficSampleProvider) routing.TrafficHealth {
	return routingTrafficHealth{provider: provider}
}

func (b routingTrafficHealth) Sample(ctx context.Context, ref routing.ServiceRef) (routing.HealthSample, error) {
	ratio, latency, err := b.provider.TrafficSample(ctx, ref.TenantID, ref.ClusterID, ref.Namespace, ref.Host)
	return routing.HealthSample{ErrorRatio: ratio, P99LatencyMs: latency}, err
}
