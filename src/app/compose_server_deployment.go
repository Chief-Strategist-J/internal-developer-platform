package app

import (
	"database/sql"
	"time"

	"internal-developer-platform/src/app/bridges"
	deploymentorchestrator "internal-developer-platform/src/features/deployment-orchestrator"
	serverdeployment "internal-developer-platform/src/features/server-deployment"
	servicecatalog "internal-developer-platform/src/features/service-catalog"
	sourcecontrolintegration "internal-developer-platform/src/features/source-control-integration"
	"internal-developer-platform/src/infra/config"
)

func buildServerDeploymentModule(db *sql.DB, cfg *config.AppConfig, mw sharedMiddleware, out *PlatformServices) *serverdeployment.ServerDeploymentModule {
	source := func() sourcecontrolintegration.SourceBuild {
		if out.SourceControlModule == nil {
			return nil
		}
		build, _ := out.SourceControlModule.SourceControl().(sourcecontrolintegration.SourceBuild)
		return build
	}
	return serverdeployment.BuildModule(serverdeployment.ModuleDeps{
		DB: db, Config: serverdeployment.Config(cfg.ServerDeployment), Broker: mw.broker,
		Keys:   &bridges.ServerDeploymentKeys{Secrets: out.SecretsModule.Secrets(), HopTimeout: time.Duration(max(1, cfg.SourceControl.VerifyTimeoutSeconds)) * time.Second},
		Source: &bridges.ServerDeploymentSource{Source: source},
		Runs: &bridges.ServerDeploymentRuns{Provider: func() deploymentorchestrator.DeployRunProvider {
			if out.OrchestratorModule == nil {
				return nil
			}
			return out.OrchestratorModule.RunProvider()
		}},
		DNS: &bridges.ServerDeploymentDNS{Catalog: func() *servicecatalog.ServiceCatalogModule { return out.CatalogModule }},

		RBACMiddleware: mw.rbacMW, IdempotencyMiddleware: mw.idempMW,
	})
}
