/*
ALGORITHM & ARCHITECTURE BLUEPRINT: COST ALLOCATION REPOSITORY PORT (V.3 role 10, I-03, I-05)

1. Purpose:
   - Outbound persistence contract for allocation runs: the stored input snapshot makes every run replayable (CA-02).
2. Invariants:
   - SaveRun is idempotent by run id: an existing run is reported as a conflict so the caller can compare input hashes.
   - UpdateState is a conditional update (compare-and-set on the current state) so concurrent publishes cannot both win.
   - Errors are kernel PortError kinds; no driver types appear here.
   - Zero inline comments below this header.
*/

package ports

import (
	"context"

	"internal-developer-platform/src/features/cost-allocation/internal/contracts"
)

type RepositoryPort interface {
	SaveRun(ctx context.Context, run contracts.Run) error
	GetRun(ctx context.Context, runID string) (contracts.Run, error)
	UpdateState(ctx context.Context, runID string, from, to contracts.StatementState) (contracts.Run, error)
	ListPublishedLines(ctx context.Context, tenantID string) ([]contracts.StatementLine, error)
	ResolveTenantBillingAccount(ctx context.Context, tenantID string) (string, error)
	UpsertTenantBillingAccount(ctx context.Context, tenantID string, billingAccountID string) error
}
