/*
ALGORITHM & ARCHITECTURE BLUEPRINT: POSTGRESQL DISASTER RECOVERY REPOSITORY ADAPTER

1. Persistence Flow Execution:
  - Implements DRPlanStorePort backed by PostgreSQL 18 / AlloyDB.
  - Enforces the 5-identifier roles contract: id (surrogate), public_id (external), tenant_id (scope),
    source + external_id (natural key), and correlation_id (causation trace).
  - Validates entity boundary prerequisites before issuing parameterized SQL statements.
  - Maps database rows to strongly typed DRPlanRecord domain entities.
  - Integrates W3C distributed tracing with standard OpenTelemetry db.system attributes.

2. Invariants:
  - Zero inline comments inside method bodies.
  - Zero raw SQL queries; all statements reference queries.FLOW_* constants.
  - Every statement runs as svc_disaster_recovery with a transaction-local tenant, so row level security applies.
*/
package adapters

import (
	"context"
	"database/sql"
	"encoding/json"
	stderrors "errors"
	"fmt"
	"internal-developer-platform/src/infra/effect"
	"strings"
	"time"

	"github.com/lib/pq"
	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/disaster-recovery/internal/contracts"
	"internal-developer-platform/src/features/disaster-recovery/internal/infrastructure/queries"
	infradb "internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/errors"
)

const (
	drSchema = "disaster_recovery"
	drRole   = "svc_disaster_recovery"

	attrDBQueryText = "db.query.text"
)

type PostgresDRRepositoryAdapter struct {
	db *sql.DB
}

func NewPostgresDRRepositoryAdapter(db *sql.DB) *PostgresDRRepositoryAdapter {
	return &PostgresDRRepositoryAdapter{db: db}
}

func (a *PostgresDRRepositoryAdapter) inTx(ctx context.Context, query string, scope infradb.FeatureTxScope, fn func(*sql.Tx) error) error {
	name := contracts.SpanRepository + strings.TrimPrefix(queries.SpanNames[query], "db.")
	noRows := false
	err := instrument.SpanWithDepth(ctx, name, instrument.D2, func(repoCtx context.Context) error {
		return instrument.ClientSpan(repoCtx, queries.SpanNames[query], func(spanCtx context.Context) error {
			err := a.runTx(spanCtx, scope, fn)
			if err == sql.ErrNoRows {
				noRows = true
				return nil
			}
			return mapPostgresError(err)
		}, attribute.String(attrDBQueryText, query))
	})
	if noRows {
		return sql.ErrNoRows
	}
	return err
}

func (a *PostgresDRRepositoryAdapter) runTx(ctx context.Context, scope infradb.FeatureTxScope, fn func(*sql.Tx) error) error {
	if a.db == nil {
		return errors.NewInternalError("database connection uninitialized")
	}
	scope.Schema, scope.Role = drSchema, drRole
	tx, err := infradb.BeginFeatureTx(ctx, a.db, scope)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := fn(tx); err != nil {
		return err
	}
	return effect.Commit(ctx, tx)
}

func (a *PostgresDRRepositoryAdapter) SavePlan(ctx context.Context, plan contracts.DRPlanRecord) error {
	return a.inTx(ctx, queries.FlowInsertDRPlan, infradb.FeatureTxScope{TenantID: plan.TenantID}, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, queries.FlowInsertDRPlan,
			plan.ID, plan.PublicID, plan.TenantID, plan.Source, plan.ExternalID, plan.CorrelationID,
			plan.PlanName, plan.IncidentTier, plan.PrimaryRegion, plan.DRRegion, string(plan.Topology),
			plan.TargetRTOSeconds, plan.TargetRPOSeconds, string(plan.Status), string(plan.DataStoreType),
			string(plan.SecretSyncSource), plan.PrimaryClusterID, plan.DRClusterID,
			plan.IdempotencyKey, plan.Version, plan.CreatedAt, plan.UpdatedAt,
		)
		if err != nil {
			return mapPostgresError(err)
		}
		return nil
	})
}

