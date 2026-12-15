/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOY HISTORY CONSUMER PORT (V.3 role 10, X-03, DM-14)

1. Purpose:
   - Feature-owned port that resolves a deploy run id (soft reference) and the previous good run of the
     same service and environment, so rollback targets come from data instead of typed SHAs.
2. Invariants:
   - Implemented only by a bridge in src/app; a missing run is reported as found=false, never as an error.
   - Zero inline comments below this header.
*/

package ports

import (
	"context"

	"internal-developer-platform/src/features/automated-rollback/internal/contracts"
)

type DeployHistoryPort interface {
	GetRun(ctx context.Context, tenantID, runID string) (contracts.DeployRunRef, bool, error)
	PreviousGoodRun(ctx context.Context, tenantID, runID string) (contracts.DeployRunRef, bool, error)
}
