/*
ALGORITHM & ARCHITECTURE BLUEPRINT: POLICY-AS-CODE TFP PORTS (V.3 role 08)

 1. Role:
    - Outbound port for loading Terraform plan details from infrastructure-as-code
    and persisting TFP evaluation records with outbox emission.
 2. Invariants:
    - Zero inline comments below this header.
*/
package ports

import (
	"context"

	"internal-developer-platform/src/features/policy-as-code/internal/contracts"
)

type TerraformPlanPort interface {
	GetTerraformPlan(ctx context.Context, tenantID, planID string) (contracts.TerraformPlanInput, error)
}

type TFPCheckRepositoryPort interface {
	ListActiveTFPPolicies(ctx context.Context, tenantID string) ([]contracts.PolicyRecord, error)
	SaveTFPCheckResult(ctx context.Context, checkID string, res contracts.PolicyCheckResult) (contracts.PolicyCheckResult, error)
}
