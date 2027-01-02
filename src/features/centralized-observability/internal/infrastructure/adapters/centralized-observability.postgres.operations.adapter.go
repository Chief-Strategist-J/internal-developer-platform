/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY OPERATIONS POSTGRES ADAPTER (V.3 role 11)

 1. Role:
    - Implements ports.OperationsStore in tenant scoped transactions under the feature role.
 2. Invariants:
    - Database text never leaves the adapter. Zero inline comments below this header.
*/
package adapters

import (
	"context"
	"database/sql"
	"time"

	"github.com/lib/pq"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/features/centralized-observability/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/effect"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

const (
	operationsWorkerRole = "svc_centralized_observability_worker"
	platformWorkerRole   = "svc_platform_worker"
)

type OperationsPostgresAdapter struct{ db *sql.DB }

func NewOperationsPostgresAdapter(pool *sql.DB) *OperationsPostgresAdapter {
	return &OperationsPostgresAdapter{db: pool}
}

func (a *OperationsPostgresAdapter) run(ctx context.Context, op string, scope db.FeatureTxScope, fn func(context.Context, *sql.Tx) error) error {
	scope.Schema = contracts.ConnectionSchema
	return instrument.ClientSpan(ctx, contracts.FeatureName+".operations.store."+op, func(ctx context.Context) error {
		tx, err := db.BeginFeatureTx(ctx, a.db, scope)
		if err != nil {
			return sharedErrors.NewDownstreamUnavailableError(contracts.MsgOperationsStore)
		}
		defer func() { _ = tx.Rollback() }()
		if err = fn(ctx, tx); err != nil {
			if _, ok := sharedErrors.AsApplicationError(err); ok {
				return err
			}
			return sharedErrors.NewDownstreamUnavailableError(contracts.MsgOperationsStore)
		}
		if err = effect.Commit(ctx, tx); err != nil {
			return sharedErrors.NewDownstreamUnavailableError(contracts.MsgOperationsStore)
		}
		return nil
	})
}

func (a *OperationsPostgresAdapter) tenant(ctx context.Context, tenantID, op string, fn func(context.Context, *sql.Tx) error) error {
	return a.run(ctx, op, db.FeatureTxScope{Role: contracts.ConnectionRole, TenantID: tenantID}, fn)
}

func scanResources(ctx context.Context, tx *sql.Tx, out *[]contracts.Resource, query string, args ...any) error {
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var r contracts.Resource
		var body, status []byte
		if err := rows.Scan(&r.TenantID, &r.ID, &r.Kind, &body, &status, &r.Version, &r.CreatedAt, &r.UpdatedAt); err != nil {
			return err
		}
		r.Body, r.Status = body, status
		*out = append(*out, r)
	}
	return rows.Err()
}

func (a *OperationsPostgresAdapter) List(ctx context.Context, tenantID string, q contracts.ResourceQuery) ([]contracts.Resource, error) {
	out := []contracts.Resource{}
	err := a.tenant(ctx, tenantID, "list", func(ctx context.Context, tx *sql.Tx) error {
		return scanResources(ctx, tx, &out, queries.ResourceList, tenantID, q.Kind, q.AfterID, q.Limit, q.WithFindings)
	})
	return out, err
}

func (a *OperationsPostgresAdapter) Get(ctx context.Context, tenantID, kind, id string) (contracts.Resource, error) {
	out := []contracts.Resource{}
	err := a.tenant(ctx, tenantID, "get", func(ctx context.Context, tx *sql.Tx) error {
		return scanResources(ctx, tx, &out, queries.ResourceGet, tenantID, kind, id)
	})
	if err == nil && len(out) == 0 {
		err = sharedErrors.NewNotFoundError(contracts.MsgResourceNotFound)
	}
	if err != nil {
		return contracts.Resource{}, err
	}
	return out[0], nil
}

func (a *OperationsPostgresAdapter) Insert(ctx context.Context, res contracts.Resource, runAt *time.Time) error {
	return a.tenant(ctx, res.TenantID, "insert", func(ctx context.Context, tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, queries.ConnectionEnsureTenant, res.TenantID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, queries.ResourceInsert, res.TenantID, res.ID, res.Kind, string(res.Body), string(res.Status), runAt)
		return err
	})
}

func (a *OperationsPostgresAdapter) Known(ctx context.Context, tenantIDs, ids []string) (map[string]bool, error) {
	out := map[string]bool{}
	err := a.run(ctx, "known", db.FeatureTxScope{Role: operationsWorkerRole, Platform: true}, func(ctx context.Context, tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, queries.ResourceKnown, pq.Array(tenantIDs), pq.Array(ids))
		if err != nil {
			return err
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				return err
			}
			out[id] = true
		}
		return rows.Err()
	})
	return out, err
}

func changed(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err == nil && n == 0 {
		return sharedErrors.NewPreconditionFailedError(contracts.MsgResourceStale)
	}
	return err
}

func (a *OperationsPostgresAdapter) Update(ctx context.Context, res contracts.Resource, expected int64) error {
	return a.tenant(ctx, res.TenantID, "update", func(ctx context.Context, tx *sql.Tx) error {
		return changed(tx.ExecContext(ctx, queries.ResourceUpdate, res.TenantID, res.ID, string(res.Body), expected))
	})
}

func (a *OperationsPostgresAdapter) Delete(ctx context.Context, tenantID, kind, id string, expected int64) error {
	return a.tenant(ctx, tenantID, "delete", func(ctx context.Context, tx *sql.Tx) error {
		return changed(tx.ExecContext(ctx, queries.ResourceDelete, tenantID, kind, id, expected))
	})
}

func (a *OperationsPostgresAdapter) SetStatus(ctx context.Context, tenantID, id string, status []byte, done bool) error {
	return a.tenant(ctx, tenantID, "set_status", func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, queries.ResourceSetStatus, tenantID, id, string(status), done)
		return err
	})
}

func (a *OperationsPostgresAdapter) ClaimDue(ctx context.Context, now time.Time, lease time.Duration, limit int) ([]contracts.Resource, error) {
	out := []contracts.Resource{}
	err := a.run(ctx, "claim", db.FeatureTxScope{Role: operationsWorkerRole, Platform: true}, func(ctx context.Context, tx *sql.Tx) error {
		return scanResources(ctx, tx, &out, queries.ResourceClaim, now, int(lease.Seconds()), limit)
	})
	return out, err
}

func (a *OperationsPostgresAdapter) AddResult(ctx context.Context, tenantID, checkID string, r contracts.CheckResult, keepAfter time.Time) error {
	return a.tenant(ctx, tenantID, "add_result", func(ctx context.Context, tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, queries.CheckResultPrune, tenantID, checkID, keepAfter); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, queries.CheckResultInsert, tenantID, checkID, r.ID, r.CheckedAt, r.Success, r.DurationSeconds)
		return err
	})
}

func (a *OperationsPostgresAdapter) Results(ctx context.Context, tenantID, checkID, beforeID string, limit int) ([]contracts.CheckResult, error) {
	out := []contracts.CheckResult{}
	err := a.tenant(ctx, tenantID, "results", func(ctx context.Context, tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, queries.CheckResultList, tenantID, checkID, beforeID, limit)
		if err != nil {
			return err
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var r contracts.CheckResult
			if err := rows.Scan(&r.ID, &r.CheckedAt, &r.Success, &r.DurationSeconds); err != nil {
				return err
			}
			out = append(out, r)
		}
		return rows.Err()
	})
	return out, err
}
