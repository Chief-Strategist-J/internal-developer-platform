package app

import (
	"database/sql"
	"time"

	"internal-developer-platform/src/app/bridges"
	serverdeployment "internal-developer-platform/src/features/server-deployment"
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
		Keys:           &bridges.ServerDeploymentKeys{Secrets: out.SecretsModule.Secrets(), HopTimeout: time.Duration(max(1, cfg.SourceControl.VerifyTimeoutSeconds)) * time.Second},
		Source:         &bridges.ServerDeploymentSource{Source: source},
		RBACMiddleware: mw.rbacMW, IdempotencyMiddleware: mw.idempMW,
	})
}
