/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ROUTING TO DEPLOYMENT-STRATEGIES BRIDGE (X-03)

  - Field mapping only.
*/
package bridges

import (
	"context"

	strategies "internal-developer-platform/src/features/deployment-strategies"
	"internal-developer-platform/src/features/routing"
)

type routingRolloutHosts struct {
	provider strategies.RolloutHostProvider
}

func NewRoutingRolloutHosts(provider strategies.RolloutHostProvider) routing.RolloutHosts {
	return routingRolloutHosts{provider: provider}
}

func (b routingRolloutHosts) HostOwnedByRollout(ctx context.Context, ref routing.ServiceRef) (bool, error) {
	return b.provider.HostOwnedByRollout(ctx, ref.TenantID, ref.Namespace, ref.Host)
}
