/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL POSTGRES INBOX & DLQ ADAPTER (V.3 role 11)

 1. Role:
    - Implements webhook DLQ queries/mutations and pending_confirmation operation_ledger lookup on PostgresAdapter.
 2. Invariants:
    - All statements execute inside a UnitOfWork transaction using Flow* queries from source-control-integration.sql.queries.go.
    - Every function <= 30 non-blank lines, <= 5 parameters; zero inline comments below this header.
*/
package adapters

import (
	"context"
	"time"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
	"internal-developer-platform/src/features/source-control-integration/internal/infrastructure/queries"
)

func (a *PostgresAdapter) MarkInboxDeadLetter(ctx context.Context, tenantID, id, lastError string, at time.Time) error {
	n, err := pgExec(ctx, "db.update webhook_inbox dlq", queries.FlowMarkInboxDeadLetter, tenantID, id, lastError, at)
	if err == nil && n == 0 {
		return contracts.ErrNotFound
	}
	return err
}

func (a *PostgresAdapter) ListDeadLetters(ctx context.Context, q contracts.ListQuery) ([]contracts.InboxEntry, error) {
	return pgQueryRows(ctx, "db.select webhook_inbox dlq", queries.FlowListDeadLetters, scanInbox, q.TenantID, q.AfterID, pgLimit(q.Limit))
}

func (a *PostgresAdapter) GetInboxEntry(ctx context.Context, tenantID, id string) (contracts.InboxEntry, error) {
	return pgFirst(pgQueryRows(ctx, "db.select webhook_inbox", queries.FlowGetInboxEntry, scanInbox, tenantID, id))
}

func (a *PostgresAdapter) ReplayDeadLetter(ctx context.Context, tenantID, id string) error {
	n, err := pgExec(ctx, "db.update webhook_inbox replay", queries.FlowReplayDeadLetter, tenantID, id)
	if err == nil && n == 0 {
		return contracts.ErrNotFound
	}
	return err
}

func (a *PostgresAdapter) PendingConfirmOperations(ctx context.Context, limit int) ([]contracts.Operation, error) {
	return pgQueryRows(ctx, "db.select operation_ledger", queries.FlowPendingConfirmOperations, scanOperation, pgLimit(limit))
}
