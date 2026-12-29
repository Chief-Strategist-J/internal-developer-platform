/*
ALGORITHM & ARCHITECTURE BLUEPRINT: POSTGRES STRATEGY CATALOG READER (V.3 role 11, DC-75)

1. Purpose: reads the global strategy_catalog reference rows (active only, ordered by sort_order).
2. Invariants: read-only; zero inline comments below this header.
*/
package adapters

import (
	"context"
	"database/sql"
	"encoding/json"
	"internal-developer-platform/src/infra/effect"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/deployment-strategies/internal/contracts"
	"internal-developer-platform/src/features/deployment-strategies/internal/infrastructure/queries"
	infradb "internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/errors"
)

func (a *PostgresRepositoryAdapter) ListCatalog(ctx context.Context) ([]contracts.CatalogEntry, error) {
	out := []contracts.CatalogEntry{}
	err := instrument.ClientSpan(ctx, "db.select deployment_strategies.strategy_catalog", func(ctx context.Context) error {
		if a.db == nil {
			return instrument.FromExternal(errors.NewInternalError("postgres database connection is nil"))
		}
		tx, err := infradb.BeginFeatureTx(ctx, a.db, infradb.FeatureTxScope{Schema: strategiesDBSchema, Role: strategiesDBRole, Platform: true})
		if err != nil {
			return instrument.FromExternal(errors.NewInternalError("failed to begin strategy catalog transaction", err))
		}
		defer func() { _ = tx.Rollback() }()
		rows, err := queryCatalogRows(ctx, tx)
		if err != nil {
			return err
		}
		out = rows
		return instrument.FromExternal(effect.Commit(ctx, tx))
	},
		attribute.String("db.system", "postgresql"),
		attribute.String("db.operation", "SELECT"),
		attribute.String("db.sql.table", "deployment_strategies.strategy_catalog"),
	)
	return out, err
}

func queryCatalogRows(ctx context.Context, tx *sql.Tx) ([]contracts.CatalogEntry, error) {
	rows, err := tx.QueryContext(ctx, queries.QueryListStrategyCatalog)
	if err != nil {
		return nil, instrument.FromExternal(errors.NewInternalError("failed to list strategy catalog", err))
	}
	defer func() { _ = rows.Close() }()
	out := []contracts.CatalogEntry{}
	for rows.Next() {
		e, err := scanCatalogEntry(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, instrument.FromExternal(rows.Err())
}

func scanCatalogEntry(rows *sql.Rows) (contracts.CatalogEntry, error) {
	var e contracts.CatalogEntry
	var plan *string
	var params []byte
	if err := rows.Scan(&e.Key, &e.DisplayName, &e.Description, &plan, &params, &e.SortOrder); err != nil {
		return e, instrument.FromExternal(errors.NewInternalError("failed to scan strategy catalog", err))
	}
	if plan != nil {
		e.PlanStrategyType = *plan
	}
	if err := json.Unmarshal(params, &e.Parameters); err != nil {
		return e, instrument.FromExternal(errors.NewInternalError("corrupt strategy catalog parameters", err))
	}
	return e, nil
}
