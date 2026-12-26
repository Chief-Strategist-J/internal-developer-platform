/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR APP EXECUTION WIRING (V.3 role 15, X-05)

 1. Role:
    - Registers the Kubernetes app deployment executor when both Postgres and a cluster client exist.
 2. Invariants:
    - No cluster client means no executor; it is logged and deployments stay PENDING. Zero inline comments below this header.
*/
package deploymentorchestrator

import (
	"context"
	"time"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/infrastructure/lifecycle"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/infrastructure/ports"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/service"
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/kernel"
)

func appExecutorLifecycles(svc *service.DeploymentOrchestratorService, repo ports.OrchestratorRepositoryPort, deps ModuleDeps, tcfg config.TemporalConfig) []kernel.Lifecycle {
	execRepo, repoOK := repo.(ports.AppExecutionRepositoryPort)
	workloads, workOK := resolveRolloutExecutor(deps).(ports.AppWorkloadPort)
	if !repoOK || !workOK || deps.DB == nil || resolveKubeClient(deps) == nil {
		instrument.Log(context.Background(), observability.LogLevelWarn, "kubernetes app deployment executor is not running: database or cluster client unavailable")
		return nil
	}
	svc.WithAppExecution(execRepo, workloads, contracts.AppExecutionLimits{DeadlineSeconds: tcfg.ProcessDeadlineSecs, LeaseSeconds: tcfg.FinalizeTimeoutSeconds, BatchSize: tcfg.OutcomeReaperBatchSize})
	return []kernel.Lifecycle{lifecycle.NewAppExecutorLifecycle(svc, time.Duration(tcfg.OutcomeReaperIntervalSeconds)*time.Second, time.Duration(tcfg.FinalizeTimeoutSeconds)*time.Second)}
}
