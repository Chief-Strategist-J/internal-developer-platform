/*
ALGORITHM & ARCHITECTURE BLUEPRINT: POSTGRESQL NODE CAPACITY LIMIT ADAPTER (V.3 role 11)

 1. Role:
    - CapacityLimitPort over capacity_limits (FORCE row level security). Version 0 inserts, zero CPU deletes, a stale version is 412.
 2. Invariants:
    - Zero inline comments below this header.
*/
package adapters

import (
	"context"
	"database/sql"
	"errors"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/effect"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

type PostgresCapacityLimitAdapter struct {
	db *sql.DB
}

func NewPostgresCapacityLimitAdapter(conn *sql.DB) *PostgresCapacityLimitAdapter {
	return &PostgresCapacityLimitAdapter{db: conn}
}

func (a *PostgresCapacityLimitAdapter) begin(ctx context.Context, tenantID string) (*sql.Tx, error) {
	if tenantID == "" {
		return nil, sharedErrors.NewUnauthorizedError("tenant scope is required")
	}
	tx, err := db.BeginFeatureTx(ctx, a.db, db.FeatureTxScope{Schema: clusterDBSchema, Role: clusterDBRole, TenantID: tenantID})
	if err != nil {
		return nil, sharedErrors.NewDownstreamUnavailableError("capacity limit store is unavailable")
	}
	return tx, nil
}

func (a *PostgresCapacityLimitAdapter) ListCapacityLimits(ctx context.Context, tenantID, clusterID string) ([]contracts.CapacityLimit, error) {
	return instrument.ClientSpanResult(ctx, contracts.SpanCapacityLimitList, func(c context.Context) ([]contracts.CapacityLimit, error) {
		tx, err := a.begin(c, tenantID)
		if err != nil {
			return nil, err
		}
		defer func() { _ = tx.Rollback() }()
		rows, err := tx.QueryContext(c, queries.FLOW_SELECT_CAPACITY_LIMITS, tenantID, clusterID)
		if err != nil {
			return nil, capacityReadError()
		}
		defer func() { _ = rows.Close() }()
		return scanCapacityLimits(rows)
	}, dockerSettingsAttrs(contracts.DBOpSelect, tenantID)...)
}

func scanCapacityLimits(rows *sql.Rows) ([]contracts.CapacityLimit, error) {
	out := []contracts.CapacityLimit{}
	for rows.Next() {
		var l contracts.CapacityLimit
		if err := rows.Scan(&l.NodeName, &l.CPUMillis, &l.Version); err != nil {
			return nil, capacityReadError()
		}
		out = append(out, l)
	}
	if rows.Err() != nil {
		return nil, capacityReadError()
	}
	return out, nil
}

func capacityReadError() error {
	return sharedErrors.NewDownstreamUnavailableError("capacity limits could not be read")
}

func (a *PostgresCapacityLimitAdapter) SetCapacityLimit(ctx context.Context, tenantID, clusterID string, limit contracts.CapacityLimit) (contracts.CapacityLimit, error) {
	return instrument.ClientSpanResult(ctx, contracts.SpanCapacityLimitSave, func(c context.Context) (contracts.CapacityLimit, error) {
		tx, err := a.begin(c, tenantID)
		if err != nil {
			return contracts.CapacityLimit{}, err
		}
		defer func() { _ = tx.Rollback() }()
		saved, err := writeCapacityLimit(c, tx, [3]string{tenantID, clusterID, limit.NodeName}, limit)
		if err != nil {
			return contracts.CapacityLimit{}, err
		}
		if err := effect.Commit(c, tx); err != nil {
			return contracts.CapacityLimit{}, sharedErrors.NewDownstreamUnavailableError("capacity limit could not be written")
		}
		return saved, nil
	}, dockerSettingsAttrs(contracts.DBOpUpsert, tenantID)...)
}

func writeCapacityLimit(ctx context.Context, tx *sql.Tx, key [3]string, limit contracts.CapacityLimit) (contracts.CapacityLimit, error) {
	stale := sharedErrors.NewPreconditionFailedError("capacity limit was modified concurrently")
	if limit.CPUMillis == 0 {
		res, err := tx.ExecContext(ctx, queries.FLOW_DELETE_CAPACITY_LIMIT, key[0], key[1], key[2], limit.Version)
		if err != nil {
			return limit, storeWriteError(err, "capacity limit could not be cleared")
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return limit, stale
		}
		limit.Version = 0
		return limit, nil
	}
	var row *sql.Row
	if limit.Version == 0 {
		row = tx.QueryRowContext(ctx, queries.FLOW_INSERT_CAPACITY_LIMIT, key[0], key[1], key[2], limit.CPUMillis)
	} else {
		row = tx.QueryRowContext(ctx, queries.FLOW_UPDATE_CAPACITY_LIMIT, key[0], key[1], key[2], limit.CPUMillis, limit.Version)
	}
	err := row.Scan(&limit.Version)
	if errors.Is(err, sql.ErrNoRows) {
		return limit, stale
	}
	if err != nil {
		return limit, storeWriteError(err, "capacity limit could not be written")
	}
	return limit, nil
}
