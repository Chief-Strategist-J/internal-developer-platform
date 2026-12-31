/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR PORTS (V.3 role 08)

 1. Role:
    - Defines repository, security gate, policy gate, ecosystem governance, and rollout ports.
 2. Invariants:
    - Zero concrete adapter imports; zero inline comments below this header.
*/
package ports

import (
	"context"
	"time"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/shared/kernel/orchestration"
)

type OrchestratorRepositoryPort interface {
	SaveRun(ctx context.Context, run contracts.DeploymentRun) error
	UpdateRun(ctx context.Context, run contracts.DeploymentRun) error
	GetRunByID(ctx context.Context, tenantID string, id string) (*contracts.DeploymentRun, error)
	HasReadyPlatformBuild(ctx context.Context, tenantID, serviceName, repository, digest string) (bool, error)
	ListRuns(ctx context.Context, tenantID, afterID string, limit int) ([]contracts.DeploymentRun, error)
	GetPreviousReadyRun(ctx context.Context, tenantID string, runID string) (*contracts.DeploymentRun, error)
	GetRollbackRunFor(ctx context.Context, tenantID string, runID string) (*contracts.DeploymentRun, error)
}

type StrategyPlanPort interface {
	GetPlan(ctx context.Context, tenantID string, planID string) (contracts.StrategyPlanRef, bool, error)
}

type OrchestrationDurabilityPort interface {
	SaveStepResult(ctx context.Context, rec contracts.StepResultRecord) error
	FindStepResult(ctx context.Context, tenantID string, stepKey string) (*orchestration.StepOutcome, error)
	SaveOutcomeAndOutbox(ctx context.Context, outcome contracts.ProcessOutcomeRecord, event contracts.OutboxEventRecord) error
	ListOutboxEvents(ctx context.Context, tenantID string) ([]contracts.OutboxEventRecord, error)
}

type OutcomeRecoveryPort interface {
	ListRunsAwaitingOutcome(ctx context.Context, olderThan time.Time, limit int) ([]contracts.DeploymentRun, error)
}

type WorkloadLifecyclePort interface {
	CompensateWorkload(ctx context.Context, req contracts.DeployRequest) error
	LookupWorkload(ctx context.Context, req contracts.DeployRequest) (string, bool, error)
}

type SecurityGatePort interface {
	CheckImageAdmission(ctx context.Context, req contracts.DeployRequest) (bool, string, error)
}

type PolicyGatePort interface {
	CheckPolicyAdmission(ctx context.Context, req contracts.DeployRequest) (bool, string, error)
}

type IdentityGatePort interface {
	CheckCallerIdentity(ctx context.Context, req contracts.DeployRequest) (bool, string, error)
}

type EcosystemGovernancePort interface {
	RunPreDeployChecks(ctx context.Context, runID string, req contracts.DeployRequest) ([]contracts.StageResult, string, error)
	RunPostDeployChecks(ctx context.Context, runID string, req contracts.DeployRequest) ([]contracts.StageResult, error)
}

type RolloutExecutorPort interface {
	ProvisionAndDeploy(ctx context.Context, req contracts.DeployRequest) (string, error)
}

type WorkloadInventoryPort interface {
	ListWorkloads(ctx context.Context, tenantID string) (contracts.WorkloadInventory, error)
	ClusterImages(ctx context.Context) (images []string, truncated bool, err error)
}

// OperationAuditPort records a destructive operation; an error means it must not happen.
type OperationAuditPort interface {
	Record(ctx context.Context, tenantID, actorID, verb, targetType, targetID string) error
}

type GateRunnerPort interface {
	RunPreDeployGates(ctx context.Context, runID string, req contracts.DeployRequest) ([]contracts.StageResult, string, error)
}