func (a *PostgresDRRepositoryAdapter) GetPlanByID(ctx context.Context, tenantID string, id string) (*contracts.DRPlanRecord, error) {
	return a.getPlan(ctx, queries.FlowSelectDRPlanByID, tenantID, id)
}

func (a *PostgresDRRepositoryAdapter) GetPlanByIdempotencyKey(ctx context.Context, tenantID string, key string) (*contracts.DRPlanRecord, error) {
	return a.getPlan(ctx, queries.FlowSelectDRPlanByIdempotencyKey, tenantID, key)
}

func (a *PostgresDRRepositoryAdapter) getPlan(ctx context.Context, query, tenantID, key string) (*contracts.DRPlanRecord, error) {
	var plan *contracts.DRPlanRecord
	err := a.inTx(ctx, query, infradb.FeatureTxScope{TenantID: tenantID}, func(tx *sql.Tx) (err error) {
		plan, err = scanDRPlan(tx.QueryRowContext(ctx, query, tenantID, key))
		return err
	})
	if err == sql.ErrNoRows {
		return nil, errors.NewNotFoundError("dr plan not found")
	}
	if err != nil {
		return nil, err
	}
	return plan, nil
}

func (a *PostgresDRRepositoryAdapter) ListPlans(ctx context.Context, tenantID string) ([]contracts.DRPlanRecord, error) {
	if tenantID == "" {
		return a.queryPlans(ctx, infradb.FeatureTxScope{Platform: true}, queries.FlowListAllDRPlans)
	}
	return a.queryPlans(ctx, infradb.FeatureTxScope{TenantID: tenantID}, queries.FlowListDRPlansByTenant, tenantID)
}

func (a *PostgresDRRepositoryAdapter) PagePlans(ctx context.Context, tenantID, lastID string, limit int) ([]contracts.DRPlanRecord, error) {
	return a.queryPlans(ctx, infradb.FeatureTxScope{TenantID: tenantID}, queries.FlowPageDRPlansByTenant, tenantID, lastID, limit)
}

func (a *PostgresDRRepositoryAdapter) queryPlans(ctx context.Context, scope infradb.FeatureTxScope, query string, args ...any) ([]contracts.DRPlanRecord, error) {
	result := make([]contracts.DRPlanRecord, 0)
	err := a.inTx(ctx, query, scope, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, query, args...)
		if err != nil {
			return mapPostgresError(err)
		}
		defer rows.Close()
		for rows.Next() {
			plan, err := scanDRPlan(rows)
			if err != nil {
				return mapPostgresError(err)
			}
			result = append(result, *plan)
		}
		return mapPostgresError(rows.Err())
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func mapPostgresError(err error) error {
	if err == nil {
		return nil
	}
	var appErr *errors.ApplicationError
	if stderrors.As(err, &appErr) {
		return err
	}
	mapped := classifyPostgresError(err)
	return instrument.Originate(observability.ErrorKind(mapped), mapped)
}

func classifyPostgresError(err error) error {
	var pqErr *pq.Error
	if stderrors.As(err, &pqErr) {
		switch pqErr.Code {
		case "22P02":
			return errors.NewValidationError("invalid UUID format for tenantId or resource identifier")
		case "23505":
			return errors.NewConflictError("resource already exists")
		case "23503":
			return errors.NewNotFoundError("referenced resource does not exist")
		case "23514", "23P01", "23502":
			return errors.NewValidationError("constraint validation failed")
		case "57014":
			return errors.NewDeadlineExceededError("storage statement deadline exceeded")
		case "40001", "40P01", "25006", "53300":
			return errors.NewDownstreamUnavailableError("storage temporarily unavailable")
		}
		if strings.HasPrefix(string(pqErr.Code), "08") || strings.HasPrefix(string(pqErr.Code), "53") {
			return errors.NewDownstreamUnavailableError("storage dependency unavailable")
		}
	}
	msg := err.Error()
	if strings.Contains(msg, "22P02") || strings.Contains(msg, "invalid input syntax for type uuid") {
		return errors.NewValidationError("invalid UUID format for tenantId or resource identifier")
	}
	if strings.Contains(msg, "23505") {
		return errors.NewConflictError("resource already exists")
	}
	return errors.NewInternalError("database operation failed")
}

func (a *PostgresDRRepositoryAdapter) UpdatePlan(ctx context.Context, plan contracts.DRPlanRecord) error {
	return a.inTx(ctx, queries.FlowUpdateDRPlanStatus, infradb.FeatureTxScope{TenantID: plan.TenantID}, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, queries.FlowUpdateDRPlanStatus,
			string(plan.Status), plan.LastDrillAt, plan.LastDrillResult, plan.TenantID, plan.ID, plan.Version)
		if err != nil {
			return mapPostgresError(err)
		}
		affected, err := res.RowsAffected()
		if err != nil {
			return mapPostgresError(err)
		}
		if affected == 0 {
			return errors.NewConflictError("concurrent update conflict on dr plan")
		}
		return nil
	})
}

