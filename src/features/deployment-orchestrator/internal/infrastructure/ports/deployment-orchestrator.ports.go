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

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
)

type OrchestratorRepositoryPort interface {
	SaveRun(ctx context.Context, run contracts.DeploymentRun) error
	UpdateRun(ctx context.Context, run contracts.DeploymentRun) error
	GetRunByID(ctx context.Context, tenantID string, id string) (*contracts.DeploymentRun, error)
	ListRuns(ctx context.Context, tenantID string) ([]contracts.DeploymentRun, error)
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

type GateRunnerPort interface {
	RunPreDeployGates(ctx context.Context, runID string, req contracts.DeployRequest) ([]contracts.StageResult, string, error)
}
