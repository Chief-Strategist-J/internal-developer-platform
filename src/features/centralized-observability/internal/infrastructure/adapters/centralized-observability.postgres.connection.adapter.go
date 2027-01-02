/*
ALGORITHM & ARCHITECTURE BLUEPRINT: MONITORING CONNECTION POSTGRES ADAPTER (V.3 role 11)

  - Implements ports.ConnectionRepository in tenant scoped transactions under the feature role.
  - Database text never leaves the adapter.
  - Zero inline comments below this header.
*/
package adapters

import (
	"context"
	"database/sql"
	"errors"

	"github.com/lib/pq"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/features/centralized-observability/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/effect"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

const pgConnectionUniqueViolation = "23505"

type ConnectionPostgresAdapter struct{ db *sql.DB }

func NewConnectionPostgresAdapter(pool *sql.DB) *ConnectionPostgresAdapter {
	return &ConnectionPostgresAdapter{db: pool}
}

func (a *ConnectionPostgresAdapter) tx(ctx context.Context, tenantID, op string, fn func(context.Context, *sql.Tx) error) error {
	return instrument.ClientSpan(ctx, contracts.FeatureName+".connections.store."+op, func(ctx context.Context) error {
		tx, err := db.BeginFeatureTx(ctx, a.db, db.FeatureTxScope{Schema: contracts.ConnectionSchema, Role: contracts.ConnectionRole, TenantID: tenantID})
		if err != nil {
			return sharedErrors.NewDownstreamUnavailableError(contracts.MsgConnectionStore)
		}
		defer func() { _ = tx.Rollback() }()
		if err = fn(ctx, tx); err != nil {
			return connectionStoreError(err)
		}
		if err = effect.Commit(ctx, tx); err != nil {
			return sharedErrors.NewDownstreamUnavailableError(contracts.MsgConnectionStore)
		}
		return nil
	})
}

func connectionStoreError(err error) error {
	if _, ok := sharedErrors.AsApplicationError(err); ok {
		return err
	}
	var pqErr *pq.Error
	if errors.As(err, &pqErr) && pqErr.Code == pgConnectionUniqueViolation {
		return sharedErrors.NewConflictError(contracts.MsgConnectionConflict)
	}
	return sharedErrors.NewDownstreamUnavailableError(contracts.MsgConnectionStore)
}

func (a *ConnectionPostgresAdapter) query(ctx context.Context, tenantID, op, query string, args ...any) ([]contracts.ConnectionRecord, error) {
	out := []contracts.ConnectionRecord{}
	err := a.tx(ctx, tenantID, op, func(ctx context.Context, tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, query, args...)
		if err != nil {
			return err
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var r contracts.ConnectionRecord
			if err := rows.Scan(&r.ID, &r.PublicID, &r.TenantID, &r.Source, &r.BaseURL, &r.SecretRef, &r.Version, &r.UpdatedAt); err != nil {
				return err
			}
			out = append(out, r)
		}
		return rows.Err()
	})
	return out, err
}

func (a *ConnectionPostgresAdapter) List(ctx context.Context, tenantID string) ([]contracts.ConnectionRecord, error) {
	return a.query(ctx, tenantID, "list", queries.ConnectionList, tenantID)
}

func (a *ConnectionPostgresAdapter) Find(ctx context.Context, tenantID, source string) (contracts.ConnectionRecord, bool, error) {
	found, err := a.query(ctx, tenantID, "find", queries.ConnectionFind, tenantID, source)
	if err != nil || len(found) == 0 {
		return contracts.ConnectionRecord{}, false, err
	}
	return found[0], true, nil
}

func (a *ConnectionPostgresAdapter) Insert(ctx context.Context, rec contracts.ConnectionRecord) error {
	return a.tx(ctx, rec.TenantID, "insert", func(ctx context.Context, tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, queries.ConnectionEnsureTenant, rec.TenantID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, queries.ConnectionInsert, rec.ID, rec.PublicID, rec.TenantID, rec.Source, rec.BaseURL, rec.SecretRef)
		return err
	})
}

func (a *ConnectionPostgresAdapter) Update(ctx context.Context, rec contracts.ConnectionRecord) error {
	return a.tx(ctx, rec.TenantID, "update", func(ctx context.Context, tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, queries.ConnectionUpdate, rec.TenantID, rec.Source, rec.BaseURL, rec.SecretRef, rec.Version)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err == nil && n == 0 {
			return sharedErrors.NewPreconditionFailedError(contracts.MsgIfMatchStale)
		}
		return err
	})
}

func (a *ConnectionPostgresAdapter) Delete(ctx context.Context, tenantID, source string, version int64) (string, error) {
	var ref string
	err := a.tx(ctx, tenantID, "delete", func(ctx context.Context, tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx, queries.ConnectionDelete, tenantID, source, version).Scan(&ref)
		if errors.Is(err, sql.ErrNoRows) {
			return sharedErrors.NewPreconditionFailedError(contracts.MsgIfMatchStale)
		}
		return err
	})
	return ref, err
}
