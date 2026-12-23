/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CLOUD COST PORTS (CA-22)

 1. Role:
    - Defines persistence and external billing export query ports for tenant-scoped cloud costs and budgets.
 2. Invariants:
    - Concrete adapters talk directly to PostgreSQL (RLS) and configured billing endpoints; zero fakes.
    - Zero inline comments below header.
*/
package ports

import (
	"context"

	"internal-developer-platform/src/features/cost-allocation/internal/contracts"
)

type CloudCostRepositoryPort interface {
	ListCloudCostRecords(ctx context.Context, tenantID, from, to, provider string) ([]contracts.CloudCostRecord, error)
	ListCloudBudgets(ctx context.Context, tenantID, status string) ([]contracts.BudgetRecord, error)
	GetCloudBudget(ctx context.Context, tenantID, budgetID string) (contracts.BudgetRecord, error)
	CreateCloudBudget(ctx context.Context, rec contracts.BudgetRecord) (contracts.BudgetRecord, error)
	UpdateCloudBudget(ctx context.Context, rec contracts.BudgetRecord, expectedVersion int64) (contracts.BudgetRecord, error)
	DeleteCloudBudget(ctx context.Context, tenantID, budgetID string, expectedVersion int64) error
}

type CloudBillingExportPort interface {
	FetchCloudCostRecords(ctx context.Context, tenantID, from, to, provider string) ([]contracts.CloudCostRecord, error)
}
