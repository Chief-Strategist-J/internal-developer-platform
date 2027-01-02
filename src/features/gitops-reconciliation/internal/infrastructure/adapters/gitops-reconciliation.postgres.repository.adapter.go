/*
ALGORITHM & ARCHITECTURE BLUEPRINT: GITOPS POSTGRES REPOSITORY ADAPTER

1. Database Adapter:
  - Implements GitOpsStorePort against PostgreSQL with connection pool safety.
  - Enforces Tier-4 infrastructure spans for all operations.
  - Zero inline comments inside method bodies.
*/
package adapters

import (
	"context"
	"database/sql"
	"internal-developer-platform/src/infra/effect"
	"time"

	"internal-developer-platform/src/features/gitops-reconciliation/internal/contracts"
	"internal-developer-platform/src/features/gitops-reconciliation/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/errors"
)

type PostgresGitOpsRepositoryAdapter struct {
	db *sql.DB
}

func NewPostgresGitOpsRepositoryAdapter(db *sql.DB) *PostgresGitOpsRepositoryAdapter {
	return &PostgresGitOpsRepositoryAdapter{db: db}
}

func (a *PostgresGitOpsRepositoryAdapter) Save(ctx context.Context, record contracts.ReconciliationRecord) error {
	return observability.WithClientSpan(ctx, "postgres.gitops.save", func(ctx context.Context) error {
		tx, err := beginGitOpsTx(ctx, a.db, record.TenantID, false)
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback() }()
		if _, err := tx.ExecContext(ctx, queries.FLOW_INSERT_RECONCILIATION,
			record.ID, record.TenantID, record.ServiceID, record.AppName, record.TargetRevision, record.CurrentRevision,
			string(record.SyncPhase), string(record.HealthStatus), record.IdempotencyKey, record.Version, record.CreatedAt, record.UpdatedAt,
		); err != nil {
			return contracts.WithCause(errors.NewConflictError(err.Error()), instrument.FromExternal(err))
		}
		return effect.Commit(ctx, tx)
	})
}

func scanReconciliation(scanner interface{ Scan(...any) error }) (contracts.ReconciliationRecord, error) {
	var rec contracts.ReconciliationRecord
	var phase, health string
	err := scanner.Scan(
		&rec.ID, &rec.TenantID, &rec.ServiceID, &rec.AppName, &rec.TargetRevision, &rec.CurrentRevision,
		&phase, &health, &rec.IdempotencyKey, &rec.Version, &rec.CreatedAt, &rec.UpdatedAt,
	)
	rec.SyncPhase = contracts.SyncPhase(phase)
	rec.HealthStatus = contracts.HealthStatus(health)
	return rec, err
}

func (a *PostgresGitOpsRepositoryAdapter) GetByID(ctx context.Context, tenantID string, id string) (*contracts.ReconciliationRecord, error) {
	return observability.RunTracedClient(ctx, "postgres.gitops.get_by_id", func(ctx context.Context) (*contracts.ReconciliationRecord, error) {
		tx, err := beginGitOpsTx(ctx, a.db, tenantID, false)
		if err != nil {
			return nil, err
		}
		defer func() { _ = tx.Rollback() }()
		rec, err := scanReconciliation(tx.QueryRowContext(ctx, queries.FLOW_SELECT_RECONCILIATION_BY_ID, tenantID, id))
		if err == sql.ErrNoRows {
			return nil, errors.NewNotFoundError("reconciliation record not found")
		}
		if err != nil {
			return nil, err
		}
		return &rec, effect.Commit(ctx, tx)
	})
}

