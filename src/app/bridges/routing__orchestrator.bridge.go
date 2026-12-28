/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ROUTING TO DEPLOYMENT-ORCHESTRATOR BRIDGE

  - Tenant ownership of an application, field mapping only.
*/
package bridges

import (
	"context"

	orchestrator "internal-developer-platform/src/features/deployment-orchestrator"
	"internal-developer-platform/src/features/routing"
)

type routingAppDirectory struct {
	provider orchestrator.AppCatalogBridgeProvider
}

func NewRoutingAppDirectory(provider orchestrator.AppCatalogBridgeProvider) routing.AppDirectory {
	return routingAppDirectory{provider: provider}
}

func (b routingAppDirectory) AppExists(ctx context.Context, tenantID, appID string) (bool, error) {
	_, found, err := b.provider.GetApplicationSummary(ctx, tenantID, appID)
	return found, err
}
