/*
ALGORITHM & ARCHITECTURE BLUEPRINT: NODE CAPACITY LIMIT PORT (V.3 role 10)

 1. Role:
    - Stores the per-tenant, per-cluster, per-node CPU limit.
 2. Invariants:
    - Zero inline comments below this header.
*/
package ports

import (
	"context"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
)

type CapacityLimitPort interface {
	ListCapacityLimits(ctx context.Context, tenantID, clusterID string) ([]contracts.CapacityLimit, error)
	SetCapacityLimit(ctx context.Context, tenantID, clusterID string, limit contracts.CapacityLimit) (contracts.CapacityLimit, error)
}
