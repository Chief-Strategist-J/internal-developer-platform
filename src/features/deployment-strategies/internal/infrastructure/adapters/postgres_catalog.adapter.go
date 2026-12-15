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

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/deployment-strategies/internal/contracts"
	"internal-developer-platform/src/features/deployment-strategies/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/shared/errors"
)

func (a *PostgresRepositoryAdapter) ListCatalog(ctx context.Context) ([]contracts.CatalogEntry, error) {
	out := []contracts.CatalogEntry{}
	err := observability.WithClientSpan(ctx, "deployment_strategies.postgres.list_catalog", func(ctx context.Context) error {
		if a.db == nil {
			return errors.NewInternalError("postgres database connection is nil")
		}
		rows, err := a.db.QueryContext(ctx, queries.QueryListStrategyCatalog)
		if err != nil {
			return errors.NewInternalError("failed to list strategy catalog", err)
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			e, err := scanCatalogEntry(rows)
			if err != nil {
				return err
			}
			out = append(out, e)
		}
		return rows.Err()
	},
		attribute.String("db.system", "postgresql"),
		attribute.String("db.operation", "SELECT"),
		attribute.String("db.sql.table", "deployment_strategies.strategy_catalog"),
	)
	return out, err
}

func scanCatalogEntry(rows *sql.Rows) (contracts.CatalogEntry, error) {
	var e contracts.CatalogEntry
	var plan *string
	var params []byte
	if err := rows.Scan(&e.Key, &e.DisplayName, &e.Description, &plan, &params, &e.SortOrder); err != nil {
		return e, errors.NewInternalError("failed to scan strategy catalog", err)
	}
	if plan != nil {
		e.PlanStrategyType = *plan
	}
	if err := json.Unmarshal(params, &e.Parameters); err != nil {
		return e, errors.NewInternalError("corrupt strategy catalog parameters", err)
	}
	return e, nil
}
