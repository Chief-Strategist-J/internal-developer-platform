/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT STRATEGIES TO DEPLOYMENT-ORCHESTRATOR BRIDGE

  - Tenant ownership of an application, field mapping only.
*/
package bridges

import (
	"context"
	"database/sql"

	orchestrator "internal-developer-platform/src/features/deployment-orchestrator"
	deploymentstrategies "internal-developer-platform/src/features/deployment-strategies"
	rbac "internal-developer-platform/src/features/role-based-access-control"
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/middleware"
)

type strategiesAppDirectory struct {
	provider orchestrator.AppCatalogBridgeProvider
}

// NewStrategiesAppDirectoryFromDB wires the directory to the orchestrator's application catalogue.
func NewStrategiesAppDirectoryFromDB(db *sql.DB, cfg *config.AppConfig) deploymentstrategies.AppDirectory {
	return NewStrategiesAppDirectory(orchestrator.BuildModule(orchestrator.ModuleDeps{DB: db, Config: cfg}).AppCatalogProvider())
}

// NewRBACMiddlewareFromDB builds the permission middleware the way the server does.
func NewRBACMiddlewareFromDB(db *sql.DB, cfg *config.AppConfig) *middleware.RBACMiddleware {
	return middleware.NewRBACMiddleware(rbac.BuildModule(rbac.ModuleDeps{DB: db, Config: cfg}).Authorizer())
}

func NewStrategiesAppDirectory(provider orchestrator.AppCatalogBridgeProvider) deploymentstrategies.AppDirectory {
	return strategiesAppDirectory{provider: provider}
}

func (b strategiesAppDirectory) AppExists(ctx context.Context, tenantID, appID string) (bool, error) {
	_, found, err := b.provider.GetApplicationSummary(ctx, tenantID, appID)
	return found, err
}

// WireProgressiveRollout sends deploys that name a rollout plan through the rollout engine.
func WireProgressiveRollout(orch *orchestrator.DeploymentOrchestratorModule, strategies *deploymentstrategies.DeploymentStrategiesModule) {
	orch.SetProgressiveRollout(func(ctx context.Context, in orchestrator.ProgressiveRollout) error {
		return strategies.StartDeployRollout(ctx, deploymentstrategies.DeployRollout(in))
	}, strategies.StopDeployRollout)
}
