/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL POSTGRES CI, LEDGER, INBOX & OUTBOX (V.3 role 11)

 1. Role:
    - CIStore, OperationStore, ExternalIDStore, InboxStore, EventAppender, and OutboxRelay backed by PostgreSQL.
 2. Invariants:
    - All statements require an active unit of work; outbox writes occur inside the entity mutation transaction. Zero inline comments below this header.
*/
package adapters

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
	"internal-developer-platform/src/features/source-control-integration/internal/infrastructure/queries"
)

func scanBinding(rows *sql.Rows) (contracts.CIBinding, error) {
	var b contracts.CIBinding
	err := rows.Scan(&b.ID, &b.PublicID, &b.TenantID, &b.RepositoryID, &b.CISystem, &b.PipelineRef, &b.Endpoint, &b.CredentialRef, &b.DefaultRef, &b.Version, &b.CreatedAt)
	return b, err
}

func scanRun(rows *sql.Rows) (contracts.CIRun, error) {
	var r contracts.CIRun
	err := rows.Scan(&r.ID, &r.PublicID, &r.TenantID, &r.BindingID, &r.RepositoryID, &r.Ref, &r.CommitSHA, &r.IdempotencyKey, &r.ProviderRunID, &r.URL, &r.State, &r.Version, &r.CreatedAt, &r.UpdatedAt, &r.FinishedAt, (*[]byte)(&r.History))
	return r, err
}

func scanOperation(rows *sql.Rows) (contracts.Operation, error) {
	var o contracts.Operation
	err := rows.Scan(&o.ID, &o.TenantID, &o.Key, &o.IntegrationID, &o.Ordinal, &o.ParamsDigest, &o.State, &o.Branch, &o.CommitSHA, &o.ResultURL, &o.Direct, &o.CreatedAt, &o.UpdatedAt)
	return o, err
}

func scanExternal(rows *sql.Rows) (contracts.ExternalID, error) {
	var e contracts.ExternalID
	err := rows.Scan(&e.ID, &e.TenantID, &e.OwnerKind, &e.OwnerID, &e.System, &e.Kind, &e.ExternalID, &e.CreatedAt)
	return e, err
}

func scanInbox(rows *sql.Rows) (contracts.InboxEntry, error) {
	var e contracts.InboxEntry
	var payloadRaw string
	if err := rows.Scan(&e.ID, &e.TenantID, &e.ConnectionID, &e.RepositoryID, &e.DeliveryID, &e.EventType, &e.Outcome, &payloadRaw, &e.Traceparent, &e.ReceivedAt, &e.ProcessedAt, &e.Attempts, &e.DeadLetteredAt, &e.LastError); err != nil {
		return e, err
	}
	return e, json.Unmarshal([]byte(payloadRaw), &e.Event)
}

func scanOutbox(rows *sql.Rows) (contracts.OutboxEvent, error) {
	var ev contracts.OutboxEvent
	var payloadRaw, headersRaw string
	if err := rows.Scan(&ev.ID, &ev.TenantID, &ev.AggregateType, &ev.AggregateID, &ev.Type, &payloadRaw, &headersRaw, &ev.OccurredAt); err != nil {
		return ev, err
	}
	return ev, errors.Join(json.Unmarshal([]byte(payloadRaw), &ev.Payload), json.Unmarshal([]byte(headersRaw), &ev.Headers))
}

func (a *PostgresAdapter) InsertBinding(ctx context.Context, b contracts.CIBinding) error {
	n, err := pgExec(ctx, "db.insert ci_bindings", queries.FlowInsertBinding,
		b.ID, b.PublicID, b.TenantID, b.RepositoryID, b.CISystem, b.PipelineRef, b.Endpoint, b.CredentialRef, b.DefaultRef, b.Version, b.CreatedAt)
	if err == nil && n == 0 {
		return contracts.ErrNotFound
	}
	return err
}

func (a *PostgresAdapter) GetBinding(ctx context.Context, tenantID, publicID string) (contracts.CIBinding, error) {
	return pgFirst(pgQueryRows(ctx, "db.select ci_bindings", queries.FlowGetBinding, scanBinding, tenantID, publicID))
}

func (a *PostgresAdapter) ListBindings(ctx context.Context, q contracts.ListQuery) ([]contracts.CIBinding, error) {
	return pgQueryRows(ctx, "db.select ci_bindings", queries.FlowListBindings, scanBinding, q.TenantID, q.AfterID, q.ParentID, pgLimit(q.Limit))
}

