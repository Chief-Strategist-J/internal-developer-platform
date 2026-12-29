/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR POSTGRES ADAPTER (V.3 role 11)

 1. Role:
    - Persists deployment orchestration runs, step_results, process_outcome, and outbox events
    to PostgreSQL using centralized queries and db.MapPostgresError constraint mapping.
 2. Invariants:
    - Zero inline SQL; enforces tenant transaction context; zero inline comments below header.
*/
package adapters

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"internal-developer-platform/src/infra/effect"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel/orchestration"
)

var (
	orchestratorNaturalConstraints = map[string]string{
		"do_runs_tenant_id_uq":           "deployment_run",
		"do_runs_rollback_once_uq":       "deployment_run_rollback",
		"do_step_results_key_uq":         "step_result",
		"do_process_outcome_instance_uq": "process_outcome",
	}
	orchestratorRuleConstraints = map[string]string{
		"do_runs_id_fmt_ck":             "DO-RUN-ID-FORMAT",
		"do_runs_digest_sha256_ck":      "DO-IMAGE-DIGEST-SHA256",
		"do_runs_port_ck":               "DO-PORT-RANGE",
		"do_runs_replicas_ck":           "DO-REPLICAS-MIN",
		"do_runs_status_ck":             "DO-RUN-STATUS",
		"do_process_outcome_outcome_ck": "DO-PROCESS-OUTCOME",
		"do_outbox_vis_ck":              "DO-OUTBOX-VISIBILITY",
		"do_process_outcome_run_fk":     "DO-OUTCOME-RUN-FK",
	}
)

type PostgresOrchestratorRepository struct {
	db                  *sql.DB
	stepResultRetention time.Duration
}

func NewPostgresOrchestratorRepository(dbConn *sql.DB) *PostgresOrchestratorRepository {
	return &PostgresOrchestratorRepository{db: dbConn}
}

func (r *PostgresOrchestratorRepository) WithStepResultRetention(d time.Duration) *PostgresOrchestratorRepository {
	r.stepResultRetention = d
	return r
}

func mapOrchestratorDBError(err error) error {
	if err == nil {
		return nil
	}
	mapped := db.MapPostgresError(err, orchestratorNaturalConstraints, orchestratorRuleConstraints)
	if mapped == err {
		mapped = sharedErrors.NewInternalError("database operation failed")
	}
	return atBoundary(mapped, err)
}

func (r *PostgresOrchestratorRepository) withTenantTx(ctx context.Context, tenantID string, fn func(*sql.Tx) error) error {
	return r.withScopedTx(ctx, db.FeatureTxScope{TenantID: tenantID}, fn)
}

func (r *PostgresOrchestratorRepository) withScanTx(ctx context.Context, fn func(*sql.Tx) error) error {
	return r.withScopedTx(ctx, db.FeatureTxScope{Platform: true}, fn)
}