func (a *PostgresGitOpsRepositoryAdapter) GetByIdempotencyKey(ctx context.Context, tenantID string, key string) (*contracts.ReconciliationRecord, error) {
	return observability.RunTracedClient(ctx, "postgres.gitops.get_by_idempotency_key", func(ctx context.Context) (*contracts.ReconciliationRecord, error) {
		tx, err := beginGitOpsTx(ctx, a.db, tenantID, false)
		if err != nil {
			return nil, err
		}
		defer func() { _ = tx.Rollback() }()
		rec, err := scanReconciliation(tx.QueryRowContext(ctx, queries.FLOW_SELECT_RECONCILIATION_BY_IDEMPOTENCY, tenantID, key))
		if err == sql.ErrNoRows {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		return &rec, effect.Commit(ctx, tx)
	})
}

func (a *PostgresGitOpsRepositoryAdapter) GetLatestSyncedRecord(ctx context.Context, tenantID string, serviceID string) (*contracts.ReconciliationRecord, error) {
	return observability.RunTracedClient(ctx, "postgres.gitops.get_latest_synced", func(ctx context.Context) (*contracts.ReconciliationRecord, error) {
		tx, err := beginGitOpsTx(ctx, a.db, tenantID, false)
		if err != nil {
			return nil, err
		}
		defer func() { _ = tx.Rollback() }()
		rec, err := scanReconciliation(tx.QueryRowContext(ctx, queries.FLOW_SELECT_LATEST_SYNCED, tenantID, serviceID))
		if err == sql.ErrNoRows {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		return &rec, effect.Commit(ctx, tx)
	})
}

func (a *PostgresGitOpsRepositoryAdapter) List(ctx context.Context, filter contracts.FilterCriteria) ([]contracts.ReconciliationRecord, error) {
	return observability.RunTracedClient(ctx, "postgres.gitops.list", func(ctx context.Context) ([]contracts.ReconciliationRecord, error) {
		limit := filter.Limit
		if limit <= 0 || limit > 100 {
			limit = 20
		}
		tx, err := beginGitOpsTx(ctx, a.db, filter.TenantID, false)
		if err != nil {
			return nil, err
		}
		defer func() { _ = tx.Rollback() }()
		rows, err := tx.QueryContext(ctx, queries.FLOW_LIST_RECONCILIATIONS, filter.TenantID, filter.ServiceID, string(filter.SyncPhase), filter.LastID, limit+1, filter.Offset)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		out, err := collectReconciliations(rows)
		if err != nil {
			return nil, err
		}
		return out, effect.Commit(ctx, tx)
	})
}

func collectReconciliations(rows *sql.Rows) ([]contracts.ReconciliationRecord, error) {
	records := make([]contracts.ReconciliationRecord, 0)
	for rows.Next() {
		rec, err := scanReconciliation(rows)
		if err != nil {
			return nil, err
		}
		records = append(records, rec)
	}
	return records, rows.Err()
}

func (a *PostgresGitOpsRepositoryAdapter) Update(ctx context.Context, record contracts.ReconciliationRecord) error {
	return observability.WithClientSpan(ctx, "postgres.gitops.update", func(ctx context.Context) error {
		tx, err := beginGitOpsTx(ctx, a.db, record.TenantID, false)
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback() }()
		res, err := tx.ExecContext(ctx, queries.FLOW_UPDATE_RECONCILIATION,
			record.CurrentRevision, string(record.SyncPhase), string(record.HealthStatus),
			time.Now().UTC(), record.TenantID, record.ID, record.Version,
		)
		if err != nil {
			return err
		}
		affected, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if affected == 0 {
			return errors.NewConflictError("optimistic concurrency conflict on update")
		}
		return effect.Commit(ctx, tx)
	})
}

func (a *PostgresGitOpsRepositoryAdapter) UpdateWithOutbox(
	ctx context.Context, record contracts.ReconciliationRecord, event contracts.OutboxEvent,
) error {
	return observability.WithClientSpan(ctx, "postgres.gitops.update_with_outbox", func(ctx context.Context) error {
		tx, err := beginGitOpsTx(ctx, a.db, record.TenantID, false)
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback() }()
		if err := execGitOpsUpdateTx(ctx, tx, record); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, queries.FLOW_INSERT_OUTBOX_EVENT,
			event.ID, event.TenantID, event.AggregateID, string(event.EventType), event.AppName, event.Revision, event.OccurredAt,
		); err != nil {
			return err
		}
		return effect.Commit(ctx, tx)
	})
}

func execGitOpsUpdateTx(ctx context.Context, tx *sql.Tx, record contracts.ReconciliationRecord) error {
	return observability.WithClientSpan(ctx, "postgres.gitops.update", func(ctx context.Context) error {
		res, err := tx.ExecContext(ctx, queries.FLOW_UPDATE_RECONCILIATION,
			record.CurrentRevision, string(record.SyncPhase), string(record.HealthStatus),
			time.Now().UTC(), record.TenantID, record.ID, record.Version,
		)
		if err != nil {
			return err
		}
		affected, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if affected == 0 {
			return errors.NewConflictError("optimistic concurrency conflict on update")
		}
		return nil
	})
}

