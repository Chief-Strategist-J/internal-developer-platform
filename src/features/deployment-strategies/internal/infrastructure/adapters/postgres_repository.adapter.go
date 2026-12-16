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

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/deployment-strategies/internal/contracts"
	"internal-developer-platform/src/features/deployment-strategies/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/shared/errors"
)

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
	return observability.WithClientSpan(ctx, "deployment_strategies.postgres.create_plan", func(ctx context.Context) error {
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
		return errors.NewInternalError("postgres database connection is nil")
	}
	stepsJSON, err := json.Marshal(plan.Steps)
	if err != nil {
		return fmt.Errorf("failed to marshal rollout plan steps: %w", err)
	}
	_, err = a.db.ExecContext(
		ctx,
		queries.QueryInsertPlan,
		plan.ID, plan.PublicID, plan.TenantID, plan.Name,
		string(plan.StrategyType), stepsJSON, plan.FailureThreshold,
		sanitizeUUID(plan.CorrelationID), plan.Version, plan.Replicas,
	)
	if err != nil {
		return fmt.Errorf("failed to insert rollout plan: %w", err)
	}
	return nil
}

func (a *PostgresRepositoryAdapter) GetPlan(ctx context.Context, tenantID, planID string) (*contracts.RolloutPlan, error) {
	var plan contracts.RolloutPlan
	var strategyTypeStr string
	var stepsJSON []byte
	err := observability.WithClientSpan(ctx, "deployment_strategies.postgres.get_plan", func(ctx context.Context) error {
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
		return errors.NewInternalError("postgres database connection is nil")
	}
	row := a.db.QueryRowContext(ctx, queries.QueryGetPlanByID, args[0], args[1])
	scanErr := row.Scan(
		&plan.ID, &plan.PublicID, &plan.TenantID, &plan.Name,
		strategyTypeStr, stepsJSON, &plan.FailureThreshold,
		&plan.CorrelationID, &plan.Version, &plan.CreatedAt, &plan.UpdatedAt, &plan.Replicas,
	)
	if scanErr == sql.ErrNoRows {
		return errors.NewNotFoundError(fmt.Sprintf("rollout plan %s not found", args[1]))
	}
	if scanErr != nil {
		return fmt.Errorf("failed to query rollout plan: %w", scanErr)
	}
	return nil
}

func finalizePlanScan(plan *contracts.RolloutPlan, strategyTypeStr string, stepsJSON []byte) (*contracts.RolloutPlan, error) {
	plan.StrategyType = contracts.StrategyType(strategyTypeStr)
	if len(stepsJSON) > 0 {
		if unmarshalErr := json.Unmarshal(stepsJSON, &plan.Steps); unmarshalErr != nil {
			return nil, fmt.Errorf("failed to unmarshal rollout plan steps: %w", unmarshalErr)
		}
	}
	return plan, nil
}

func (a *PostgresRepositoryAdapter) ListPlans(ctx context.Context, tenantID string) ([]contracts.RolloutPlan, error) {
	var out []contracts.RolloutPlan
	err := observability.WithClientSpan(ctx, "deployment_strategies.postgres.list_plans", func(ctx context.Context) error {
		if a.db == nil {
			return errors.NewInternalError("postgres database connection is nil")
		}
		rows, err := a.db.QueryContext(ctx, queries.QueryListPlansByTenant, tenantID)
		if err != nil {
			return fmt.Errorf("failed to list rollout plans: %w", err)
		}
		defer func() { _ = rows.Close() }()
		out, err = scanPlans(rows)
		return err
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
			&plan.FailureThreshold, &plan.CorrelationID, &plan.Version, &plan.CreatedAt, &plan.UpdatedAt, &plan.Replicas,
		); err != nil {
			return nil, fmt.Errorf("failed to scan rollout plan: %w", err)
		}
		if _, err := finalizePlanScan(&plan, strategy, steps); err != nil {
			return nil, err
		}
		out = append(out, plan)
	}
	return out, rows.Err()
}

func (a *PostgresRepositoryAdapter) CreateExecution(ctx context.Context, execution contracts.RolloutExecution) error {
	return observability.WithClientSpan(ctx, "deployment_strategies.postgres.create_execution", func(ctx context.Context) error {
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
		return errors.NewInternalError("postgres database connection is nil")
	}
	_, err := a.db.ExecContext(
		ctx, queries.QueryInsertExecution,
		e.ID, e.PublicID, e.TenantID, e.PlanID, e.WorkloadID, e.TargetImage,
		string(e.Status), e.CurrentStepIndex, e.CurrentWeightPct, e.ErrorMessage,
		sanitizeUUID(e.CorrelationID), e.Version, sql.NullString{String: e.DeployRunID, Valid: e.DeployRunID != ""},
	)
	if err != nil {
		return fmt.Errorf("failed to insert rollout execution: %w", err)
	}
	return nil
}

func (a *PostgresRepositoryAdapter) GetExecution(ctx context.Context, tenantID, executionID string) (*contracts.RolloutExecution, error) {
	var exec contracts.RolloutExecution
	notFound := errors.NewNotFoundError(fmt.Sprintf("rollout execution %s not found", executionID))
	err := observability.WithClientSpan(ctx, "deployment_strategies.postgres.get_execution", func(ctx context.Context) error {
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
	out := []contracts.RolloutExecution{}
	err := observability.WithClientSpan(ctx, "deployment_strategies.postgres.list_executions", func(ctx context.Context) error {
		if a.db == nil {
			return errors.NewInternalError("postgres database connection is nil")
		}
		rows, err := a.db.QueryContext(ctx, queries.QueryListExecutionsByTenant, tenantID)
		if err != nil {
			return fmt.Errorf("failed to list rollout executions: %w", err)
		}
		defer func() { _ = rows.Close() }()
		out, err = scanExecutions(rows)
		return err
	},
		attribute.String("db.system", "postgresql"),
		attribute.String("db.operation", "SELECT"),
		attribute.String("db.sql.table", "deployment_strategies.rollout_executions"),
	)
	if err != nil {
		return nil, err
	}
	return out, nil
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
		); err != nil {
			return nil, fmt.Errorf("failed to scan rollout execution: %w", err)
		}
		e.Status, e.DeployRunID = contracts.RolloutStatus(status), runID.String
		out = append(out, e)
	}
	return out, rows.Err()
}

func (a *PostgresRepositoryAdapter) GetActiveExecutionForWorkload(ctx context.Context, tenantID, workloadID string) (*contracts.RolloutExecution, error) {
	var exec contracts.RolloutExecution
	err := observability.WithClientSpan(ctx, "deployment_strategies.postgres.get_active_execution", func(ctx context.Context) error {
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
		return errors.NewInternalError("postgres database connection is nil")
	}
	var statusStr string
	var runID sql.NullString
	row := a.db.QueryRowContext(ctx, queryStr, args[0], args[1])
	scanErr := row.Scan(
		&exec.ID, &exec.PublicID, &exec.TenantID, &exec.PlanID, &exec.WorkloadID, &exec.TargetImage,
		&statusStr, &exec.CurrentStepIndex, &exec.CurrentWeightPct, &exec.ErrorMessage,
		&exec.CorrelationID, &exec.Version, &exec.CreatedAt, &exec.UpdatedAt, &runID,
	)
	if scanErr == sql.ErrNoRows {
		return notFoundErr
	}
	if scanErr != nil {
		return fmt.Errorf("failed to query rollout execution: %w", scanErr)
	}
	exec.Status, exec.DeployRunID = contracts.RolloutStatus(statusStr), runID.String
	return nil
}

func (a *PostgresRepositoryAdapter) UpdateExecutionStatus(ctx context.Context, upd contracts.ExecutionStatusUpdate) error {
	return observability.WithClientSpan(ctx, "deployment_strategies.postgres.update_execution_status", func(ctx context.Context) error {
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
		return errors.NewInternalError("postgres database connection is nil")
	}
	res, err := a.db.ExecContext(
		ctx, queries.QueryUpdateExecutionStatus,
		string(upd.Status), upd.StepIndex, upd.WeightPct, upd.ErrorMsg,
		upd.TenantID, upd.ExecutionID, upd.ExpectedVersion,
	)
	if err != nil {
		return fmt.Errorf("failed to update rollout execution status: %w", err)
	}
	rowsAffected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to verify rows affected: %w", err)
	}
	if rowsAffected == 0 {
		return errors.NewConflictError("optimistic concurrency conflict: execution version mismatch")
	}
	return nil
}

func (a *PostgresRepositoryAdapter) RecordAnalysisRun(ctx context.Context, run contracts.RolloutAnalysisRun) error {
	return observability.WithClientSpan(ctx, "deployment_strategies.postgres.record_analysis_run", func(ctx context.Context) error {
		if a.db == nil {
			return errors.NewInternalError("postgres database connection is nil")
		}
		_, err := a.db.ExecContext(
			ctx,
			queries.QueryInsertAnalysisRun,
			run.ID,
			run.PublicID,
			run.TenantID,
			run.ExecutionID,
			run.MetricName,
			run.Query,
			run.MeasuredValue,
			run.ThresholdValue,
			string(run.Verdict),
			sanitizeUUID(run.CorrelationID),
		)
		if err != nil {
			return fmt.Errorf("failed to record analysis run: %w", err)
		}
		return nil
	},
		attribute.String("db.system", "postgresql"),
		attribute.String("db.operation", "INSERT"),
		attribute.String("db.sql.table", "deployment_strategies.rollout_analysis_runs"),
		attribute.String("analysis.verdict", string(run.Verdict)),
	)
}