func (a *PostgresAdapter) CountBindings(ctx context.Context, tenantID, repositoryID string) (int, error) {
	return pgCount(ctx, "db.count ci_bindings", queries.FlowCountBindings, tenantID, repositoryID)
}

func (a *PostgresAdapter) InsertRun(ctx context.Context, r contracts.CIRun) error {
	n, err := pgExec(ctx, "db.insert ci_runs", queries.FlowInsertRun,
		r.ID, r.PublicID, r.TenantID, r.BindingID, r.RepositoryID, r.Ref, r.CommitSHA, r.IdempotencyKey, r.ProviderRunID, r.URL, r.State, r.Version, r.CreatedAt, r.UpdatedAt, r.FinishedAt)
	if err == nil && n == 0 {
		return contracts.ErrNotFound
	}
	return err
}

func (a *PostgresAdapter) GetRun(ctx context.Context, tenantID, publicID string) (contracts.CIRun, error) {
	return pgFirst(pgQueryRows(ctx, "db.select ci_runs", queries.FlowGetRun, scanRun, tenantID, publicID))
}

func (a *PostgresAdapter) LockRun(ctx context.Context, tenantID, publicID string) (contracts.CIRun, error) {
	return pgFirst(pgQueryRows(ctx, "db.lock ci_runs", queries.FlowLockRun, scanRun, tenantID, publicID))
}

func (a *PostgresAdapter) UpdateRun(ctx context.Context, r contracts.CIRun) error {
	n, err := pgExec(ctx, "db.update ci_runs", queries.FlowUpdateRun, r.TenantID, r.PublicID, r.ProviderRunID, r.URL, r.State, r.Version, r.UpdatedAt, r.FinishedAt)
	if err == nil && n == 0 {
		return contracts.ErrVersionConflict
	}
	return err
}

func (a *PostgresAdapter) ListRuns(ctx context.Context, q contracts.ListQuery) ([]contracts.CIRun, error) {
	return pgQueryRows(ctx, "db.select ci_runs", queries.FlowListRuns, scanRun, q.TenantID, q.AfterID, q.ParentID, q.RepositoryID, q.StateFilter, pgLimit(q.Limit))
}

func (a *PostgresAdapter) FindRunByKey(ctx context.Context, tenantID, bindingID, key string) (contracts.CIRun, error) {
	return pgFirst(pgQueryRows(ctx, "db.select ci_runs", queries.FlowFindRunByKey, scanRun, tenantID, bindingID, key))
}

func (a *PostgresAdapter) FindRunByProviderID(ctx context.Context, tenantID, repositoryID, providerRunID string) (contracts.CIRun, error) {
	return pgFirst(pgQueryRows(ctx, "db.select ci_runs", queries.FlowFindRunByProviderID, scanRun, tenantID, repositoryID, providerRunID))
}

func (a *PostgresAdapter) OpenRuns(ctx context.Context, limit int) ([]contracts.RunKey, error) {
	return pgQueryRows(ctx, "db.select ci_runs", queries.FlowOpenRuns, func(r *sql.Rows) (contracts.RunKey, error) {
		var k contracts.RunKey
		return k, r.Scan(&k.TenantID, &k.PublicID)
	}, pgLimit(limit))
}

func (a *PostgresAdapter) ReserveOperation(ctx context.Context, op contracts.Operation) (contracts.Operation, bool, error) {
	rows, err := pgQueryRows(ctx, "db.insert operation_ledger", queries.FlowReserveOperation, scanOperation,
		op.ID, op.TenantID, op.Key, op.IntegrationID, op.Ordinal, op.ParamsDigest, op.State, op.Branch, op.CommitSHA, op.ResultURL, op.Direct, op.CreatedAt, op.UpdatedAt)
	if err != nil {
		return contracts.Operation{}, false, err
	}
	if len(rows) > 0 {
		return rows[0], true, nil
	}
	existing, err := pgFirst(pgQueryRows(ctx, "db.select operation_ledger", queries.FlowGetOperation, scanOperation, op.TenantID, op.Key))
	return existing, false, err
}

func (a *PostgresAdapter) CompleteOperation(ctx context.Context, op contracts.Operation) error {
	_, err := pgExec(ctx, "db.update operation_ledger", queries.FlowCompleteOperation, op.TenantID, op.Key, op.State, op.Branch, op.CommitSHA, op.ResultURL, op.Direct, op.UpdatedAt)
	return err
}