func (a *PostgresDRRepositoryAdapter) SaveFencingEpoch(ctx context.Context, epoch contracts.FencingEpochRecord) error {
	return a.inTx(ctx, queries.FlowInsertFencingEpoch, infradb.FeatureTxScope{Platform: true}, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, queries.FlowInsertFencingEpoch, epoch.DatasetID, epoch.Authority, epoch.Epoch, epoch.FencedAt)
		return mapPostgresError(err)
	})
}

func (a *PostgresDRRepositoryAdapter) GetFencingEpoch(ctx context.Context, datasetID string) (*contracts.FencingEpochRecord, error) {
	var rec contracts.FencingEpochRecord
	err := a.inTx(ctx, queries.FlowSelectFencingEpoch, infradb.FeatureTxScope{Platform: true}, func(tx *sql.Tx) error {
		return tx.QueryRowContext(ctx, queries.FlowSelectFencingEpoch, datasetID).Scan(&rec.DatasetID, &rec.Authority, &rec.Epoch, &rec.FencedAt)
	})
	if err == sql.ErrNoRows {
		return &contracts.FencingEpochRecord{
			DatasetID: datasetID,
			Authority: "PRIMARY",
			Epoch:     0,
			FencedAt:  time.Now().UTC(),
		}, nil
	}
	if err != nil {
		return nil, mapPostgresError(err)
	}
	return &rec, nil
}

func (a *PostgresDRRepositoryAdapter) IncrementFencingEpoch(ctx context.Context, datasetID string, authority string) (*contracts.FencingEpochRecord, error) {
	existing, err := a.GetFencingEpoch(ctx, datasetID)
	if err != nil {
		return nil, err
	}
	next := contracts.FencingEpochRecord{
		DatasetID: datasetID,
		Authority: authority,
		Epoch:     existing.Epoch + 1,
		FencedAt:  time.Now().UTC(),
	}
	if err := a.SaveFencingEpoch(ctx, next); err != nil {
		return nil, err
	}
	return &next, nil
}

func nullableText(v string) any {
	if v == "" {
		return nil
	}
	return v
}

func marshalJSON(v any) ([]byte, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, instrument.Originate("internal", fmt.Errorf("%w: %w", errors.NewInternalError("failed to encode dr record"), err))
	}
	return raw, nil
}

func (a *PostgresDRRepositoryAdapter) exec(ctx context.Context, scope infradb.FeatureTxScope, query string, args ...any) (int64, error) {
	var affected int64
	err := a.inTx(ctx, query, scope, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, query, args...)
		if err != nil {
			return mapPostgresError(err)
		}
		affected, err = res.RowsAffected()
		return mapPostgresError(err)
	})
	return affected, err
}

