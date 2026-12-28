/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INFRASTRUCTURE AS CODE PUBLIC EXPORT BARREL (V.3 role 13, X-05)

1. Purpose:
   - Publishes the Module and the per-tenant SCM targets contract, type and constants that src/app bridges implement and use; the feature exposes no cross-feature provider.
2. Invariants:
   - Zero internal types or Service() accessors exported.
   - Zero inline comments below this header.
*/

package infrastructureascode

import (
	"context"

	"internal-developer-platform/src/features/infrastructure-as-code/internal/contracts"
	"internal-developer-platform/src/features/infrastructure-as-code/internal/infrastructure/ports"
)

type (
	Module           = InfrastructureAsCodeModule
	SCMTarget        = contracts.SCMTarget
	SCMTargets       = ports.SCMTargetPort
	ConnectorSecrets = ports.ConnectorSecretPort
	CloudSession     = contracts.CloudSession
)

const SCMServiceRef = contracts.SCMServiceRef

const (
	SCMProviderGitHub = contracts.SCMProviderGitHub
	SCMProviderGitLab = contracts.SCMProviderGitLab
)

type PlanChangeSummary struct {
	Address      string
	ResourceType string
	Action       string
	Attributes   map[string]string
}

type PlanBridgeSummary struct {
	PlanID      string
	WorkspaceID string
	TenantID    string
	Environment string
	Expired     bool
	Superseded  bool
	Changes     []PlanChangeSummary
}

type TerraformPlanBridgeProvider interface {
	GetPlanForPolicyCheck(ctx context.Context, tenantID, planID string) (PlanBridgeSummary, error)
}

type TFPolicyCheckBridge interface {
	CheckPlanPolicies(ctx context.Context, tenantID, planID string) (status string, findings []any, err error)
}