func (r *PostgresOrchestratorRepository) withScopedTx(ctx context.Context, scope db.FeatureTxScope, fn func(*sql.Tx) error) error {
	if r.db == nil {
		return sharedErrors.NewInternalError("postgres database connection is nil")
	}
	scope.Schema, scope.Role = "deployment_orchestrator", "svc_deployment_orchestrator"
	tx, err := db.BeginFeatureTx(ctx, r.db, scope)
	if err != nil {
		return mapOrchestratorDBError(err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := fn(tx); err != nil {
		return err
	}
	if err := effect.Commit(ctx, tx); err != nil {
		return mapOrchestratorDBError(err)
	}
	return nil
}

func (r *PostgresOrchestratorRepository) SaveRun(ctx context.Context, run contracts.DeploymentRun) error {
	return instrument.ClientSpan(ctx, "db.insert deployment_runs", func(ctx context.Context) error {
		setOrchestratorDBAttrs(ctx, "INSERT", "deployment_orchestrator.deployment_runs", run.TenantID)
		stagesBytes, err := json.Marshal(run.Stages)
		if err != nil {
			return sharedErrors.NewInternalError(err.Error())
		}
		return r.withTenantTx(ctx, run.TenantID, func(tx *sql.Tx) error {
			_, execErr := tx.ExecContext(ctx, queries.InsertDeploymentRun,
				run.ID, run.TenantID, run.ServiceName, run.Namespace, run.Environment,
				run.ImageRepository, run.ImageDigest, run.Port, run.Replicas, run.Strategy,
				string(run.Status), run.EndpointURL, run.FailureReason, string(stagesBytes),
				run.CreatedAt.UTC(), run.UpdatedAt.UTC(), run.DockerfilePath, run.BuildMode,
				run.RepositoryID, run.RepositoryOwner, run.RepositoryName, run.Ref, run.CommitSHA,
				run.ContextDir, run.RepositoryURL, run.CommitMessage, run.CommitAuthor, run.BuildDurationMs, run.TriggeredBy,
				run.ComposeFile, run.ComposeService, run.BuildTarget, run.BuildProvider, run.CIRunID, run.CIRunURL,
				nullTime(run.BuildStartedAt), nullTime(run.BuildFinishedAt), run.BuildRequest,
				nullableText(run.StrategyID), nullableText(run.RolledBackFromRunID), run.RollbackReason)
			return mapOrchestratorDBError(execErr)
		})
	})
}

func (r *PostgresOrchestratorRepository) UpdateRun(ctx context.Context, run contracts.DeploymentRun) error {
	return instrument.ClientSpan(ctx, "db.update deployment_runs", func(ctx context.Context) error {
		setOrchestratorDBAttrs(ctx, "UPDATE", "deployment_orchestrator.deployment_runs", run.TenantID)
		stagesBytes, err := json.Marshal(run.Stages)
		if err != nil {
			return sharedErrors.NewInternalError(err.Error())
		}
		return r.withTenantTx(ctx, run.TenantID, func(tx *sql.Tx) error {
			return persistRunAndTransition(ctx, tx, run, string(stagesBytes))
		})
	})
}

func persistRunAndTransition(ctx context.Context, tx *sql.Tx, run contracts.DeploymentRun, stagesJSON string) error {
	var prevStatus string
	scanErr := tx.QueryRowContext(ctx, queries.SelectDeploymentRunStatusByID, run.TenantID, run.ID).Scan(&prevStatus)
	if scanErr != nil && !errors.Is(scanErr, sql.ErrNoRows) {
		return mapOrchestratorDBError(scanErr)
	}
	res, execErr := tx.ExecContext(ctx, queries.UpdateDeploymentRun,
		run.TenantID, run.ID, string(run.Status), run.EndpointURL,
		run.FailureReason, stagesJSON, run.UpdatedAt.UTC(),
		run.ImageRepository, run.ImageDigest, run.BuildProvider, run.CIRunID, run.CIRunURL,
		nullTime(run.BuildStartedAt), nullTime(run.BuildFinishedAt), run.BuildDurationMs)
	if execErr != nil {
		return mapOrchestratorDBError(execErr)
	}
	if n, rowsErr := res.RowsAffected(); rowsErr == nil && n == 0 {
		return sharedErrors.NewNotFoundError("deployment run not found")
	}
	if prevStatus == "" || prevStatus == string(run.Status) {
		return nil
	}
	transID := fmt.Sprintf("%s_%s_%s", run.ID, prevStatus, run.Status)
	_, transErr := tx.ExecContext(ctx, queries.InsertDeploymentRunTransition,
		transID, run.TenantID, run.ID, prevStatus, string(run.Status), run.FailureReason)
	return mapOrchestratorDBError(transErr)
}

type deploymentRowScanner interface {
	Scan(dest ...any) error
}

func scanDeploymentRun(s deploymentRowScanner, out *contracts.DeploymentRun) error {
	var statusStr, stagesRaw string
	var startedAt, finishedAt sql.NullTime
	var strategyID, rolledBackFrom sql.NullString
	err := s.Scan(
		&out.ID, &out.TenantID, &out.ServiceName, &out.Namespace, &out.Environment,
		&out.ImageRepository, &out.ImageDigest, &out.Port, &out.Replicas, &out.Strategy,
		&statusStr, &out.EndpointURL, &out.FailureReason, &stagesRaw, &out.CreatedAt, &out.UpdatedAt,
		&out.DockerfilePath, &out.BuildMode,
		&out.RepositoryID, &out.RepositoryOwner, &out.RepositoryName, &out.Ref, &out.CommitSHA,
		&out.ContextDir, &out.RepositoryURL, &out.CommitMessage, &out.CommitAuthor, &out.BuildDurationMs, &out.TriggeredBy,
		&out.ComposeFile, &out.ComposeService, &out.BuildTarget, &out.BuildProvider, &out.CIRunID, &out.CIRunURL,
		&startedAt, &finishedAt, &out.BuildRequest,
		&strategyID, &rolledBackFrom, &out.RollbackReason)
	if err != nil {
		return err
	}
	out.StrategyID, out.RolledBackFromRunID = strategyID.String, rolledBackFrom.String
	out.BuildStartedAt, out.BuildFinishedAt = startedAt.Time, finishedAt.Time
	out.Status = contracts.RunStatus(statusStr)
	return decodeJSON([]byte(stagesRaw), &out.Stages)
}

func (r *PostgresOrchestratorRepository) GetRunByID(ctx context.Context, tenantID string, id string) (*contracts.DeploymentRun, error) {
	return instrument.ClientSpanResult(ctx, "db.select deployment_runs", func(ctx context.Context) (*contracts.DeploymentRun, error) {
		setOrchestratorDBAttrs(ctx, "SELECT", "deployment_orchestrator.deployment_runs", tenantID)
		var out contracts.DeploymentRun
		var found bool
		err := r.withTenantTx(ctx, tenantID, func(tx *sql.Tx) error {
			scanErr := scanDeploymentRun(tx.QueryRowContext(ctx, queries.SelectDeploymentRunByID, tenantID, id), &out)
			if errors.Is(scanErr, sql.ErrNoRows) {
				return nil
			}
			if scanErr != nil {
				return mapOrchestratorDBError(scanErr)
			}
			found = true
			return nil
		})
		if err != nil || !found {
			return nil, err
		}
		return &out, nil
	})
}

func decodeJSON(raw []byte, out any) error {
	if len(raw) == 0 {
		return nil
	}
	return instrument.FromExternal(json.Unmarshal(raw, out))
}

func outboxAppended(ctx context.Context, event contracts.OutboxEventRecord) {
	instrument.AddEvent(ctx, "outbox.appended", attribute.String("event.type", event.EventType), attribute.String("event.id", event.ID))
}

func nullableText(v string) sql.NullString {
	return sql.NullString{String: v, Valid: v != ""}
}

func (r *PostgresOrchestratorRepository) queryOneRun(ctx context.Context, span, tenantID, query, arg string) (*contracts.DeploymentRun, error) {
	return instrument.ClientSpanResult(ctx, span, func(ctx context.Context) (*contracts.DeploymentRun, error) {
		setOrchestratorDBAttrs(ctx, "SELECT", "deployment_orchestrator.deployment_runs", tenantID)
		var out contracts.DeploymentRun
		found := false
		err := r.withTenantTx(ctx, tenantID, func(tx *sql.Tx) error {
			scanErr := scanDeploymentRun(tx.QueryRowContext(ctx, query, tenantID, arg), &out)
			if errors.Is(scanErr, sql.ErrNoRows) {
				return nil
			}
			found = scanErr == nil
			return mapOrchestratorDBError(scanErr)
		})
		if err != nil || !found {
			return nil, err
		}
		return &out, nil
	})
}

func (r *PostgresOrchestratorRepository) GetPreviousReadyRun(ctx context.Context, tenantID, runID string) (*contracts.DeploymentRun, error) {
	return r.queryOneRun(ctx, "db.select deployment_runs previous ready", tenantID, queries.SelectPreviousReadyRun, runID)
}

func (r *PostgresOrchestratorRepository) GetRollbackRunFor(ctx context.Context, tenantID, runID string) (*contracts.DeploymentRun, error) {
	return r.queryOneRun(ctx, "db.select deployment_runs rollback for", tenantID, queries.SelectRollbackRunFor, runID)
}

func (r *PostgresOrchestratorRepository) ListRuns(ctx context.Context, tenantID, afterID string, limit int) ([]contracts.DeploymentRun, error) {
	return instrument.ClientSpanResult(ctx, "db.select deployment_runs list", func(ctx context.Context) ([]contracts.DeploymentRun, error) {
		setOrchestratorDBAttrs(ctx, "SELECT", "deployment_orchestrator.deployment_runs", tenantID)
		runs := make([]contracts.DeploymentRun, 0)
		err := r.withTenantTx(ctx, tenantID, func(tx *sql.Tx) error {
			return queryAndCollectRuns(ctx, tx, runPage{tenantID: tenantID, afterID: afterID, limit: limit}, &runs)
		})
		if err != nil {
			return nil, err
		}
		return runs, nil
	})
}

func (r *PostgresOrchestratorRepository) HasReadyPlatformBuild(ctx context.Context, tenantID, serviceName, repository, digest string) (bool, error) {
	return instrument.ClientSpanResult(ctx, "db.select deployment_runs platform build", func(ctx context.Context) (bool, error) {
		setOrchestratorDBAttrs(ctx, "SELECT", "deployment_orchestrator.deployment_runs", tenantID)
		var found bool
		err := r.withTenantTx(ctx, tenantID, func(tx *sql.Tx) error {
			if scanErr := tx.QueryRowContext(ctx, queries.SelectReadyPlatformBuild, tenantID, serviceName, repository, digest).Scan(&found); scanErr != nil {
				return mapOrchestratorDBError(scanErr)
			}
			return nil
		})
		return found, err
	})
}

func (r *PostgresOrchestratorRepository) ListRunsAwaitingOutcome(ctx context.Context, olderThan time.Time, limit int) ([]contracts.DeploymentRun, error) {
	return instrument.ClientSpanResult(ctx, "db.select deployment_runs awaiting outcome", func(ctx context.Context) ([]contracts.DeploymentRun, error) {
		setOrchestratorDBAttrs(ctx, "SELECT", "deployment_orchestrator.deployment_runs", "")
		var runs []contracts.DeploymentRun
		err := r.withScanTx(ctx, func(tx *sql.Tx) error {
			if _, scanErr := tx.ExecContext(ctx, queries.EnableReaperScan); scanErr != nil {
				return mapOrchestratorDBError(scanErr)
			}
			return collectAwaitingRuns(ctx, tx, olderThan, limit, &runs)
		})
		return runs, err
	})
}

func collectAwaitingRuns(ctx context.Context, tx *sql.Tx, olderThan time.Time, limit int, out *[]contracts.DeploymentRun) error {
	rows, queryErr := tx.QueryContext(ctx, queries.ListRunsAwaitingOutcome, olderThan.UTC(), limit)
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

func setOrchestratorDBAttrs(ctx context.Context, op, table, tenantID string) {
	instrument.SetAttrs(ctx,
		attribute.String("db.system", "postgresql"),
		attribute.String("db.operation", op),
		attribute.String("db.sql.table", table),
		attribute.String("tenant.id", tenantID),
	)
}

type runPage struct {
	tenantID, afterID string
	limit             int
}

func queryAndCollectRuns(ctx context.Context, tx *sql.Tx, page runPage, out *[]contracts.DeploymentRun) error {
	rows, queryErr := tx.QueryContext(ctx, queries.ListDeploymentRunsByTenant, page.tenantID, page.afterID, page.limit)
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

func (r *PostgresOrchestratorRepository) execStepResultTx(ctx context.Context, tx *sql.Tx, rec contracts.StepResultRecord) error {
	now := time.Now().UTC()
	outJSON := string(rec.OutputJSON)
	if outJSON == "" {
		outJSON = "{}"
	}
	_, err := tx.ExecContext(ctx, queries.InsertStepResult,
		rec.ID, rec.TenantID, rec.StepKey, rec.StepContract, rec.OutcomeClass,
		rec.Succeeded, outJSON, rec.FencingToken, now, now.Add(r.stepResultRetention), rec.Reason)
	return mapOrchestratorDBError(err)
}

func (r *PostgresOrchestratorRepository) SaveStepResult(ctx context.Context, rec contracts.StepResultRecord) error {
	return instrument.ClientSpan(ctx, "db.insert step_results", func(ctx context.Context) error {
		setOrchestratorDBAttrs(ctx, "INSERT", "deployment_orchestrator.step_results", rec.TenantID)
		return r.withTenantTx(ctx, rec.TenantID, func(tx *sql.Tx) error {
			return r.execStepResultTx(ctx, tx, rec)
		})
	})
}

func (r *PostgresOrchestratorRepository) FindStepResult(ctx context.Context, tenantID string, stepKey string) (*orchestration.StepOutcome, error) {
	return instrument.ClientSpanResult(ctx, "db.select step_results", func(ctx context.Context) (*orchestration.StepOutcome, error) {
		setOrchestratorDBAttrs(ctx, "SELECT", "deployment_orchestrator.step_results", tenantID)
		var out *orchestration.StepOutcome
		err := r.withTenantTx(ctx, tenantID, func(tx *sql.Tx) error {
			res, scanErr := scanStepResultRow(ctx, tx, tenantID, stepKey)
			out = res
			return scanErr
		})
		if err != nil {
			return nil, err
		}
		return out, nil
	})
}

func scanStepResultRow(ctx context.Context, tx *sql.Tx, tenantID, stepKey string) (*orchestration.StepOutcome, error) {
	var id, tID, sKey, sContract, class, reason string
	var outRaw []byte
	var token int64
	var out orchestration.StepOutcome
	scanErr := tx.QueryRowContext(ctx, queries.SelectStepResultByKey, tenantID, stepKey).Scan(
		&id, &tID, &sKey, &sContract, &class, &out.Succeeded, &outRaw, &token, &reason)
	if errors.Is(scanErr, sql.ErrNoRows) {
		return nil, nil
	}
	if scanErr != nil {
		return nil, mapOrchestratorDBError(scanErr)
	}
	out.Class = orchestration.FailureClass(class)
	out.Output = outRaw
	out.Reason = reason
	return &out, nil
}

func (r *PostgresOrchestratorRepository) SaveOutcomeAndOutbox(ctx context.Context, outcome contracts.ProcessOutcomeRecord, event contracts.OutboxEventRecord) error {
	return instrument.ClientSpan(ctx, "db.insert process_outcome_and_outbox", func(ctx context.Context) error {
		setOrchestratorDBAttrs(ctx, "INSERT", "deployment_orchestrator.process_outcome", outcome.TenantID)
		stagesBytes, err := json.Marshal(outcome.Stages)
		if err != nil {
			return sharedErrors.NewInternalError(err.Error())
		}
		return r.withTenantTx(ctx, outcome.TenantID, func(tx *sql.Tx) error {
			return execOutcomeAndOutboxTx(ctx, tx, outcome, event, string(stagesBytes))
		})
	})
}

func (r *PostgresOrchestratorRepository) SaveRunOutcomeAndOutbox(
	ctx context.Context, run contracts.DeploymentRun, outcome contracts.ProcessOutcomeRecord,
	event contracts.OutboxEventRecord, stepRec *contracts.StepResultRecord,
) error {
	return instrument.ClientSpan(ctx, "db.tx run_outcome_and_outbox", func(ctx context.Context) error {
		setOrchestratorDBAttrs(ctx, "UPDATE", "deployment_orchestrator.deployment_runs", run.TenantID)
		runStages, err := json.Marshal(run.Stages)
		if err != nil {
			return sharedErrors.NewInternalError(err.Error())
		}
		outStages, err := json.Marshal(outcome.Stages)
		if err != nil {
			return sharedErrors.NewInternalError(err.Error())
		}
		return r.withTenantTx(ctx, run.TenantID, func(tx *sql.Tx) error {
			if err := execOutcomeAndOutboxTx(ctx, tx, outcome, event, string(outStages)); err != nil {
				return err
			}
			if err := persistRunAndTransition(ctx, tx, run, string(runStages)); err != nil {
				return err
			}
			if stepRec != nil && stepRec.StepKey != "" {
				return r.execStepResultTx(ctx, tx, *stepRec)
			}
			return nil
		})
	})
}

func execOutcomeAndOutboxTx(ctx context.Context, tx *sql.Tx, outcome contracts.ProcessOutcomeRecord, event contracts.OutboxEventRecord, stagesJSON string) error {
	res, execErr := tx.ExecContext(ctx, queries.InsertProcessOutcome,
		outcome.ID, outcome.TenantID, outcome.ProcessID, outcome.InstanceID, outcome.RunID,
		outcome.Outcome, outcome.Reason, outcome.EndpointURL, stagesJSON, outcome.RecordedAt.UTC())
	if execErr != nil {
		return mapOrchestratorDBError(execErr)
	}
	if affected, _ := res.RowsAffected(); affected == 0 {
		return nil
	}
	_, outboxErr := tx.ExecContext(ctx, queries.InsertOutboxEvent,
		event.ID, event.TenantID, event.AggregateID, event.EventType,
		event.SchemaVersion, event.Visibility, string(event.PayloadJSON), event.OccurredAt.UTC())
	if outboxErr == nil {
		outboxAppended(ctx, event)
	}
	return mapOrchestratorDBError(outboxErr)
}

func (r *PostgresOrchestratorRepository) ListOutboxEvents(ctx context.Context, tenantID string) ([]contracts.OutboxEventRecord, error) {
	return instrument.ClientSpanResult(ctx, "db.select outbox", func(ctx context.Context) ([]contracts.OutboxEventRecord, error) {
		setOrchestratorDBAttrs(ctx, "SELECT", "deployment_orchestrator.outbox", tenantID)
		out := make([]contracts.OutboxEventRecord, 0)
		err := r.withTenantTx(ctx, tenantID, func(tx *sql.Tx) error {
			return collectOutboxRows(ctx, tx, tenantID, &out)
		})
		if err != nil {
			return nil, err
		}
		return out, nil
	})
}

func collectOutboxRows(ctx context.Context, tx *sql.Tx, tenantID string, out *[]contracts.OutboxEventRecord) error {
	rows, err := tx.QueryContext(ctx, queries.SelectOutboxEventsByTenant, tenantID)
	if err != nil {
		return mapOrchestratorDBError(err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var rec contracts.OutboxEventRecord
		var payloadRaw []byte
		if scanErr := rows.Scan(&rec.ID, &rec.TenantID, &rec.AggregateID, &rec.EventType,
			&rec.SchemaVersion, &rec.Visibility, &payloadRaw, &rec.OccurredAt); scanErr != nil {
			return mapOrchestratorDBError(scanErr)
		}
		rec.PayloadJSON = payloadRaw
		*out = append(*out, rec)
	}
	return mapOrchestratorDBError(rows.Err())
}