func (a *PostgresDRRepositoryAdapter) execOne(ctx context.Context, scope infradb.FeatureTxScope, notFound string, query string, args ...any) error {
	affected, err := a.exec(ctx, scope, query, args...)
	if err != nil {
		return err
	}
	if affected == 0 {
		return errors.NewNotFoundError(notFound)
	}
	return nil
}

type rowQuery struct {
	scope    infradb.FeatureTxScope
	notFound string
	query    string
	args     []any
	scan     func(scanner) error
}

func (a *PostgresDRRepositoryAdapter) queryRow(ctx context.Context, q rowQuery) error {
	err := a.inTx(ctx, q.query, q.scope, func(tx *sql.Tx) error {
		return q.scan(tx.QueryRowContext(ctx, q.query, q.args...))
	})
	if err == sql.ErrNoRows {
		return errors.NewNotFoundError(q.notFound)
	}
	return err
}

func (a *PostgresDRRepositoryAdapter) SaveIncident(ctx context.Context, inc contracts.DRIncidentRecord) error {
	links, err := marshalJSON(inc.EvidenceLinks)
	if err != nil {
		return err
	}
	_, err = a.exec(ctx, infradb.FeatureTxScope{TenantID: inc.TenantID}, queries.FlowInsertIncident,
		inc.ID, inc.PublicID, inc.TenantID, inc.PlanID, string(inc.Scope), inc.DeclaredBy,
		nullableText(inc.SecondApprover), links, inc.State, inc.CreatedAt)
	return err
}

func (a *PostgresDRRepositoryAdapter) GetIncidentByID(ctx context.Context, tenantID string, id string) (*contracts.DRIncidentRecord, error) {
	var inc contracts.DRIncidentRecord
	err := a.queryRow(ctx, rowQuery{scope: infradb.FeatureTxScope{TenantID: tenantID}, notFound: "incident not found", query: queries.FlowSelectIncidentByID, args: []any{tenantID, id}, scan: func(s scanner) error {
		var scope string
		var approver sql.NullString
		var links []byte
		if err := s.Scan(&inc.ID, &inc.PublicID, &inc.TenantID, &inc.PlanID, &scope, &inc.DeclaredBy, &approver, &links, &inc.State, &inc.CreatedAt); err != nil {
			return err
		}
		inc.Scope, inc.SecondApprover = contracts.DisasterScope(scope), approver.String
		return json.Unmarshal(links, &inc.EvidenceLinks)
	}})
	if err != nil {
		return nil, mapScanError(err)
	}
	return &inc, nil
}

func (a *PostgresDRRepositoryAdapter) UpdateIncident(ctx context.Context, inc contracts.DRIncidentRecord) error {
	return a.changeOp(ctx, inc.TenantID, "incident is already approved", queries.FlowUpdateIncidentState,
		inc.State, nullableText(inc.SecondApprover), inc.TenantID, inc.ID)
}

func (a *PostgresDRRepositoryAdapter) SaveFailoverOp(ctx context.Context, op contracts.DRFailoverOperationRecord) error {
	steps, err := marshalJSON(op.StepResults)
	if err != nil {
		return err
	}
	_, err = a.exec(ctx, infradb.FeatureTxScope{TenantID: op.TenantID}, queries.FlowInsertFailoverOp,
		op.ID, op.PublicID, op.TenantID, op.PlanID, op.IncidentID, string(op.Mode), op.Initiator,
		nullableText(op.Approver), string(op.State), op.ProjectedRPO, op.MeasuredRTO, steps, op.CreatedAt, op.UpdatedAt)
	return err
}

