// Package adapters provides the concrete PostgreSQL outbox adapter for GitOps Reconciliation.
package adapters

import (
	"context"
	"database/sql"
	"internal-developer-platform/src/infra/effect"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/gitops-reconciliation/internal/contracts"
	"internal-developer-platform/src/features/gitops-reconciliation/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/shared/errors"
)

const (
	gitopsDBSchema = "gitops_reconciliation"
	gitopsDBRole   = "svc_gitops_reconciliation"
)

type PostgresOutboxAdapter struct {
	db *sql.DB
}

func NewPostgresOutboxAdapter(db *sql.DB) *PostgresOutboxAdapter {
	return &PostgresOutboxAdapter{db: db}
}

func beginGitOpsTx(ctx context.Context, pool *sql.DB, tenantID string, platform bool) (*sql.Tx, error) {
	return db.BeginFeatureTx(ctx, pool, db.FeatureTxScope{Schema: gitopsDBSchema, Role: gitopsDBRole, TenantID: tenantID, Platform: platform})
}

func (a *PostgresOutboxAdapter) Enqueue(ctx context.Context, event contracts.OutboxEvent) error {
	return observability.WithClientSpan(ctx, "gitops.outbox.postgres.enqueue", func(ctx context.Context) error {
		return a.execEnqueue(ctx, event)
	},
		attribute.String("db.system", "postgresql"),
		attribute.String("db.operation", "INSERT"),
		attribute.String("db.sql.table", "gitops_outbox_events"),
		attribute.String("outbox.event_type", string(event.EventType)),
		attribute.String("aggregate.id", event.AggregateID),
	)
}

func (a *PostgresOutboxAdapter) execEnqueue(ctx context.Context, event contracts.OutboxEvent) error {
	logger := observability.GetLogger()
	if a.db == nil {
		err := errors.NewInternalError("outbox database connection is nil")
		logger.Error(ctx, "postgres outbox enqueue failed: nil db connection", observability.String("error", err.Error()))
		return err
	}
	tx, err := beginGitOpsTx(ctx, a.db, event.TenantID, false)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	_, err = tx.ExecContext(ctx, queries.FLOW_INSERT_OUTBOX_EVENT,
		event.ID, event.TenantID, event.AggregateID, string(event.EventType), event.AppName, event.Revision, event.OccurredAt,
	)
	if err != nil {
		logger.Error(ctx, "postgres outbox enqueue query failed", observability.String("db.system", "postgresql"), observability.String("db.operation", "INSERT"), observability.String("error", err.Error()))
		return err
	}
	return effect.Commit(ctx, tx)
}

func (a *PostgresOutboxAdapter) FetchUnpublished(ctx context.Context, limit int) ([]contracts.OutboxEvent, error) {
	return observability.RunTracedClient(ctx, "gitops.outbox.postgres.fetch_unpublished", func(ctx context.Context) ([]contracts.OutboxEvent, error) {
		return a.queryUnpublished(ctx, limit)
	},
		attribute.String("db.system", "postgresql"),
		attribute.String("db.operation", "SELECT"),
		attribute.String("db.sql.table", "gitops_outbox_events"),
		attribute.Int("db.limit", limit),
	)
}

func (a *PostgresOutboxAdapter) queryUnpublished(ctx context.Context, limit int) ([]contracts.OutboxEvent, error) {
	logger := observability.GetLogger()
	if a.db == nil {
		err := errors.NewInternalError("outbox database connection is nil")
		logger.Error(ctx, "postgres outbox fetch failed: nil db connection", observability.String("error", err.Error()))
		return nil, err
	}
	if limit <= 0 {
		limit = 50
	}
	tx, err := beginGitOpsTx(ctx, a.db, "", true)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	rows, err := tx.QueryContext(ctx, queries.FLOW_FETCH_UNPUBLISHED_OUTBOX_EVENTS, limit)
	if err != nil {
		logger.Error(ctx, "postgres outbox fetch query failed", observability.String("db.system", "postgresql"), observability.String("db.operation", "SELECT"), observability.String("error", err.Error()))
		return nil, err
	}
	defer rows.Close()
	events, scanErr := scanOutboxRows(ctx, rows, logger)
	if scanErr == nil {
		observability.CurrentSpan(ctx).SetAttributes(attribute.Int("db.rows_returned", len(events)))
		return events, effect.Commit(ctx, tx)
	}
	return events, scanErr
}

func scanOutboxRows(ctx context.Context, rows *sql.Rows, logger *observability.Logger) ([]contracts.OutboxEvent, error) {
	events := make([]contracts.OutboxEvent, 0)
	for rows.Next() {
		var ev contracts.OutboxEvent
		var evType string
		var traceparent sql.NullString
		if err := rows.Scan(&ev.ID, &ev.TenantID, &ev.AggregateID, &evType, &ev.AppName, &ev.Revision, &ev.OccurredAt, &traceparent); err != nil {
			logger.Error(ctx, "postgres outbox row scan failed", observability.String("db.system", "postgresql"), observability.String("error", err.Error()))
			return nil, err
		}
		ev.EventType = contracts.OutboxEventType(evType)
		ev.Traceparent = traceparent.String
		events = append(events, ev)
	}
	if err := rows.Err(); err != nil {
		logger.Error(ctx, "postgres outbox rows iteration failed", observability.String("db.system", "postgresql"), observability.String("error", err.Error()))
		return nil, err
	}
	return events, nil
}

func (a *PostgresOutboxAdapter) MarkPublished(ctx context.Context, eventID string) error {
	return observability.WithClientSpan(ctx, "gitops.outbox.postgres.mark_published", func(ctx context.Context) error {
		return a.execMarkPublished(ctx, eventID)
	},
		attribute.String("db.system", "postgresql"),
		attribute.String("db.operation", "UPDATE"),
		attribute.String("db.sql.table", "gitops_outbox_events"),
		attribute.String("outbox.event_id", eventID),
	)
}

func (a *PostgresOutboxAdapter) execMarkPublished(ctx context.Context, eventID string) error {
	logger := observability.GetLogger()
	if a.db == nil {
		err := errors.NewInternalError("outbox database connection is nil")
		logger.Error(ctx, "postgres outbox mark_published failed: nil db connection", observability.String("error", err.Error()))
		return err
	}
	tx, err := beginGitOpsTx(ctx, a.db, "", true)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, queries.FLOW_MARK_OUTBOX_EVENT_PUBLISHED, eventID); err != nil {
		logger.Error(ctx, "postgres outbox mark_published query failed", observability.String("outbox.event_id", eventID), observability.String("error", err.Error()))
		return err
	}
	return effect.Commit(ctx, tx)
}
