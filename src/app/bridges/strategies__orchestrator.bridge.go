/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT STRATEGIES TO DEPLOYMENT-ORCHESTRATOR BRIDGE

  - Tenant ownership of an application, field mapping only.
*/
package bridges

import (
	"context"

	orchestrator "internal-developer-platform/src/features/deployment-orchestrator"
	deploymentstrategies "internal-developer-platform/src/features/deployment-strategies"
)

type strategiesAppDirectory struct {
	provider orchestrator.AppCatalogBridgeProvider
}

func NewStrategiesAppDirectory(provider orchestrator.AppCatalogBridgeProvider) deploymentstrategies.AppDirectory {
	return strategiesAppDirectory{provider: provider}
}

func (b strategiesAppDirectory) AppExists(ctx context.Context, tenantID, appID string) (bool, error) {
	_, found, err := b.provider.GetApplicationSummary(ctx, tenantID, appID)
	return found, err
}
