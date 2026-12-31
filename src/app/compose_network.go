/*
ALGORITHM & ARCHITECTURE BLUEPRINT: COMPOSITION OF MESH AND ROUTING (L-02, X-03)

 1. Role:
    - Builds mesh, then routing with its three asks: mesh readiness, rollout host ownership, traffic health.
 2. Invariants:
    - Zero inline comments below this header.
*/
package app

import (
	"database/sql"

	"internal-developer-platform/src/app/bridges"
	"internal-developer-platform/src/features/mesh"
	"internal-developer-platform/src/features/routing"
	"internal-developer-platform/src/infra/config"
)

func buildNetworkModules(db *sql.DB, cfg *config.AppConfig, mw sharedMiddleware, out *PlatformServices) error {
	clientset := resolveLocalKubeClientset(cfg, mw.resCfg)
	var err error
	out.MeshModule, err = mesh.BuildModule(mesh.ModuleDeps{
		DB: db, Config: cfg, ResilienceCfg: mw.resCfg, Clientset: clientset,
		RBACMiddleware: mw.rbacMW, IdempotencyMiddleware: mw.idempMW,
		Broker: mw.broker,
	})
	if err != nil {
		return err
	}
	out.RoutingModule = routing.BuildModule(routing.ModuleDeps{
		DB: db, Config: cfg, ResilienceCfg: mw.resCfg, Clientset: clientset,
		RBACMiddleware: mw.rbacMW, IdempotencyMiddleware: mw.idempMW,
		Broker:   mw.broker,
		Mesh:     bridges.NewRoutingMeshServices(out.MeshModule),
		Rollouts: bridges.NewRoutingRolloutHosts(out.DeploymentStrategiesModule.RolloutHosts()),
		Health:   bridges.NewRoutingTrafficHealth(out.ObservabilityModule),
		Apps:     bridges.NewRoutingAppDirectory(out.OrchestratorModule.AppCatalogProvider()),
	})
	out.DeploymentStrategiesModule.SetAppDirectory(bridges.NewStrategiesAppDirectory(out.OrchestratorModule.AppCatalogProvider()))
	out.OrchestratorModule.SetAppNetworkBridge(bridges.NewOrchestratorNetworkBridge(out.CatalogModule, out.RoutingModule, mw.authorizer))
	out.CatalogModule.SetNetworkBridges(
		bridges.NewCatalogCloudCredentialBridge(out.InfrastructureAsCodeModule),
		bridges.NewCatalogGatewayBridge(out.RoutingModule))
	return nil
}
