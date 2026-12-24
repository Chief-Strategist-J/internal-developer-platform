/*
ALGORITHM & ARCHITECTURE BLUEPRINT: POSTGRES ROLLBACK REASONS REPOSITORY (V.3 role 11, DC-75)

1. Purpose: lists global plus tenant reasons and inserts tenant reasons idempotently under FORCE RLS.
2. Invariants: tenant scope comes from the verified principal only; zero inline comments below this header.
*/
package adapters

import (
	"context"
	"internal-developer-platform/src/infra/effect"

	"internal-developer-platform/src/features/automated-rollback/internal/contracts"
	"internal-developer-platform/src/features/automated-rollback/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/observability/instrument"
)

func (a *PostgresRepositoryAdapter) ListReasons(ctx context.Context, tenantID string) ([]contracts.RollbackReason, error) {
	out := []contracts.RollbackReason{}
	err := wrapRepoOp(ctx, "list_reasons", "automated_rollback.rollback_reasons", tenantID, func(ctx context.Context) error {
		tx, txErr := a.beginTx(ctx, tenantID)
		if txErr != nil {
			return txErr
		}
		defer func() { _ = tx.Rollback() }()
		return instrument.ClientSpan(ctx, "db.select automated_rollback.rollback_reasons", func(dctx context.Context) error {
			rows, qErr := tx.QueryContext(dctx, queries.QueryListRollbackReasons, tenantID)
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
			return mapPGError(effect.Commit(dctx, tx))
		}, dbAttrs("SELECT", queries.QueryListRollbackReasons)...)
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
		if uErr := upsertTenantRef(ctx, tx, tenantID); uErr != nil {
			return uErr
		}
		return instrument.ClientSpan(ctx, "db.insert automated_rollback.rollback_tenant_reasons", func(dctx context.Context) error {
			res, eErr := tx.ExecContext(dctx, queries.QueryInsertTenantReason, tenantID, reason.Code, reason.Label, reason.Category, actorID)
			if eErr != nil {
				return mapPGError(eErr)
			}
			n, nErr := affectedRows(res)
			if nErr != nil {
				return nErr
			}
			inserted = n > 0
			return mapPGError(effect.Commit(dctx, tx))
		}, dbAttrs("INSERT", queries.QueryInsertTenantReason)...)
	})
	return inserted, err
}
