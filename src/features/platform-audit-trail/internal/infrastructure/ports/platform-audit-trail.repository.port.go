/*
ALGORITHM & ARCHITECTURE BLUEPRINT: PLATFORM AUDIT TRAIL PORTS (V.3 role 10, D-03)

 1. Role:
    - AuditOutboxPort appends inside the caller transaction (ACID with the mutation, P0-01) and claims/marks rows for the relay.
    - AuditEventStorePort is the append-only ledger; UnitOfWork scopes the relay transaction.
 2. Invariants:
    - Tier-0 Append without a caller transaction fails closed with ErrTxRequired.
    - A nested UnitOfWork.Run isolates one row: its failure rolls back only that row's writes.
    - A claimed row that cannot be decoded is returned with DecodeErr, never as a batch failure.
    - Zero inline comments below this header.
*/
package ports

import (
	"context"
	"database/sql"

	"internal-developer-platform/src/features/platform-audit-trail/internal/contracts"
)

type AuditOutboxPort interface {
	Append(ctx context.Context, tx *sql.Tx, ev contracts.AuditEvent) error
	ClaimPending(ctx context.Context, limit int) ([]contracts.PendingEvent, error)
	MarkPublished(ctx context.Context, tenantID, eventID string) error
	MarkFailed(ctx context.Context, tenantID, eventID string) error
	PruneOutbox(ctx context.Context, retention contracts.Retention) (int64, error)
}

type AuditEventStorePort interface {
	Insert(ctx context.Context, ev contracts.AuditEvent) (bool, error)
	List(ctx context.Context, q contracts.ListQuery) ([]contracts.AuditEvent, error)
	Summarize(ctx context.Context, tenantID string, hideSensitive bool) (contracts.Summary, error)
}

type RetentionPort interface {
	RunTenant(ctx context.Context, tenantID string, fn func(tx *sql.Tx) error) error
	GetRetention(ctx context.Context, tenantID string) (contracts.RetentionSetting, error)
	SaveRetention(ctx context.Context, tx *sql.Tx, s contracts.RetentionSetting) error
}

type UnitOfWork interface {
	Run(ctx context.Context, fn func(ctx context.Context) error) error
}

type InboxPort interface {
	RunTenant(ctx context.Context, tenantID string, fn func(tx *sql.Tx) error) error
	MarkProcessed(ctx context.Context, tx *sql.Tx, ev contracts.InboundEvent) (bool, error)
	PruneProcessed(ctx context.Context, retention contracts.Retention) (int64, error)
}
