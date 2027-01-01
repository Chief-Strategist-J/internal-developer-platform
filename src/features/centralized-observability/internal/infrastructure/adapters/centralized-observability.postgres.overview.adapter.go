/*
ALGORITHM & ARCHITECTURE BLUEPRINT: RELIABILITY OVERVIEW POSTGRES ADAPTER (V.3 role 11)

 1. Role:
    - Saved view storage and the service rollup in tenant scoped transactions.
 2. Invariants:
    - A zero row update or delete is a stale version. Zero inline comments below this header.
*/
package adapters

import (
	"context"
	"database/sql"
	"time"

	"github.com/lib/pq"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/features/centralized-observability/internal/infrastructure/queries"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func scanViews(ctx context.Context, tx *sql.Tx, out *[]contracts.SavedView, query string, args ...any) error {
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var v contracts.SavedView
		if err := rows.Scan(&v.ID, &v.OwnerID, &v.Name, &v.Scope, &v.Environment, &v.Cluster, pq.Array(&v.ServiceIDs),
			&v.TimeRange, pq.Array(&v.PinnedCards), &v.Version, &v.CreatedAt, &v.UpdatedAt); err != nil {
			return err
		}
		*out = append(*out, v)
	}
	return rows.Err()
}

func (a *OperationsPostgresAdapter) ListViews(ctx context.Context, tenantID, actorID, afterID string, limit int) ([]contracts.SavedView, error) {
	out := []contracts.SavedView{}
	err := a.tenant(ctx, tenantID, "list_views", func(ctx context.Context, tx *sql.Tx) error {
		return scanViews(ctx, tx, &out, queries.SavedViewList, tenantID, actorID, afterID, limit)
	})
	return out, err
}

func (a *OperationsPostgresAdapter) GetView(ctx context.Context, tenantID, actorID, id string) (contracts.SavedView, error) {
	out := []contracts.SavedView{}
	err := a.tenant(ctx, tenantID, "get_view", func(ctx context.Context, tx *sql.Tx) error {
		return scanViews(ctx, tx, &out, queries.SavedViewGet, tenantID, actorID, id)
	})
	if err == nil && len(out) == 0 {
		err = sharedErrors.NewNotFoundError(contracts.MsgViewNotFound)
	}
	if err != nil {
		return contracts.SavedView{}, err
	}
	return out[0], nil
}

func (a *OperationsPostgresAdapter) InsertView(ctx context.Context, tenantID string, v contracts.SavedView) error {
	return a.tenant(ctx, tenantID, "insert_view", func(ctx context.Context, tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, queries.ConnectionEnsureTenant, tenantID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, queries.SavedViewInsert, tenantID, v.ID, v.OwnerID, v.Name, v.Scope, v.Environment,
			v.Cluster, pq.Array(v.ServiceIDs), v.TimeRange, pq.Array(v.PinnedCards))
		return err
	})
}

func (a *OperationsPostgresAdapter) UpdateView(ctx context.Context, tenantID string, v contracts.SavedView, expected int64) error {
	return a.tenant(ctx, tenantID, "update_view", func(ctx context.Context, tx *sql.Tx) error {
		return changed(tx.ExecContext(ctx, queries.SavedViewUpdate, tenantID, v.ID, v.Name, v.Scope, v.Environment,
			v.Cluster, pq.Array(v.ServiceIDs), v.TimeRange, pq.Array(v.PinnedCards), expected))
	})
}

func (a *OperationsPostgresAdapter) DeleteView(ctx context.Context, tenantID, id string, expected int64) error {
	return a.tenant(ctx, tenantID, "delete_view", func(ctx context.Context, tx *sql.Tx) error {
		return changed(tx.ExecContext(ctx, queries.SavedViewDelete, tenantID, id, expected))
	})
}

func (a *OperationsPostgresAdapter) ServiceSamples(ctx context.Context, tenantID string, since time.Time) ([]contracts.ServiceSample, error) {
	out := []contracts.ServiceSample{}
	err := a.tenant(ctx, tenantID, "service_samples", func(ctx context.Context, tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, queries.ServiceRollup, tenantID, since)
		if err != nil {
			return err
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var s contracts.ServiceSample
			if err := rows.Scan(&s.Name, &s.Samples, &s.FailedSamples, &s.P95Ms, &s.LastCheckedAt, &s.PeriodSeconds,
				&s.DegradedLatencyMs, &s.Failing); err != nil {
				return err
			}
			out = append(out, s)
		}
		return rows.Err()
	})
	return out, err
}
