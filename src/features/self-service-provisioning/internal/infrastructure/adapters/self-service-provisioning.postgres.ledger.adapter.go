/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SELF-SERVICE PROVISIONING LEDGER ADAPTERS (V.3 role 11)

 1. Role:
    - Persists INV-01 intent-before-effect records and outcomes in self_service_provisioning.provisioning_intents.
 2. Invariants:
    - Uses RunTracedClient / WithClientSpan (SpanKindClient) and emits structured error logs on DB failures.
    - Zero inline comments below this header.
*/
package adapters

import (
	"context"
	"database/sql"
	"fmt"
	"internal-developer-platform/src/infra/effect"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/self-service-provisioning/internal/contracts"
	"internal-developer-platform/src/features/self-service-provisioning/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/errors"
)

type PostgresProvisioningLedgerAdapter struct {
	db *sql.DB
}

func NewPostgresProvisioningLedgerAdapter(db *sql.DB) *PostgresProvisioningLedgerAdapter {
	return &PostgresProvisioningLedgerAdapter{db: db}
}

func (a *PostgresProvisioningLedgerAdapter) RecordIntent(ctx context.Context, intent contracts.ProvisioningIntent) error {
	return observability.WithClientSpan(ctx, "self_service.ledger.postgres.record_intent", func(ctx context.Context) error {
		if a.db == nil {
			err := errors.NewInternalError("provisioning ledger database connection is nil")
			observability.GetLogger().Error(ctx, "postgres provisioning intent insert failed: nil db", observability.String("error", err.Error()))
			return err
		}
		return a.execInsertIntent(ctx, intent)
	}, attribute.String("db.system", "postgresql"), attribute.String("db.operation", "INSERT"), attribute.String("intent.id", intent.ID))
}

func (a *PostgresProvisioningLedgerAdapter) execInsertIntent(ctx context.Context, it contracts.ProvisioningIntent) error {
	tx, err := beginSSPFeatureTx(ctx, a.db, it.TenantID)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, queries.UpsertProvisioningIntentSQL,
		it.ID, it.PublicID, it.TenantID, it.ResourceKind, it.TargetID, it.Attempt, it.Status, it.OutcomeID, it.ErrorMessage); err != nil {
		observability.GetLogger().Error(ctx, "postgres provisioning intent insert failed",
			observability.String("db.system", "postgresql"),
			observability.String("intent_id", it.ID),
			observability.String("error", err.Error()),
		)
		return fmt.Errorf("failed to record provisioning intent: %w", contracts.WithCause(err, instrument.FromExternal(err)))
	}
	if cErr := effect.Commit(ctx, tx); cErr != nil {
		return contracts.WithCause(cErr, instrument.FromExternal(cErr))
	}
	return nil
}

func (a *PostgresProvisioningLedgerAdapter) RecordOutcome(ctx context.Context, spec contracts.OutcomeRecordSpec) error {
	return observability.WithClientSpan(ctx, "self_service.ledger.postgres.record_outcome", func(ctx context.Context) error {
		if a.db == nil {
			err := errors.NewInternalError("provisioning ledger database connection is nil")
			observability.GetLogger().Error(ctx, "postgres provisioning outcome update failed: nil db", observability.String("error", err.Error()))
			return err
		}
		return a.execUpdateOutcome(ctx, spec)
	}, attribute.String("db.system", "postgresql"), attribute.String("intent.id", spec.IntentID), attribute.Int("intent.attempt", spec.Attempt))
}

func (a *PostgresProvisioningLedgerAdapter) execUpdateOutcome(ctx context.Context, spec contracts.OutcomeRecordSpec) error {
	tx, err := beginSSPFeatureTx(ctx, a.db, "")
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	logger := observability.GetLogger()
	res, err := tx.ExecContext(ctx, queries.UpdateProvisioningOutcomeFencedSQL, spec.IntentID, spec.Attempt, spec.Status, spec.OutcomeID, spec.ErrMsg)
	if err != nil {
		logger.Error(ctx, "postgres provisioning outcome update failed", observability.String("intent_id", spec.IntentID), observability.String("error", err.Error()))
		return fmt.Errorf("failed to record provisioning outcome: %w", contracts.WithCause(err, instrument.FromExternal(err)))
	}
	if rows, _ := res.RowsAffected(); rows == 0 {
		logger.Warn(ctx, "stale attempt rejected on provisioning outcome", observability.String("intent_id", spec.IntentID), observability.Int("attempt", spec.Attempt))
		return errors.NewConflictError("stale attempt fencing conflict on provisioning intent")
	}
	if cErr := effect.Commit(ctx, tx); cErr != nil {
		return contracts.WithCause(cErr, instrument.FromExternal(cErr))
	}
	return nil
}

func (a *PostgresProvisioningLedgerAdapter) ListIntents(ctx context.Context, tenantID string, limit int) ([]contracts.ProvisioningIntent, error) {
	return observability.RunTracedClient(ctx, "self_service.ledger.postgres.list_intents", func(ctx context.Context) ([]contracts.ProvisioningIntent, error) {
		if a.db == nil {
			return nil, errors.NewInternalError("provisioning ledger database connection is nil")
		}
		if limit <= 0 {
			limit = 50
		}
		return a.queryIntentRows(ctx, tenantID, limit)
	}, attribute.String("db.system", "postgresql"), attribute.String("db.operation", "SELECT"))
}

func (a *PostgresProvisioningLedgerAdapter) queryIntentRows(ctx context.Context, tenantID string, limit int) ([]contracts.ProvisioningIntent, error) {
	tx, err := beginSSPFeatureTx(ctx, a.db, tenantID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	rows, err := tx.QueryContext(ctx, queries.ListProvisioningIntentsByTenantSQL, tenantID, limit)
	if err != nil {
		observability.GetLogger().Error(ctx, "postgres provisioning intents query failed", observability.String("error", err.Error()))
		return nil, contracts.WithCause(err, instrument.FromExternal(err))
	}
	defer rows.Close()
	items := make([]contracts.ProvisioningIntent, 0)
	for rows.Next() {
		var it contracts.ProvisioningIntent
		if scanErr := rows.Scan(&it.ID, &it.PublicID, &it.TenantID, &it.ResourceKind, &it.TargetID, &it.Attempt, &it.Status, &it.OutcomeID, &it.ErrorMessage); scanErr != nil {
			return nil, contracts.WithCause(scanErr, instrument.FromExternal(scanErr))
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, contracts.WithCause(err, instrument.FromExternal(err))
	}
	if cErr := effect.Commit(ctx, tx); cErr != nil {
		return nil, contracts.WithCause(cErr, instrument.FromExternal(cErr))
	}
	return items, nil
}
