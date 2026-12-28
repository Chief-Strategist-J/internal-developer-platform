/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR POSTGRES BUILD QUEUE (V.3 role 11, O-30)

 1. Role:
    - Durable build queue over deployment_runs (claim lease) and the single-transaction build result plus outbox write.
 2. Invariants:
    - Claim is a conditional UPDATE so two replicas never build the same run; outbox insert is idempotent by (tenant_id, id).
    - Zero inline SQL; zero inline comments below this header.
*/
package adapters

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func nullTime(t time.Time) sql.NullTime {
	return sql.NullTime{Time: t.UTC(), Valid: !t.IsZero()}
}

func (r *PostgresOrchestratorRepository) ListRunsAwaitingBuild(ctx context.Context, reclaimBefore time.Time, limit int) ([]contracts.DeploymentRun, error) {
	return instrument.ClientSpanResult(ctx, "db.select deployment_runs awaiting build", func(ctx context.Context) ([]contracts.DeploymentRun, error) {
		setOrchestratorDBAttrs(ctx, "SELECT", "deployment_orchestrator.deployment_runs", "")
		var runs []contracts.DeploymentRun
		err := r.withTenantTx(ctx, "", func(tx *sql.Tx) error {
			if _, scanErr := tx.ExecContext(ctx, queries.EnableReaperScan); scanErr != nil {
				return mapOrchestratorDBError(scanErr)
			}
			return collectBuildRuns(ctx, tx, reclaimBefore, limit, &runs)
		})
		return runs, err
	})
}

func collectBuildRuns(ctx context.Context, tx *sql.Tx, reclaimBefore time.Time, limit int, out *[]contracts.DeploymentRun) error {
	rows, queryErr := tx.QueryContext(ctx, queries.ListRunsAwaitingBuild, reclaimBefore.UTC(), limit)
	if queryErr != nil {
		return mapOrchestratorDBError(queryErr)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var item contracts.DeploymentRun
		if scanErr := scanDeploymentRun(rows, &item); scanErr != nil {
			return mapOrchestratorDBError(scanErr)
		}
		*out = append(*out, item)
	}
	return mapOrchestratorDBError(rows.Err())
}

func (r *PostgresOrchestratorRepository) ClaimBuild(ctx context.Context, tenantID string, runID string, now time.Time, reclaimBefore time.Time) (bool, error) {
	claimed := false
	err := instrument.ClientSpan(ctx, "db.update deployment_runs claim build", func(ctx context.Context) error {
		setOrchestratorDBAttrs(ctx, "UPDATE", "deployment_orchestrator.deployment_runs", tenantID)
		return r.withTenantTx(ctx, tenantID, func(tx *sql.Tx) error {
			res, execErr := tx.ExecContext(ctx, queries.ClaimRunBuild, tenantID, runID, now.UTC(), reclaimBefore.UTC())
			if execErr != nil {
				return mapOrchestratorDBError(execErr)
			}
			n, rowsErr := res.RowsAffected()
			claimed = n == 1
			return mapOrchestratorDBError(rowsErr)
		})
	})
	return claimed, err
}

func (r *PostgresOrchestratorRepository) SaveBuildResult(ctx context.Context, run contracts.DeploymentRun, event contracts.OutboxEventRecord) error {
	return instrument.ClientSpan(ctx, "db.update deployment_runs build result", func(ctx context.Context) error {
		setOrchestratorDBAttrs(ctx, "UPDATE", "deployment_orchestrator.deployment_runs", run.TenantID)
		stagesBytes, err := json.Marshal(run.Stages)
		if err != nil {
			return sharedErrors.NewInternalError(err.Error())
		}
		return r.withTenantTx(ctx, run.TenantID, func(tx *sql.Tx) error {
			if err := lockBuildClaim(ctx, tx, run); err != nil {
				return err
			}
			if err := persistRunAndTransition(ctx, tx, run, string(stagesBytes)); err != nil {
				return err
			}
			_, outboxErr := tx.ExecContext(ctx, queries.InsertOutboxEventOnce,
				event.ID, event.TenantID, event.AggregateID, event.EventType,
				event.SchemaVersion, event.Visibility, string(event.PayloadJSON), event.OccurredAt.UTC())
			if outboxErr == nil {
				outboxAppended(ctx, event)
			}
			return mapOrchestratorDBError(outboxErr)
		})
	})
}

func lockBuildClaim(ctx context.Context, tx *sql.Tx, run contracts.DeploymentRun) error {
	var held int
	err := tx.QueryRowContext(ctx, queries.LockRunBuildClaim, run.TenantID, run.ID, run.BuildClaimedAt.UTC()).Scan(&held)
	if errors.Is(err, sql.ErrNoRows) {
		return contracts.ErrBuildClaimLost
	}
	return mapOrchestratorDBError(err)
}

func (r *PostgresOrchestratorRepository) SaveBuildProgress(ctx context.Context, run contracts.DeploymentRun, renewedAt time.Time) error {
	return instrument.ClientSpan(ctx, "db.update deployment_runs build progress", func(ctx context.Context) error {
		setOrchestratorDBAttrs(ctx, "UPDATE", "deployment_orchestrator.deployment_runs", run.TenantID)
		stagesBytes, err := json.Marshal(run.Stages)
		if err != nil {
			return sharedErrors.NewInternalError(err.Error())
		}
		return r.withTenantTx(ctx, run.TenantID, func(tx *sql.Tx) error {
			res, execErr := tx.ExecContext(ctx, queries.UpdateRunBuildProgress, run.TenantID, run.ID, run.BuildClaimedAt.UTC(),
				string(stagesBytes), run.UpdatedAt.UTC(), run.CIRunID, run.CIRunURL, nullTime(run.BuildStartedAt), renewedAt.UTC())
			if execErr != nil {
				return mapOrchestratorDBError(execErr)
			}
			n, rowsErr := res.RowsAffected()
			if rowsErr != nil {
				return mapOrchestratorDBError(rowsErr)
			}
			if n == 0 {
				return contracts.ErrBuildClaimLost
			}
			return nil
		})
	})
}

func (r *PostgresOrchestratorRepository) ReleaseBuild(ctx context.Context, tenantID string, runID string, claimedAt time.Time, releaseTo time.Time) error {
	return instrument.ClientSpan(ctx, "db.update deployment_runs release build", func(ctx context.Context) error {
		setOrchestratorDBAttrs(ctx, "UPDATE", "deployment_orchestrator.deployment_runs", tenantID)
		return r.withTenantTx(ctx, tenantID, func(tx *sql.Tx) error {
			_, execErr := tx.ExecContext(ctx, queries.ReleaseRunBuild, tenantID, runID, releaseTo.UTC(), claimedAt.UTC())
			return mapOrchestratorDBError(execErr)
		})
	})
}