func (a *PostgresGitOpsRepositoryAdapter) SaveWebhookInboxWithOutbox(
	ctx context.Context, rec contracts.WebhookInboxRecord, ev contracts.OutboxEvent,
) error {
	return observability.WithClientSpan(ctx, "postgres.gitops.save_webhook_inbox_with_outbox", func(ctx context.Context) error {
		tx, err := beginGitOpsTx(ctx, a.db, rec.TenantID, false)
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback() }()
		if err := execWebhookInboxUpsertTx(ctx, tx, rec); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, queries.FLOW_INSERT_OUTBOX_EVENT,
			ev.ID, ev.TenantID, ev.AggregateID, string(ev.EventType), ev.AppName, ev.Revision, ev.OccurredAt,
		); err != nil {
			return err
		}
		return effect.Commit(ctx, tx)
	})
}

func execWebhookInboxUpsertTx(ctx context.Context, tx *sql.Tx, rec contracts.WebhookInboxRecord) error {
	res, err := tx.ExecContext(ctx, queries.FLOW_UPSERT_WEBHOOK_INBOX,
		rec.TenantID, rec.ID, rec.DeliveryKey, rec.RepositoryURL, rec.Branch, rec.CommitSHA, rec.Body, rec.ReceivedAt, rec.ExpiresAt,
	)
	if err != nil {
		return err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return errors.NewConflictError("webhook delivery already processed (replay rejected)")
	}
	return nil
}

func (a *PostgresGitOpsRepositoryAdapter) FetchPendingWebhooks(ctx context.Context, maxAttempts, limit int) ([]contracts.WebhookInboxRecord, error) {
	return observability.RunTracedClient(ctx, "postgres.gitops.fetch_pending_webhooks", func(ctx context.Context) ([]contracts.WebhookInboxRecord, error) {
		if limit <= 0 {
			limit = 50
		}
		tx, err := beginGitOpsTx(ctx, a.db, "", true)
		if err != nil {
			return nil, err
		}
		defer func() { _ = tx.Rollback() }()
		rows, err := tx.QueryContext(ctx, queries.FLOW_FETCH_PENDING_WEBHOOKS, limit, maxAttempts)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		items, err := collectWebhookInbox(rows)
		if err != nil {
			return nil, err
		}
		return items, effect.Commit(ctx, tx)
	})
}

func collectWebhookInbox(rows *sql.Rows) ([]contracts.WebhookInboxRecord, error) {
	items := make([]contracts.WebhookInboxRecord, 0)
	for rows.Next() {
		var r contracts.WebhookInboxRecord
		if err := rows.Scan(&r.TenantID, &r.ID, &r.DeliveryKey, &r.RepositoryURL, &r.Branch, &r.CommitSHA, &r.Body, &r.ReceivedAt, &r.ProcessedAt, &r.Attempts, &r.ExpiresAt); err != nil {
			return nil, err
		}
		items = append(items, r)
	}
	return items, rows.Err()
}

func (a *PostgresGitOpsRepositoryAdapter) MarkWebhookProcessed(ctx context.Context, tenantID, id string) error {
	return a.updateWebhookStatus(ctx, "postgres.gitops.mark_webhook_processed", queries.FLOW_MARK_WEBHOOK_PROCESSED, tenantID, id)
}

func (a *PostgresGitOpsRepositoryAdapter) MarkWebhookFailed(ctx context.Context, tenantID, id string) error {
	return a.updateWebhookStatus(ctx, "postgres.gitops.mark_webhook_failed", queries.FLOW_MARK_WEBHOOK_FAILED, tenantID, id)
}

func (a *PostgresGitOpsRepositoryAdapter) updateWebhookStatus(ctx context.Context, spanName, query, tenantID, id string) error {
	return observability.WithClientSpan(ctx, spanName, func(ctx context.Context) error {
		tx, err := beginGitOpsTx(ctx, a.db, tenantID, false)
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback() }()
		if _, err := tx.ExecContext(ctx, query, tenantID, id); err != nil {
			return err
		}
		return effect.Commit(ctx, tx)
	})
}