func (a *PostgresDRRepositoryAdapter) GetFailoverOpByID(ctx context.Context, tenantID string, id string) (*contracts.DRFailoverOperationRecord, error) {
	var op contracts.DRFailoverOperationRecord
	err := a.queryRow(ctx, rowQuery{scope: infradb.FeatureTxScope{TenantID: tenantID}, notFound: "failover op not found", query: queries.FlowSelectFailoverOpByID, args: []any{tenantID, id}, scan: func(s scanner) error {
		var mode, state string
		var approver sql.NullString
		var steps []byte
		if err := s.Scan(&op.ID, &op.PublicID, &op.TenantID, &op.PlanID, &op.IncidentID, &mode, &op.Initiator, &approver,
			&state, &op.ProjectedRPO, &op.MeasuredRTO, &steps, &op.CreatedAt, &op.UpdatedAt); err != nil {
			return err
		}
		op.Mode, op.State, op.Approver = contracts.FailoverMode(mode), contracts.DRPlanStatus(state), approver.String
		return json.Unmarshal(steps, &op.StepResults)
	}})
	if err != nil {
		return nil, mapScanError(err)
	}
	return &op, nil
}

func (a *PostgresDRRepositoryAdapter) ClaimFailoverOp(ctx context.Context, op contracts.DRFailoverOperationRecord) error {
	return a.changeOp(ctx, op.TenantID, "failover is already approved or no longer declared", queries.FlowClaimFailoverOp,
		op.Approver, op.UpdatedAt, op.TenantID, op.ID)
}

func (a *PostgresDRRepositoryAdapter) AbortFailoverOp(ctx context.Context, op contracts.DRFailoverOperationRecord) error {
	steps, err := marshalJSON(op.StepResults)
	if err != nil {
		return err
	}
	return a.changeOp(ctx, op.TenantID, "failover can no longer be aborted", queries.FlowAbortFailoverOp,
		string(op.State), steps, op.UpdatedAt, op.TenantID, op.ID)
}

func (a *PostgresDRRepositoryAdapter) changeOp(ctx context.Context, tenantID, conflict, query string, args ...any) error {
	affected, err := a.exec(ctx, infradb.FeatureTxScope{TenantID: tenantID}, query, args...)
	if err != nil || affected > 0 {
		return err
	}
	return errors.NewConflictError(conflict)
}

func (a *PostgresDRRepositoryAdapter) UpdateFailoverOp(ctx context.Context, op contracts.DRFailoverOperationRecord) error {
	steps, err := marshalJSON(op.StepResults)
	if err != nil {
		return err
	}
	return a.changeOp(ctx, op.TenantID, "failover is already finished", queries.FlowUpdateFailoverOp,
		nullableText(op.Approver), string(op.State), op.ProjectedRPO, op.MeasuredRTO, steps, op.UpdatedAt, op.TenantID, op.ID)
}

func (a *PostgresDRRepositoryAdapter) SaveFailbackOp(ctx context.Context, op contracts.DRFailbackOperationRecord) error {
	steps, err := marshalJSON(op.StepResults)
	if err != nil {
		return err
	}
	_, err = a.exec(ctx, infradb.FeatureTxScope{TenantID: op.TenantID}, queries.FlowInsertFailbackOp,
		op.ID, op.PublicID, op.TenantID, op.PlanID, op.Initiator, op.Approver, string(op.State), steps, op.CreatedAt, op.UpdatedAt)
	return err
}

func (a *PostgresDRRepositoryAdapter) GetFailbackOpByID(ctx context.Context, tenantID string, id string) (*contracts.DRFailbackOperationRecord, error) {
	var op contracts.DRFailbackOperationRecord
	err := a.queryRow(ctx, rowQuery{scope: infradb.FeatureTxScope{TenantID: tenantID}, notFound: "failback op not found", query: queries.FlowSelectFailbackOpByID, args: []any{tenantID, id}, scan: func(s scanner) error {
		var state string
		var steps []byte
		if err := s.Scan(&op.ID, &op.PublicID, &op.TenantID, &op.PlanID, &op.Initiator, &op.Approver, &state, &steps, &op.CreatedAt, &op.UpdatedAt); err != nil {
			return err
		}
		op.State = contracts.DRPlanStatus(state)
		return json.Unmarshal(steps, &op.StepResults)
	}})
	if err != nil {
		return nil, mapScanError(err)
	}
	return &op, nil
}

