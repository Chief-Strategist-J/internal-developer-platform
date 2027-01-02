// Package adapters provides outbound repository adapters for Service Catalog.
//
// Architectural Blueprint:
// - Step 11 Adapter: PostgreSQL reads and writes of the service owner.
// - 100% comment-free function bodies.
package adapters

import (
	"context"
	"database/sql"

	"github.com/lib/pq"

	catalogContracts "internal-developer-platform/src/features/service-catalog/internal/contracts"
	catalogQueries "internal-developer-platform/src/features/service-catalog/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/effect"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/errors"
)

func (a *PostgresServiceCatalogAdapter) inTenant(ctx context.Context, tenantID, name string, fn func(context.Context, *sql.Tx) error) error {
	return instrument.ClientSpan(ctx, name, func(ctx context.Context) error {
		tx, err := db.BeginFeatureTx(ctx, a.db, db.FeatureTxScope{Schema: catalogDBSchema, Role: catalogDBRole, TenantID: tenantID})
		if err != nil {
			return instrument.FromExternal(err)
		}
		defer func() { _ = tx.Rollback() }()
		if err := fn(ctx, tx); err != nil {
			return err
		}
		return instrument.FromExternal(effect.Commit(ctx, tx))
	})
}

func (a *PostgresServiceCatalogAdapter) ListServicesByOwner(ctx context.Context, tenantID string, owners []string) ([]catalogContracts.ServiceDescriptor, error) {
	out := []catalogContracts.ServiceDescriptor{}
	err := a.inTenant(ctx, tenantID, "db.select service_descriptors", func(ctx context.Context, tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, catalogQueries.FlowListServiceDescriptorsByOwner, tenantID, pq.Array(owners))
		if err != nil {
			return instrument.FromExternal(err)
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var svc catalogContracts.ServiceDescriptor
			if err := rows.Scan(&svc.ID, &svc.Name); err != nil {
				return instrument.FromExternal(err)
			}
			out = append(out, svc)
		}
		return instrument.FromExternal(rows.Err())
	})
	return out, err
}

func (a *PostgresServiceCatalogAdapter) ReassignServiceOwner(ctx context.Context, tenantID, serviceID string, from []string, to string) error {
	return a.inTenant(ctx, tenantID, "db.update service_descriptors", func(ctx context.Context, tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, catalogQueries.FlowReassignServiceDescriptorOwner, tenantID, serviceID, to, pq.Array(from))
		if err != nil {
			return instrument.FromExternal(err)
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			return errors.NewConflictError("the service owner changed since it was read")
		}
		return nil
	})
}
