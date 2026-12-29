/*
ALGORITHM & ARCHITECTURE BLUEPRINT: POSTGRES REPOSITORY ADAPTER (V.3 role 11, Invariant A, C)

1. Purpose:
   - Persists rollout plans, executions, and analysis run history in PostgreSQL.
   - Enforces Data Contract v1.2 tenant isolation and optimistic concurrency (version CAS).
2. Invariants:
   - Uses parameterized queries from queries package; emits OpenTelemetry client spans.
   - Zero inline comments below this header.
*/

package adapters

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"internal-developer-platform/src/infra/effect"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/deployment-strategies/internal/contracts"
	"internal-developer-platform/src/features/deployment-strategies/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/errors"
)

const (
	strategiesDBSchema = "deployment_strategies"
	strategiesDBRole   = "svc_deployment_strategies"
)

func beginStrategiesTx(ctx context.Context, conn *sql.DB, tenantID string) (*sql.Tx, error) {
	tx, err := db.BeginFeatureTx(ctx, conn, db.FeatureTxScope{Schema: strategiesDBSchema, Role: strategiesDBRole, TenantID: tenantID})
	return tx, instrument.FromExternal(err)
}

func sanitizeUUID(val string) string {
	if _, err := uuid.Parse(val); err != nil {
		return uuid.New().String()
	}
	return val
}

type PostgresRepositoryAdapter struct {
	db *sql.DB
}

func NewPostgresRepositoryAdapter(db *sql.DB) *PostgresRepositoryAdapter {
	return &PostgresRepositoryAdapter{db: db}
}

func (a *PostgresRepositoryAdapter) CreatePlan(ctx context.Context, plan contracts.RolloutPlan) error {
	return instrument.ClientSpan(ctx, "db.insert deployment_strategies.rollout_plans", func(ctx context.Context) error {
		return a.execInsertPlan(ctx, plan)
	},
		attribute.String("db.system", "postgresql"),
		attribute.String("db.operation", "INSERT"),
		attribute.String("db.sql.table", "deployment_strategies.rollout_plans"),
		attribute.String("tenant.id", plan.TenantID),
	)
}

func (a *PostgresRepositoryAdapter) execInsertPlan(ctx context.Context, plan contracts.RolloutPlan) error {
	if a.db == nil {
		return instrument.FromExternal(errors.NewInternalError("postgres database connection is nil"))
	}
	stepsJSON, err := json.Marshal(plan.Steps)
	if err != nil {
		return instrument.FromExternal(fmt.Errorf("failed to marshal rollout plan steps: %w", err))
	}
	tx, err := beginStrategiesTx(ctx, a.db, plan.TenantID)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err = tx.ExecContext(ctx, queries.QueryInsertPlan,
		plan.ID, plan.PublicID, plan.TenantID, plan.Name, string(plan.StrategyType),
		stepsJSON, plan.FailureThreshold, sanitizeUUID(plan.CorrelationID), plan.Version, plan.Replicas, plan.MinSamples,
	); err != nil {
		return instrument.FromExternal(fmt.Errorf("failed to insert rollout plan: %w", err))
	}
	return instrument.FromExternal(effect.Commit(ctx, tx))
}

func (a *PostgresRepositoryAdapter) GetPlan(ctx context.Context, tenantID, planID string) (*contracts.RolloutPlan, error) {
	var plan contracts.RolloutPlan
	var strategyTypeStr string
	var stepsJSON []byte
	err := instrument.ClientSpan(ctx, "db.select deployment_strategies.rollout_plans", func(ctx context.Context) error {
		return a.queryAndScanPlan(ctx, [2]string{tenantID, planID}, &plan, &strategyTypeStr, &stepsJSON)
	},
		attribute.String("db.system", "postgresql"),
		attribute.String("db.operation", "SELECT"),
		attribute.String("db.sql.table", "deployment_strategies.rollout_plans"),
	)
	if err != nil {
		return nil, err
	}
	return finalizePlanScan(&plan, strategyTypeStr, stepsJSON)
}

func (a *PostgresRepositoryAdapter) queryAndScanPlan(
	ctx context.Context, args [2]string,
	plan *contracts.RolloutPlan, strategyTypeStr *string, stepsJSON *[]byte,
) error {
	if a.db == nil {
		return instrument.FromExternal(errors.NewInternalError("postgres database connection is nil"))
	}
	tx, err := beginStrategiesTx(ctx, a.db, args[0])
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	row := tx.QueryRowContext(ctx, queries.QueryGetPlanByID, args[0], args[1])
	scanErr := row.Scan(
		&plan.ID, &plan.PublicID, &plan.TenantID, &plan.Name,
		strategyTypeStr, stepsJSON, &plan.FailureThreshold,
		&plan.CorrelationID, &plan.Version, &plan.CreatedAt, &plan.UpdatedAt, &plan.Replicas, &plan.MinSamples,
	)
	if scanErr == sql.ErrNoRows {
		return instrument.FromExternal(errors.NewNotFoundError(fmt.Sprintf("rollout plan %s not found", args[1])))
	}
	if scanErr != nil {
		return instrument.FromExternal(fmt.Errorf("failed to query rollout plan: %w", scanErr))
	}
	return instrument.FromExternal(effect.Commit(ctx, tx))
}

