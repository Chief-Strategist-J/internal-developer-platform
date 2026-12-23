/*
ALGORITHM & ARCHITECTURE BLUEPRINT: POSTGRES SETTINGS REPOSITORY (V.3 role 11, DC-72, OB v4.0)

1. Purpose:
   - Persists the per-tenant settings override with version CAS, an append-only history row, and a
     settings_changed outbox event in one transaction under FORCE RLS (db.BeginFeatureTx tenant scope).
2. Invariants:
   - A stale expected version returns 412 (PreconditionFailed), never a silent overwrite.
   - Zero inline comments below this header.
*/

package adapters

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/automated-rollback/internal/contracts"
	"internal-developer-platform/src/features/automated-rollback/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/observability/instrument"
	sharederrors "internal-developer-platform/src/shared/errors"
)

func (a *PostgresRepositoryAdapter) GetSettings(ctx context.Context, tenantID string) (*contracts.TenantSettings, error) {
	var out *contracts.TenantSettings
	err := wrapRepoOp(ctx, "get_settings", "automated_rollback.rollback_settings", tenantID, func(ctx context.Context) error {
		tx, txErr := a.beginTx(ctx, tenantID)
		if txErr != nil {
			return txErr
		}
		defer func() { _ = tx.Rollback() }()
		return instrument.ClientSpan(ctx, "db.select automated_rollback.rollback_settings", func(dctx context.Context) error {
			rec, scanErr := scanSettingsRow(tx.QueryRowContext(dctx, queries.QueryGetTenantSettings, tenantID))
			if scanErr != nil {
				return scanErr
			}
			out = rec
			return tx.Commit()
		}, attribute.String("db.system", "postgresql"), attribute.String("db.operation", "SELECT"))
	})
	return out, err
}

func scanSettingsRow(row *sql.Row) (*contracts.TenantSettings, error) {
	var ts contracts.TenantSettings
	var raw []byte
	err := row.Scan(&ts.TenantID, &raw, &ts.Version, &ts.UpdatedBy, &ts.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, mapPGError(err)
	}
	if uErr := json.Unmarshal(raw, &ts.Overrides); uErr != nil {
		return nil, sharederrors.NewInternalError("corrupt rollback settings payload", uErr)
	}
	return &ts, nil
}

func (a *PostgresRepositoryAdapter) SaveSettings(ctx context.Context, next contracts.TenantSettings, expected int64) (contracts.TenantSettings, error) {
	saved := next
	err := instrument.WrapRole(ctx, instrument.RoleSpanSpec{
		Feature: "automated-rollback", Role: "uow", Op: "save_settings", MinDepth: instrument.D2,
	}, func(ctx context.Context) error {
		tx, err := a.beginTx(ctx, next.TenantID)
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback() }()
		return instrument.ClientSpan(ctx, "db.upsert automated_rollback.rollback_settings", func(dctx context.Context) error {
			if err := writeSettingsTx(dctx, tx, next, expected); err != nil {
				return err
			}
			saved.Version = expected + 1
			return tx.Commit()
		}, attribute.String("db.system", "postgresql"), attribute.String("db.operation", "UPSERT"))
	}, attribute.String("tenant.id", next.TenantID))
	return saved, err
}

func writeSettingsTx(ctx context.Context, tx *sql.Tx, next contracts.TenantSettings, expected int64) error {
	body, err := json.Marshal(next.Overrides)
	if err != nil {
		return sharederrors.NewInternalError("marshal rollback settings failed", err)
	}
	if _, err := tx.ExecContext(ctx, queries.QueryUpsertTenantRef, next.TenantID); err != nil {
		return mapPGError(err)
	}
	if err := upsertSettingsRow(ctx, tx, next, body, expected); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, queries.QueryInsertSettingsHistory, next.TenantID, uuid.NewString(), expected+1, body, next.UpdatedBy, next.UpdatedAt); err != nil {
		return mapPGError(err)
	}
	return appendOutboxTx(ctx, tx, outboxEntry{
		tenantID: next.TenantID, aggregateID: next.TenantID, eventType: string(contracts.LedgerEventSettingsChanged),
		payload: map[string]any{"tenantId": next.TenantID, "version": expected + 1, "updatedBy": next.UpdatedBy, "settings": next.Overrides},
	})
}

func upsertSettingsRow(ctx context.Context, tx *sql.Tx, next contracts.TenantSettings, body []byte, expected int64) error {
	var res sql.Result
	var err error
	if expected == 0 {
		res, err = tx.ExecContext(ctx, queries.QueryInsertTenantSettings, next.TenantID, body, next.UpdatedBy, next.UpdatedAt)
	} else {
		res, err = tx.ExecContext(ctx, queries.QueryUpdateTenantSettingsCAS, body, next.UpdatedBy, next.UpdatedAt, next.TenantID, expected)
	}
	if err != nil {
		return mapPGError(err)
	}
	if rows, _ := res.RowsAffected(); rows == 0 {
		return sharederrors.NewPreconditionFailedError("settings version does not match the current version")
	}
	return nil
}
