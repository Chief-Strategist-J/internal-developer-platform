/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR PORTS (V.3 role 08)

 1. Role:
    - Defines repository, security gate, policy gate, and rollout ports owned by deployment-orchestrator.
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

type RolloutExecutorPort interface {
	ProvisionAndDeploy(ctx context.Context, req contracts.DeployRequest) (string, error)
}
