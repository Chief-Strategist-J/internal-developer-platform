/*
ALGORITHM & ARCHITECTURE BLUEPRINT: POSTGRES ROLLBACK REASONS REPOSITORY (V.3 role 11, DC-75)

1. Purpose: lists global plus tenant reasons and inserts tenant reasons idempotently under FORCE RLS.
2. Invariants: tenant scope comes from the verified principal only; zero inline comments below this header.
*/
package adapters

import (
	"context"

	"internal-developer-platform/src/features/automated-rollback/internal/contracts"
	"internal-developer-platform/src/features/automated-rollback/internal/infrastructure/queries"
)

func (a *PostgresRepositoryAdapter) ListReasons(ctx context.Context, tenantID string) ([]contracts.RollbackReason, error) {
	out := []contracts.RollbackReason{}
	err := wrapRepoOp(ctx, "list_reasons", "automated_rollback.rollback_reasons", tenantID, func(ctx context.Context) error {
		tx, txErr := a.beginTx(ctx, tenantID)
		if txErr != nil {
			return txErr
		}
		defer func() { _ = tx.Rollback() }()
		rows, qErr := tx.QueryContext(ctx, queries.QueryListRollbackReasons, tenantID)
		if qErr != nil {
			return mapPGError(qErr)
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var r contracts.RollbackReason
			if sErr := rows.Scan(&r.Code, &r.Label, &r.Category); sErr != nil {
				return mapPGError(sErr)
			}
			out = append(out, r)
		}
		if rErr := rows.Err(); rErr != nil {
			return mapPGError(rErr)
		}
		return tx.Commit()
	})
	return out, err
}

func (a *PostgresRepositoryAdapter) CreateReason(ctx context.Context, tenantID, actorID string, reason contracts.RollbackReason) (bool, error) {
	inserted := false
	err := wrapRepoOp(ctx, "create_reason", "automated_rollback.rollback_tenant_reasons", tenantID, func(ctx context.Context) error {
		tx, txErr := a.beginTx(ctx, tenantID)
		if txErr != nil {
			return txErr
		}
		defer func() { _ = tx.Rollback() }()
		if _, uErr := tx.ExecContext(ctx, queries.QueryUpsertTenantRef, tenantID); uErr != nil {
			return mapPGError(uErr)
		}
		res, eErr := tx.ExecContext(ctx, queries.QueryInsertTenantReason, tenantID, reason.Code, reason.Label, reason.Category, actorID)
		if eErr != nil {
			return mapPGError(eErr)
		}
		n, _ := res.RowsAffected()
		inserted = n > 0
		return tx.Commit()
	})
	return inserted, err
}