func finalizePlanScan(plan *contracts.RolloutPlan, strategyTypeStr string, stepsJSON []byte) (*contracts.RolloutPlan, error) {
	plan.StrategyType = contracts.StrategyType(strategyTypeStr)
	if len(stepsJSON) > 0 {
		if unmarshalErr := json.Unmarshal(stepsJSON, &plan.Steps); unmarshalErr != nil {
			return nil, instrument.FromExternal(fmt.Errorf("failed to unmarshal rollout plan steps: %w", unmarshalErr))
		}
	}
	return plan, nil
}

func (a *PostgresRepositoryAdapter) ListPlans(ctx context.Context, tenantID string) ([]contracts.RolloutPlan, error) {
	return a.ListPlansPage(ctx, tenantID, "", 100)
}

func (a *PostgresRepositoryAdapter) ListPlansPage(ctx context.Context, tenantID, cursor string, limit int) ([]contracts.RolloutPlan, error) {
	if limit <= 0 {
		limit = 50
	}
	var out []contracts.RolloutPlan
	err := instrument.ClientSpan(ctx, "db.select deployment_strategies.rollout_plans", func(ctx context.Context) error {
		if a.db == nil {
			return instrument.FromExternal(errors.NewInternalError("postgres database connection is nil"))
		}
		tx, err := beginStrategiesTx(ctx, a.db, tenantID)
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback() }()
		rows, err := tx.QueryContext(ctx, queries.QueryListPlansPageByTenant, tenantID, cursor, limit)
		if err != nil {
			return instrument.FromExternal(fmt.Errorf("failed to list rollout plans: %w", err))
		}
		defer func() { _ = rows.Close() }()
		if out, err = scanPlans(rows); err != nil {
			return err
		}
		return instrument.FromExternal(effect.Commit(ctx, tx))
	},
		attribute.String("db.system", "postgresql"),
		attribute.String("db.operation", "SELECT"),
		attribute.String("db.sql.table", "deployment_strategies.rollout_plans"),
	)
	return out, err
}

func scanPlans(rows *sql.Rows) ([]contracts.RolloutPlan, error) {
	out := []contracts.RolloutPlan{}
	for rows.Next() {
		var plan contracts.RolloutPlan
		var strategy string
		var steps []byte
		if err := rows.Scan(
			&plan.ID, &plan.PublicID, &plan.TenantID, &plan.Name, &strategy, &steps,
			&plan.FailureThreshold, &plan.CorrelationID, &plan.Version, &plan.CreatedAt, &plan.UpdatedAt, &plan.Replicas, &plan.MinSamples,
		); err != nil {
			return nil, instrument.FromExternal(fmt.Errorf("failed to scan rollout plan: %w", err))
		}
		if _, err := finalizePlanScan(&plan, strategy, steps); err != nil {
			return nil, err
		}
		out = append(out, plan)
	}
	return out, instrument.FromExternal(rows.Err())
}

func (a *PostgresRepositoryAdapter) CreateExecution(ctx context.Context, execution contracts.RolloutExecution) error {
	return instrument.ClientSpan(ctx, "db.insert deployment_strategies.rollout_executions", func(ctx context.Context) error {
		return a.execInsertExecution(ctx, execution)
	},
		attribute.String("db.system", "postgresql"),
		attribute.String("db.operation", "INSERT"),
		attribute.String("db.sql.table", "deployment_strategies.rollout_executions"),
		attribute.String("tenant.id", execution.TenantID),
	)
}

func (a *PostgresRepositoryAdapter) execInsertExecution(ctx context.Context, e contracts.RolloutExecution) error {
	if a.db == nil {
		return instrument.FromExternal(errors.NewInternalError("postgres database connection is nil"))
	}
	tx, err := beginStrategiesTx(ctx, a.db, e.TenantID)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err = tx.ExecContext(
		ctx, queries.QueryInsertExecution,
		e.ID, e.PublicID, e.TenantID, e.PlanID, e.WorkloadID, e.TargetImage,
		string(e.Status), e.CurrentStepIndex, e.CurrentWeightPct, e.ErrorMessage,
		sanitizeUUID(e.CorrelationID), e.Version, sql.NullString{String: e.DeployRunID, Valid: e.DeployRunID != ""},
		e.AppID, e.Environment, e.Namespace, e.ClusterID,
	); err != nil {
		return instrument.FromExternal(fmt.Errorf("failed to insert rollout execution: %w", err))
	}
	if err := insertStartedEvent(ctx, tx, e); err != nil {
		return err
	}
	return instrument.FromExternal(effect.Commit(ctx, tx))
}

