/*
ALGORITHM & ARCHITECTURE BLUEPRINT: AUTOMATED ROLLBACK SETTINGS & OUTBOX PORTS (V.3 role 10, X-03)

1. Purpose:
   - Feature-owned ports for the per-tenant settings layer and the transactional outbox relay.
2. Invariants:
   - Ports depend only on feature contracts and standard context.
   - Zero inline comments below this header.
*/

package ports

import (
	"context"

	"internal-developer-platform/src/features/automated-rollback/internal/contracts"
)

type SettingsRepositoryPort interface {
	GetSettings(ctx context.Context, tenantID string) (*contracts.TenantSettings, error)
	SaveSettings(ctx context.Context, next contracts.TenantSettings, expectedVersion int64) (contracts.TenantSettings, error)
}

type OutboxPort interface {
	FetchUnpublishedOutbox(ctx context.Context, limit int) ([]contracts.OutboxRecord, error)
	MarkOutboxPublished(ctx context.Context, rec contracts.OutboxRecord) error
	RecordOutboxFailure(ctx context.Context, rec contracts.OutboxRecord, maxAttempts int, errKind string) (bool, error)
}

type EventPublisherPort interface {
	Publish(ctx context.Context, rec contracts.OutboxRecord) error
}

type ReasonRepositoryPort interface {
	ListReasons(ctx context.Context, tenantID string) ([]contracts.RollbackReason, error)
	CreateReason(ctx context.Context, tenantID, actorID string, reason contracts.RollbackReason) (bool, error)
}
