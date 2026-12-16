/*
ALGORITHM & ARCHITECTURE BLUEPRINT: AUTOMATED ROLLBACK PUBLIC EXPORT BARREL (V.3 role 14, X-05)

1. Purpose:
   - Exports BuildModule, ModuleDeps, AutomatedRollbackModule, and the root-only RollbackBridgeProvider
     contract for cross-feature SHA freeze and repeat-rollback breaker gating.
2. Invariants:
   - Zero internal types or Service() accessors exported (X-05).
   - Zero inline comments below this header.
*/

package automatedrollback

import (
	"context"

	"internal-developer-platform/src/features/automated-rollback/internal/contracts"
	"internal-developer-platform/src/features/automated-rollback/internal/infrastructure/ports"
)

type (
	OutboxRecord   = contracts.OutboxRecord
	EventPublisher = ports.EventPublisherPort
)

type DeployRun struct {
	RunID           string
	ServiceName     string
	Environment     string
	ImageRepository string
	ImageDigest     string
	CommitSHA       string
	Ref             string
}

type DeployHistoryBridge interface {
	GetRun(ctx context.Context, tenantID, runID string) (DeployRun, bool, error)
	PreviousGoodRun(ctx context.Context, tenantID, runID string) (DeployRun, bool, error)
}

type RollbackBridgeProvider interface {
	CheckReleaseAllowed(ctx context.Context, tenantID, serviceName, targetSHA string) (bool, string, error)
}