func (a *PostgresDRRepositoryAdapter) UpdateFailbackOp(ctx context.Context, op contracts.DRFailbackOperationRecord) error {
	steps, err := marshalJSON(op.StepResults)
	if err != nil {
		return err
	}
	return a.execOne(ctx, infradb.FeatureTxScope{TenantID: op.TenantID}, "failback op not found", queries.FlowUpdateFailbackOp,
		string(op.State), steps, op.UpdatedAt, op.TenantID, op.ID)
}

func (a *PostgresDRRepositoryAdapter) SaveDrillRun(ctx context.Context, d contracts.DrillRunRecord) error {
	_, err := a.exec(ctx, infradb.FeatureTxScope{TenantID: d.TenantID}, queries.FlowInsertDrillRun,
		d.ID, d.PublicID, d.TenantID, d.PlanID, d.Scope, d.MeasuredRTOSecs, d.MeasuredRPOSecs,
		d.TargetRTOSecs, d.TargetRPOSecs, d.Passed, d.EvidenceBundleID, d.ExecutedAt)
	return err
}

func (a *PostgresDRRepositoryAdapter) GetDrillRunByID(ctx context.Context, id string) (*contracts.DrillRunRecord, error) {
	var d contracts.DrillRunRecord
	err := a.queryRow(ctx, rowQuery{scope: infradb.FeatureTxScope{Platform: true}, notFound: "drill run not found", query: queries.FlowSelectDrillRunByID, args: []any{id}, scan: func(s scanner) error {
		return s.Scan(&d.ID, &d.PublicID, &d.TenantID, &d.PlanID, &d.Scope, &d.MeasuredRTOSecs, &d.MeasuredRPOSecs,
			&d.TargetRTOSecs, &d.TargetRPOSecs, &d.Passed, &d.EvidenceBundleID, &d.ExecutedAt)
	}})
	if err != nil {
		return nil, mapScanError(err)
	}
	return &d, nil
}

func (a *PostgresDRRepositoryAdapter) SaveEvidenceBundle(ctx context.Context, b contracts.EvidenceBundleRecord) error {
	logs, err := marshalJSON(b.VerificationLogs)
	if err != nil {
		return err
	}
	_, err = a.exec(ctx, infradb.FeatureTxScope{TenantID: b.TenantID}, queries.FlowInsertDrillEvidence,
		b.ID, b.PublicID, b.TenantID, b.DrillRunID, b.PlanID, b.ExecutedBy, b.Scope, b.MeasuredRTOSecs,
		b.MeasuredRPOSecs, b.Passed, logs, b.AuditSinkRegion, b.ChecksumSha256, b.CreatedAt)
	return err
}

func (a *PostgresDRRepositoryAdapter) GetEvidenceBundleByID(ctx context.Context, id string) (*contracts.EvidenceBundleRecord, error) {
	var b contracts.EvidenceBundleRecord
	err := a.queryRow(ctx, rowQuery{scope: infradb.FeatureTxScope{Platform: true}, notFound: "evidence bundle not found", query: queries.FlowSelectDrillEvidenceByID, args: []any{id}, scan: func(s scanner) error {
		var logs []byte
		if err := s.Scan(&b.ID, &b.PublicID, &b.TenantID, &b.DrillRunID, &b.PlanID, &b.ExecutedBy, &b.Scope,
			&b.MeasuredRTOSecs, &b.MeasuredRPOSecs, &b.Passed, &logs, &b.AuditSinkRegion, &b.ChecksumSha256, &b.CreatedAt); err != nil {
			return err
		}
		return json.Unmarshal(logs, &b.VerificationLogs)
	}})
	if err != nil {
		return nil, mapScanError(err)
	}
	return &b, nil
}

func (a *PostgresDRRepositoryAdapter) SaveRestoreOp(ctx context.Context, op contracts.DRRestoreOperationRecord) error {
	_, err := a.exec(ctx, infradb.FeatureTxScope{TenantID: op.TenantID}, queries.FlowInsertRestoreOp,
		op.ID, op.PublicID, op.TenantID, op.PlanID, op.BackupID, op.TargetCluster, op.Namespace,
		op.State, op.DataValidated, op.ValidationNote, op.CreatedAt, op.UpdatedAt)
	return err
}

