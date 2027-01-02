/*
ALGORITHM & ARCHITECTURE BLUEPRINT: TEMPLATE OWNERSHIP ADAPTER

  - Lists and hands over owned records inside the tenant's row-level security scope.
*/
package adapters

import (
	"context"
	"database/sql"

	"github.com/lib/pq"

	"internal-developer-platform/src/features/service-templates/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/types"
)

func (a *PostgresTemplateRepositoryAdapter) ListOwned(ctx context.Context, tenantID string, owners []string) ([]types.OwnedRecord, error) {
	out := []types.OwnedRecord{}
	err := instrument.ClientSpan(ctx, "db.select service_templates.service_templates", func(ctx context.Context) error {
		return a.withTenantTx(ctx, tenantID, func(tx *sql.Tx) error {
			rows, err := tx.QueryContext(ctx, queries.ListOwnedTemplate, tenantID, pq.Array(owners))
			if err != nil {
				return instrument.FromExternal(err)
			}
			defer func() { _ = rows.Close() }()
			for rows.Next() {
				var rec types.OwnedRecord
				if err := rows.Scan(&rec.ID, &rec.Name); err != nil {
					return instrument.FromExternal(err)
				}
				out = append(out, rec)
			}
			return instrument.FromExternal(rows.Err())
		})
	})
	return out, err
}

func (a *PostgresTemplateRepositoryAdapter) ReassignOwner(ctx context.Context, tenantID, id string, from []string, to string) error {
	return instrument.ClientSpan(ctx, "db.update service_templates.service_templates", func(ctx context.Context) error {
		return a.withTenantTx(ctx, tenantID, func(tx *sql.Tx) error {
			res, err := tx.ExecContext(ctx, queries.ReassignTemplateOwner, tenantID, id, to, pq.Array(from))
			if err != nil {
				return instrument.FromExternal(err)
			}
			if n, err := res.RowsAffected(); err != nil || n == 0 {
				return sharedErrors.NewConflictError("the owner changed since it was read")
			}
			return nil
		})
	})
}
