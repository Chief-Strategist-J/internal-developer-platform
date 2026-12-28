/*
ALGORITHM & ARCHITECTURE BLUEPRINT: APP ROLLOUT POSTGRES ADAPTER

  - Reads run under the tenant scoped role; event inserts share the caller's transaction.
*/
package adapters

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/deployment-strategies/internal/contracts"
	"internal-developer-platform/src/features/deployment-strategies/internal/infrastructure/ports"
	"internal-developer-platform/src/features/deployment-strategies/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/effect"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/ids"
)

const rolloutEventPrefix = "revt_"

func newEventIDs() (string, string, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return "", "", instrument.FromExternal(err)
	}
	return id.String(), rolloutEventPrefix + ids.Hex(13), nil
}

func insertStartedEvent(ctx context.Context, tx *sql.Tx, e contracts.RolloutExecution) error {
	id, publicID, err := newEventIDs()
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, queries.QueryInsertStartedEvent, e.TenantID, id, publicID, e.ID,
		string(e.Status), e.CurrentWeightPct, contracts.ActorFrom(ctx))
	return instrument.FromExternal(err)
}

func insertChangeEvent(ctx context.Context, tx *sql.Tx, u contracts.ExecutionStatusUpdate) error {
	id, publicID, err := newEventIDs()
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, queries.QueryInsertChangeEvent, u.TenantID, u.ExecutionID, id, publicID,
		string(u.Status), u.WeightPct, u.ErrorMsg, contracts.ActorFrom(ctx), u.ExpectedVersion)
	return instrument.FromExternal(err)
}

func (a *PostgresRepositoryAdapter) readScoped(ctx context.Context, table, tenantID string, fn func(*sql.Tx) error) error {
	return instrument.ClientSpan(ctx, "db.select deployment_strategies."+table, func(ctx context.Context) error {
		tx, err := beginStrategiesTx(ctx, a.db, tenantID)
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback() }()
		if err := fn(tx); err != nil {
			return instrument.FromExternal(err)
		}
		return instrument.FromExternal(effect.Commit(ctx, tx))
	}, attribute.String("db.system", "postgresql"), attribute.String("db.operation", "SELECT"))
}

type rowQuery struct {
	sql  string
	args []any
}

func scanRows[T any](ctx context.Context, tx *sql.Tx, out *[]T, scan func(*sql.Rows, *T) error, q rowQuery) error {
	rows, err := tx.QueryContext(ctx, q.sql, q.args...)
	if err != nil {
		return fmt.Errorf("failed to query rollouts: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var item T
		if err := scan(rows, &item); err != nil {
			return fmt.Errorf("failed to scan rollout row: %w", err)
		}
		*out = append(*out, item)
	}
	return rows.Err()
}

func scanView(rows *sql.Rows, v *contracts.RolloutView) error {
	return rows.Scan(&v.ID, &v.AppID, &v.PlanID, &v.Environment, &v.ClusterID, &v.Namespace, &v.WorkloadID,
		&v.TargetImage, &v.Status, &v.CurrentStepIndex, &v.CurrentWeightPct, &v.ErrorMessage, &v.Version, &v.CreatedAt, &v.UpdatedAt)
}

func (a *PostgresRepositoryAdapter) GetAppRollout(ctx context.Context, key ports.RolloutKey) (contracts.RolloutView, error) {
	var out []contracts.RolloutView
	err := a.readScoped(ctx, "rollout_executions", key.TenantID, func(tx *sql.Tx) error {
		return scanRows(ctx, tx, &out, scanView, rowQuery{queries.QueryGetAppRollout, []any{key.TenantID, key.AppID, key.RolloutID}})
	})
	if err != nil {
		return contracts.RolloutView{}, err
	}
	if len(out) == 0 {
		return contracts.RolloutView{}, instrument.FromExternal(errors.NewNotFoundError("rollout not found"))
	}
	return out[0], nil
}

func (a *PostgresRepositoryAdapter) ListAppRollouts(ctx context.Context, key ports.RolloutKey, page ports.RolloutPage) ([]contracts.RolloutView, error) {
	out := []contracts.RolloutView{}
	err := a.readScoped(ctx, "rollout_executions", key.TenantID, func(tx *sql.Tx) error {
		return scanRows(ctx, tx, &out, scanView, rowQuery{queries.QueryListAppRollouts, []any{key.TenantID, key.AppID, page.Cursor, page.Limit}})
	})
	return out, err
}

func (a *PostgresRepositoryAdapter) ListRolloutMetrics(ctx context.Context, key ports.RolloutKey, page ports.RolloutPage) ([]contracts.RolloutMetric, error) {
	out := []contracts.RolloutMetric{}
	err := a.readScoped(ctx, "rollout_analysis_runs", key.TenantID, func(tx *sql.Tx) error {
		return scanRows(ctx, tx, &out, func(r *sql.Rows, m *contracts.RolloutMetric) error {
			return r.Scan(&m.ID, &m.MetricName, &m.MeasuredValue, &m.ThresholdValue, &m.Verdict, &m.CreatedAt)
		}, rowQuery{queries.QueryListRolloutMetrics, []any{key.TenantID, key.RolloutID, page.Cursor, page.Limit}})
	})
	return out, err
}

func (a *PostgresRepositoryAdapter) ListRolloutEvents(ctx context.Context, key ports.RolloutKey, page ports.RolloutPage) ([]contracts.RolloutEvent, error) {
	out := []contracts.RolloutEvent{}
	err := a.readScoped(ctx, "rollout_events", key.TenantID, func(tx *sql.Tx) error {
		return scanRows(ctx, tx, &out, func(r *sql.Rows, e *contracts.RolloutEvent) error {
			return r.Scan(&e.ID, &e.Type, &e.FromStatus, &e.ToStatus, &e.WeightPct, &e.Detail, &e.ActorID, &e.OccurredAt)
		}, rowQuery{queries.QueryListRolloutEvents, []any{key.TenantID, key.RolloutID, page.Cursor, page.Limit}})
	})
	return out, err
}

func (a *PostgresRepositoryAdapter) HostOwnedByRollout(ctx context.Context, target ports.RolloutTarget) (bool, error) {
	owned := false
	err := a.readScoped(ctx, "rollout_executions", target.TenantID, func(tx *sql.Tx) error {
		return tx.QueryRowContext(ctx, queries.QueryRolloutHostOwned, target.TenantID, target.Namespace, target.WorkloadID).Scan(&owned)
	})
	return owned, err
}