func (a *PostgresAdapter) PutExternalID(ctx context.Context, e contracts.ExternalID) error {
	_, err := pgExec(ctx, "db.insert external_id_map", queries.FlowPutExternalID, e.ID, e.TenantID, e.OwnerKind, e.OwnerID, e.System, e.Kind, e.ExternalID, e.CreatedAt)
	return err
}

func (a *PostgresAdapter) FindExternalOwner(ctx context.Context, tenantID, kind, externalID string) (contracts.ExternalID, error) {
	return pgFirst(pgQueryRows(ctx, "db.select external_id_map", queries.FlowFindExternalOwner, scanExternal, tenantID, kind, externalID))
}

func (a *PostgresAdapter) FindExternalOwnerRelay(ctx context.Context, kind, externalID string) (contracts.ExternalID, error) {
	return pgFirst(pgQueryRows(ctx, "db.select external_id_map", queries.FlowFindExternalOwnerRelay, scanExternal, kind, externalID))
}

func (a *PostgresAdapter) InsertInbox(ctx context.Context, e contracts.InboxEntry) error {
	payloadRaw, pErr := json.Marshal(e.Event)
	if pErr != nil {
		return pErr
	}
	_, err := pgExec(ctx, "db.insert webhook_inbox", queries.FlowInsertInbox, e.ID, e.TenantID, e.ConnectionID, e.RepositoryID, e.DeliveryID, e.EventType, e.Outcome, string(payloadRaw), e.Traceparent, e.ReceivedAt)
	return err
}

func (a *PostgresAdapter) CountInboxSince(ctx context.Context, tenantID, connectionID string, since time.Time) (int, error) {
	return pgCount(ctx, "db.count webhook_inbox", queries.FlowCountInboxSince, tenantID, connectionID, since)
}

func (a *PostgresAdapter) PendingInbox(ctx context.Context, maxAttempts, limit int) ([]contracts.InboxEntry, error) {
	return pgQueryRows(ctx, "db.select webhook_inbox", queries.FlowPendingInbox, scanInbox, maxAttempts, pgLimit(limit))
}

func (a *PostgresAdapter) MarkInboxProcessed(ctx context.Context, tenantID, id string, at time.Time) error {
	_, err := pgExec(ctx, "db.update webhook_inbox", queries.FlowMarkInboxProcessed, tenantID, id, at)
	return err
}

func (a *PostgresAdapter) MarkInboxFailed(ctx context.Context, tenantID, id, lastError string) error {
	_, err := pgExec(ctx, "db.update webhook_inbox", queries.FlowMarkInboxFailed, tenantID, id, lastError)
	return err
}

func (a *PostgresAdapter) PruneInbox(ctx context.Context, before time.Time) error {
	_, err := pgExec(ctx, "db.delete webhook_inbox", queries.FlowPruneInbox, before)
	return err
}

func (a *PostgresAdapter) AppendEvent(ctx context.Context, ev contracts.OutboxEvent) error {
	payloadRaw, pErr := pgMarshalPayload(ev.Payload)
	headersRaw, hErr := pgMarshalHeaders(ev.Headers)
	if err := errors.Join(pErr, hErr); err != nil {
		return err
	}
	_, err := pgExec(ctx, "db.insert source_control_outbox", queries.FlowInsertOutbox,
		ev.ID, ev.TenantID, ev.AggregateType, ev.AggregateID, ev.Type, ev.Headers.SchemaVersion, contracts.VisibilityEvents, payloadRaw, headersRaw, ev.OccurredAt)
	return err
}

func (a *PostgresAdapter) ClaimPending(ctx context.Context, limit int) ([]contracts.OutboxEvent, error) {
	return pgQueryRows(ctx, "db.select source_control_outbox", queries.FlowClaimPendingOutbox, scanOutbox, pgLimit(limit))
}

func (a *PostgresAdapter) MarkPublished(ctx context.Context, tenantID, eventID string) error {
	_, err := pgExec(ctx, "db.update source_control_outbox", queries.FlowMarkOutboxPublished, tenantID, eventID)
	return err
}

func (a *PostgresAdapter) PrunePublished(ctx context.Context, retention time.Duration) error {
	_, err := pgExec(ctx, "db.delete source_control_outbox", queries.FlowPruneOutbox, retention.String())
	return err
}
