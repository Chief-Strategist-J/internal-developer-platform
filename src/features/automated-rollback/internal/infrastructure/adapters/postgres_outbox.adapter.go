/*
ALGORITHM & ARCHITECTURE BLUEPRINT: POSTGRES OUTBOX RELAY STORE (V.3 role 11, D-03, OB v4.0)

1. Purpose:
   - Reads unpublished automated_rollback.outbox rows in occurrence order, marks them published only after
     the publisher succeeded, and parks poison events after max attempts.
2. Invariants:
   - The relay is a system job: statements run in explicit platform scope (db.FeatureTxScope.Platform), never with an empty tenant.
   - Only a bounded error kind is stored, never a raw error message.
   - Zero inline comments below this header.
*/

package adapters

import (
	"context"
	"database/sql"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/automated-rollback/internal/contracts"
	"internal-developer-platform/src/features/automated-rollback/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/observability/instrument"
)

func (a *PostgresRepositoryAdapter) beginPlatformTx(ctx context.Context) (*sql.Tx, error) {
	tx, err := db.BeginFeatureTx(ctx, a.db, db.FeatureTxScope{Schema: "automated_rollback", Role: "svc_automated_rollback", Platform: true})
	if err != nil {
		return nil, instrument.FromExternal(err)
	}
	return tx, nil
}

func (a *PostgresRepositoryAdapter) FetchUnpublishedOutbox(ctx context.Context, limit int) ([]contracts.OutboxRecord, error) {
	var out []contracts.OutboxRecord
	err := wrapRepoOp(ctx, "fetch_outbox", "automated_rollback.outbox", "platform", func(ctx context.Context) error {
		tx, err := a.beginPlatformTx(ctx)
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback() }()
		return instrument.ClientSpan(ctx, "db.select automated_rollback.outbox", func(dctx context.Context) error {
			rows, qErr := tx.QueryContext(dctx, queries.QueryFetchUnpublishedOutbox, limit)
			if qErr != nil {
				return mapPGError(qErr)
			}
			defer func() { _ = rows.Close() }()
			if out, err = collectOutboxRows(rows); err != nil {
				return err
			}
			return tx.Commit()
		}, attribute.String("db.system", "postgresql"), attribute.String("db.operation", "SELECT"))
	})
	return out, err
}

func collectOutboxRows(rows *sql.Rows) ([]contracts.OutboxRecord, error) {
	list := make([]contracts.OutboxRecord, 0)
	for rows.Next() {
		var r contracts.OutboxRecord
		if err := rows.Scan(&r.ID, &r.TenantID, &r.AggregateID, &r.EventType, &r.Payload, &r.OccurredAt, &r.Attempts); err != nil {
			return nil, mapPGError(err)
		}
		list = append(list, r)
	}
	return list, mapPGError(rows.Err())
}

func (a *PostgresRepositoryAdapter) MarkOutboxPublished(ctx context.Context, rec contracts.OutboxRecord) error {
	return wrapRepoOp(ctx, "mark_outbox_published", "automated_rollback.outbox", "platform", func(ctx context.Context) error {
		tx, err := a.beginPlatformTx(ctx)
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback() }()
		return instrument.ClientSpan(ctx, "db.update automated_rollback.outbox", func(dctx context.Context) error {
			if _, err := tx.ExecContext(dctx, queries.QueryMarkOutboxPublished, rec.TenantID, rec.ID); err != nil {
				return mapPGError(err)
			}
			return tx.Commit()
		}, attribute.String("db.system", "postgresql"), attribute.String("db.operation", "UPDATE"))
	})
}

func (a *PostgresRepositoryAdapter) RecordOutboxFailure(ctx context.Context, rec contracts.OutboxRecord, maxAttempts int, errKind string) (bool, error) {
	var parked bool
	err := wrapRepoOp(ctx, "record_outbox_failure", "automated_rollback.outbox", "platform", func(ctx context.Context) error {
		tx, err := a.beginPlatformTx(ctx)
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback() }()
		return instrument.ClientSpan(ctx, "db.update automated_rollback.outbox", func(dctx context.Context) error {
			if err := tx.QueryRowContext(dctx, queries.QueryRecordOutboxFailure, rec.TenantID, rec.ID, errKind, maxAttempts).Scan(&parked); err != nil {
				return mapPGError(err)
			}
			return tx.Commit()
		}, attribute.String("db.system", "postgresql"), attribute.String("db.operation", "UPDATE"))
	})
	return parked, err
}
