/*
ALGORITHM & ARCHITECTURE BLUEPRINT: COST ALLOCATION INDEX (V.3 role 13, X-05)

1. Role:
   - Public feature entrypoint exporting the Module constructor and CatalogLabelBridge port only.
2. Invariants:
   - Zero internal services, rules or contracts exported outside the feature.
   - Zero inline comments below this header.
*/

package costallocation

import "context"

type CatalogServiceLabel struct {
	ID     string
	Name   string
	Owner  string
	Status string
}

type CatalogLabelBridge interface {
	ValidateServiceOwner(ctx context.Context, tenantID string, serviceID string) (CatalogServiceLabel, error)
}

type CostBridgeProvider interface {
	CheckAllocationRunExists(ctx context.Context, runID string) (bool, error)
	ResolveTenantBillingAccount(ctx context.Context, tenantID string) (string, error)
	UpsertTenantBillingAccount(ctx context.Context, tenantID string, billingAccountID string) error
}

func NewModule(deps ModuleDeps) *CostAllocationModule {
	return BuildModule(deps)
}