func (a *PostgresRepositoryAdapter) GetExecution(ctx context.Context, tenantID, executionID string) (*contracts.RolloutExecution, error) {
	var exec contracts.RolloutExecution
	notFound := instrument.FromExternal(errors.NewNotFoundError(fmt.Sprintf("rollout execution %s not found", executionID)))
	err := instrument.ClientSpan(ctx, "db.select deployment_strategies.rollout_executions", func(ctx context.Context) error {
		return a.queryExecutionRow(ctx, queries.QueryGetExecutionByID, [2]string{tenantID, executionID}, &exec, notFound)
	},
		attribute.String("db.system", "postgresql"),
		attribute.String("db.operation", "SELECT"),
		attribute.String("db.sql.table", "deployment_strategies.rollout_executions"),
	)
	if err != nil {
		return nil, err
	}
	return &exec, nil
}

func (a *PostgresRepositoryAdapter) ListExecutions(ctx context.Context, tenantID string) ([]contracts.RolloutExecution, error) {
	return a.ListExecutionsPage(ctx, tenantID, "", 100)
}

func (a *PostgresRepositoryAdapter) ListExecutionsPage(ctx context.Context, tenantID, cursor string, limit int) ([]contracts.RolloutExecution, error) {
	if limit <= 0 {
		limit = 50
	}
	var out []contracts.RolloutExecution
	err := instrument.ClientSpan(ctx, "db.select deployment_strategies.rollout_executions", func(ctx context.Context) error {
		var qErr error
		out, qErr = a.queryExecutionsPageTx(ctx, tenantID, cursor, limit)
		return qErr
	}, attribute.String("db.system", "postgresql"), attribute.String("db.operation", "SELECT"), attribute.String("db.sql.table", "deployment_strategies.rollout_executions"))
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (a *PostgresRepositoryAdapter) queryExecutionsPageTx(ctx context.Context, tenantID, cursor string, limit int) ([]contracts.RolloutExecution, error) {
	if a.db == nil {
		return nil, instrument.FromExternal(errors.NewInternalError("postgres database connection is nil"))
	}
	tx, err := beginStrategiesTx(ctx, a.db, tenantID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	rows, err := tx.QueryContext(ctx, queries.QueryListExecutionsPageByTenant, tenantID, cursor, limit)
	if err != nil {
		return nil, instrument.FromExternal(fmt.Errorf("failed to list rollout executions: %w", err))
	}
	defer func() { _ = rows.Close() }()
	out, err := scanExecutions(rows)
	if err != nil {
		return nil, err
	}
	return out, instrument.FromExternal(effect.Commit(ctx, tx))
}

func scanExecutions(rows *sql.Rows) ([]contracts.RolloutExecution, error) {
	out := []contracts.RolloutExecution{}
	for rows.Next() {
		var e contracts.RolloutExecution
		var status string
		var runID sql.NullString
		if err := rows.Scan(
			&e.ID, &e.PublicID, &e.TenantID, &e.PlanID, &e.WorkloadID, &e.TargetImage,
			&status, &e.CurrentStepIndex, &e.CurrentWeightPct, &e.ErrorMessage,
			&e.CorrelationID, &e.Version, &e.CreatedAt, &e.UpdatedAt, &runID,
			&e.AppID, &e.Environment, &e.Namespace, &e.ClusterID,
		); err != nil {
			return nil, instrument.FromExternal(fmt.Errorf("failed to scan rollout execution: %w", err))
		}
		e.Status, e.DeployRunID = contracts.RolloutStatus(status), runID.String
		out = append(out, e)
	}
	return out, instrument.FromExternal(rows.Err())
}

func (a *PostgresRepositoryAdapter) GetActiveExecutionForWorkload(ctx context.Context, tenantID, workloadID string) (*contracts.RolloutExecution, error) {
	var exec contracts.RolloutExecution
	err := instrument.ClientSpan(ctx, "db.select deployment_strategies.rollout_executions", func(ctx context.Context) error {
		return a.queryExecutionRow(ctx, queries.QueryGetActiveExecutionForWorkload, [2]string{tenantID, workloadID}, &exec, nil)
	},
		attribute.String("db.system", "postgresql"),
		attribute.String("db.operation", "SELECT"),
		attribute.String("db.sql.table", "deployment_strategies.rollout_executions"),
	)
	if err != nil || exec.ID == "" {
		return nil, err
	}
	return &exec, nil
}

func (a *PostgresRepositoryAdapter) queryExecutionRow(
	ctx context.Context, queryStr string, args [2]string, exec *contracts.RolloutExecution, notFoundErr error,
) error {
	if a.db == nil {
		return instrument.FromExternal(errors.NewInternalError("postgres database connection is nil"))
	}
	tx, err := beginStrategiesTx(ctx, a.db, args[0])
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var statusStr string
	var runID sql.NullString
	row := tx.QueryRowContext(ctx, queryStr, args[0], args[1])
	scanErr := row.Scan(
		&exec.ID, &exec.PublicID, &exec.TenantID, &exec.PlanID, &exec.WorkloadID, &exec.TargetImage,
		&statusStr, &exec.CurrentStepIndex, &exec.CurrentWeightPct, &exec.ErrorMessage,
		&exec.CorrelationID, &exec.Version, &exec.CreatedAt, &exec.UpdatedAt, &runID,
		&exec.AppID, &exec.Environment, &exec.Namespace, &exec.ClusterID,
	)
	if scanErr == sql.ErrNoRows {
		return instrument.FromExternal(notFoundErr)
	}
	if scanErr != nil {
		return instrument.FromExternal(fmt.Errorf("failed to query rollout execution: %w", scanErr))
	}
	exec.Status, exec.DeployRunID = contracts.RolloutStatus(statusStr), runID.String
	return instrument.FromExternal(effect.Commit(ctx, tx))
}

func (a *PostgresRepositoryAdapter) UpdateExecutionStatus(ctx context.Context, upd contracts.ExecutionStatusUpdate) error {
	return instrument.ClientSpan(ctx, "db.update deployment_strategies.rollout_executions", func(ctx context.Context) error {
		return a.execUpdateExecutionStatus(ctx, upd)
	},
		attribute.String("db.system", "postgresql"),
		attribute.String("db.operation", "UPDATE"),
		attribute.String("db.sql.table", "deployment_strategies.rollout_executions"),
		attribute.String("execution.status", string(upd.Status)),
	)
}

func (a *PostgresRepositoryAdapter) execUpdateExecutionStatus(ctx context.Context, upd contracts.ExecutionStatusUpdate) error {
	if a.db == nil {
		return instrument.FromExternal(errors.NewInternalError("postgres database connection is nil"))
	}
	tx, err := beginStrategiesTx(ctx, a.db, upd.TenantID)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := insertChangeEvent(ctx, tx, upd); err != nil {
		return err
	}
	res, err := tx.ExecContext(
		ctx, queries.QueryUpdateExecutionStatus,
		string(upd.Status), upd.StepIndex, upd.WeightPct, upd.ErrorMsg,
		upd.TenantID, upd.ExecutionID, upd.ExpectedVersion,
	)
	if err != nil {
		return instrument.FromExternal(fmt.Errorf("failed to update rollout execution status: %w", err))
	}
	rowsAffected, err := res.RowsAffected()
	if err != nil {
		return instrument.FromExternal(fmt.Errorf("failed to verify rows affected: %w", err))
	}
	if rowsAffected == 0 {
		return instrument.FromExternal(errors.NewConflictError("optimistic concurrency conflict: execution version mismatch"))
	}
	return instrument.FromExternal(effect.Commit(ctx, tx))
}

func (a *PostgresRepositoryAdapter) RecordAnalysisRun(ctx context.Context, run contracts.RolloutAnalysisRun) error {
	return instrument.ClientSpan(ctx, "db.insert deployment_strategies.rollout_analysis_runs", func(ctx context.Context) error {
		if a.db == nil {
			return instrument.FromExternal(errors.NewInternalError("postgres database connection is nil"))
		}
		tx, err := beginStrategiesTx(ctx, a.db, run.TenantID)
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback() }()
		if _, err = tx.ExecContext(
			ctx, queries.QueryInsertAnalysisRun,
			run.ID, run.PublicID, run.TenantID, run.ExecutionID, run.MetricName,
			run.Query, run.MeasuredValue, run.ThresholdValue, string(run.Verdict), sanitizeUUID(run.CorrelationID),
		); err != nil {
			return instrument.FromExternal(fmt.Errorf("failed to record analysis run: %w", err))
		}
		return instrument.FromExternal(effect.Commit(ctx, tx))
	},
		attribute.String("db.system", "postgresql"),
		attribute.String("db.operation", "INSERT"),
		attribute.String("db.sql.table", "deployment_strategies.rollout_analysis_runs"),
		attribute.String("analysis.verdict", string(run.Verdict)),
	)
}
