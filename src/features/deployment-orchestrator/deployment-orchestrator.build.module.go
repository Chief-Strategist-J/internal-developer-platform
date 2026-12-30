/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR BUILD WIRING (V.3 role 15, X-05)

 1. Role:
    - Maps the build config section and optional bridges onto the service and registers the build worker lifecycle.
 2. Invariants:
    - Fail closed: missing bridges or non-positive limits turn server and ci builds off instead of defaulting in code.
    - Zero inline comments below this header; every function <= 30 non-blank lines.
*/
package deploymentorchestrator

import (
	"context"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/infrastructure/adapters"
	"time"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/infrastructure/lifecycle"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/service"
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/shared/kernel"
)

type configEntitlement struct{ ciEnabled bool }

func (e configEntitlement) Allow(_ context.Context, _ string, _ string) (bool, error) {
	return e.ciEnabled, nil
}

func buildSettingsValid(c config.BuildConfig) bool {
	return c.BatchSize > 0 && c.WorkerIntervalSeconds > 0 && c.WorkerTickTimeoutSecs > 0 && c.ClaimLeaseSeconds > c.WorkerTickTimeoutSecs &&
		c.ClaimLeaseSeconds > c.StageTimeoutSeconds && c.CIPollIntervalSeconds > 0 && c.StageTimeoutSeconds > 0 && c.TotalDeadlineSeconds > 0 &&
		c.MaxConcurrentBuilds > 0 && c.WorkerShutdownSecs > 0
}

func buildSettings(deps ModuleDeps) service.BuildSettings {
	if deps.Config == nil || !buildSettingsValid(deps.Config.Build) {
		return service.BuildSettings{}
	}
	c := deps.Config.Build
	return service.BuildSettings{
		ServerEnabled: c.ServerEnabled, ServerExecutor: c.ServerExecutor, CIAllowed: c.CIEnabled && len(c.AllowedRegistries) > 0 && c.ImageRepositoryPrefix != "",
		ImageRepositoryPrefix: c.ImageRepositoryPrefix, KeepImages: c.KeepImages, AllowedRegistries: c.AllowedRegistries, BatchSize: c.BatchSize,
		ClaimLease:          time.Duration(c.ClaimLeaseSeconds) * time.Second,
		CIPollInterval:      time.Duration(c.CIPollIntervalSeconds) * time.Second,
		StageTimeout:        time.Duration(c.StageTimeoutSeconds) * time.Second,
		TotalDeadline:       time.Duration(c.TotalDeadlineSeconds) * time.Second,
		RolloutPollInterval: time.Duration(c.WorkerIntervalSeconds) * time.Second,
	}
}

func wireBuild(svc *service.DeploymentOrchestratorService, deps ModuleDeps) {
	var entitle BuildEntitlementBridge = deps.BuildEntitlement
	if entitle == nil && deps.Config != nil {
		entitle = configEntitlement{ciEnabled: deps.Config.Build.CIEnabled}
	}
	svc.WithBuild(adapters.TraceImageBuilder(deps.ImageBuilder), adapters.TraceCIBuild(deps.CIBuild), adapters.TraceBuildEntitlement(entitle), adapters.TraceImageGate(deps.ImageGate), buildSettings(deps))
}

func buildWorkerLifecycles(svc *service.DeploymentOrchestratorService, deps ModuleDeps) []kernel.Lifecycle {
	if deps.Config == nil || !buildSettingsValid(deps.Config.Build) || (deps.ImageBuilder == nil && deps.CIBuild == nil) {
		return nil
	}
	c := deps.Config.Build
	return []kernel.Lifecycle{lifecycle.NewBuildWorkerLifecycle(svc, lifecycle.BuildWorkerSettings{
		Interval: time.Duration(c.WorkerIntervalSeconds) * time.Second, TickTimeout: time.Duration(c.WorkerTickTimeoutSecs) * time.Second,
		MaxConcurrent: c.MaxConcurrentBuilds, ShutdownTimeout: time.Duration(c.WorkerShutdownSecs) * time.Second,
	})}
}