func (a *PostgresDRRepositoryAdapter) GetRestoreOpByID(ctx context.Context, tenantID string, id string) (*contracts.DRRestoreOperationRecord, error) {
	var op contracts.DRRestoreOperationRecord
	err := a.queryRow(ctx, rowQuery{scope: infradb.FeatureTxScope{TenantID: tenantID}, notFound: "restore op not found", query: queries.FlowSelectRestoreOpByID, args: []any{tenantID, id}, scan: func(s scanner) error {
		return s.Scan(&op.ID, &op.PublicID, &op.TenantID, &op.PlanID, &op.BackupID, &op.TargetCluster, &op.Namespace,
			&op.State, &op.DataValidated, &op.ValidationNote, &op.CreatedAt, &op.UpdatedAt)
	}})
	if err != nil {
		return nil, mapScanError(err)
	}
	return &op, nil
}

func (a *PostgresDRRepositoryAdapter) SaveBreakglassGrant(ctx context.Context, g contracts.BreakglassGrantRecord) error {
	_, err := a.exec(ctx, infradb.FeatureTxScope{TenantID: g.TenantID}, queries.FlowInsertBreakglassGrant,
		g.ID, g.PublicID, g.TenantID, g.Requester, g.Approver, g.Role, g.ExpiresAt, g.Justification, g.Active, g.CreatedAt)
	return err
}

func (a *PostgresDRRepositoryAdapter) GetBreakglassGrantByID(ctx context.Context, tenantID string, id string) (*contracts.BreakglassGrantRecord, error) {
	var g contracts.BreakglassGrantRecord
	err := a.queryRow(ctx, rowQuery{scope: infradb.FeatureTxScope{TenantID: tenantID}, notFound: "breakglass grant not found", query: queries.FlowSelectBreakglassGrantByID, args: []any{tenantID, id}, scan: func(s scanner) error {
		return s.Scan(&g.ID, &g.PublicID, &g.TenantID, &g.Requester, &g.Approver, &g.Role, &g.ExpiresAt, &g.Justification, &g.Active, &g.CreatedAt)
	}})
	if err != nil {
		return nil, mapScanError(err)
	}
	return &g, nil
}

func mapScanError(err error) error {
	return mapPostgresError(err)
}

type scanner interface {
	Scan(dest ...interface{}) error
}

func scanDRPlan(s scanner) (*contracts.DRPlanRecord, error) {
	var p contracts.DRPlanRecord
	var top, st, ds, sec string
	var lastDrillAt sql.NullTime
	var lastDrillResult sql.NullString
	err := s.Scan(
		&p.ID, &p.PublicID, &p.TenantID, &p.Source, &p.ExternalID, &p.CorrelationID,
		&p.PlanName, &p.IncidentTier, &p.PrimaryRegion, &p.DRRegion,
		&top, &p.TargetRTOSeconds, &p.TargetRPOSeconds, &st, &ds, &sec,
		&p.PrimaryClusterID, &p.DRClusterID, &lastDrillAt, &lastDrillResult,
		&p.IdempotencyKey, &p.Version, &p.CreatedAt, &p.UpdatedAt,
	)
	if err == sql.ErrNoRows {
		return nil, err
	}
	if err != nil {
		return nil, mapPostgresError(err)
	}
	p.Topology, p.Status = contracts.DRTopology(top), contracts.DRPlanStatus(st)
	p.DataStoreType, p.SecretSyncSource = contracts.DRDataStoreType(ds), contracts.DRSecretSyncSource(sec)
	if lastDrillAt.Valid {
		p.LastDrillAt = &lastDrillAt.Time
	}
	if lastDrillResult.Valid {
		p.LastDrillResult = lastDrillResult.String
	}
	return &p, nil
}
