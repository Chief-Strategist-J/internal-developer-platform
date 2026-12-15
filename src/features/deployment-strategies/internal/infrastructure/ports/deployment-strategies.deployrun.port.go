/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOY RUN LOOKUP CONSUMER PORT (V.3 role 06, X-03, DM-14)

1. Purpose:
   - Feature-owned port that resolves a deploy run id (soft reference) into a run summary, so a rollout
     derives its workload and target image from deployment data instead of typed values.
2. Invariants:
   - Implemented only by a bridge in src/app; a missing or cross-tenant run is found=false, never an error.
   - Zero inline comments below this header.
*/

package ports

import (
	"context"

	"internal-developer-platform/src/features/deployment-strategies/internal/contracts"
)

type DeployRunLookupPort interface {
	GetRunSummary(ctx context.Context, tenantID, runID string) (contracts.DeployRunSummary, bool, error)
}
