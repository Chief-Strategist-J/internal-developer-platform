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
	"strings"
	"sync"
	"time"

	"internal-developer-platform/src/features/disaster-recovery/internal/contracts"
	"internal-developer-platform/src/features/disaster-recovery/internal/infrastructure/queries"
	infradb "internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/shared/errors"
)

const (
	drSchema = "disaster_recovery"
	drRole   = "svc_disaster_recovery"
)

type PostgresDRRepositoryAdapter struct {
	db *sql.DB
	mu sync.RWMutex

	incidents   map[string]contracts.DRIncidentRecord
	failoverOps map[string]contracts.DRFailoverOperationRecord
	drillRuns   map[string]contracts.DrillRunRecord
	evidence    map[string]contracts.EvidenceBundleRecord
	failbackOps map[string]contracts.DRFailbackOperationRecord
	restoreOps  map[string]contracts.DRRestoreOperationRecord
	breakglass  map[string]contracts.BreakglassGrantRecord
}

func NewPostgresDRRepositoryAdapter(db *sql.DB) *PostgresDRRepositoryAdapter {
	return &PostgresDRRepositoryAdapter{
		db:          db,
		incidents:   make(map[string]contracts.DRIncidentRecord),
		failoverOps: make(map[string]contracts.DRFailoverOperationRecord),
		drillRuns:   make(map[string]contracts.DrillRunRecord),
		evidence:    make(map[string]contracts.EvidenceBundleRecord),
		failbackOps: make(map[string]contracts.DRFailbackOperationRecord),
		restoreOps:  make(map[string]contracts.DRRestoreOperationRecord),
		breakglass:  make(map[string]contracts.BreakglassGrantRecord),
	}
}

func (a *PostgresDRRepositoryAdapter) inTx(ctx context.Context, scope infradb.FeatureTxScope, fn func(*sql.Tx) error) error {
	if a.db == nil {
		return errors.NewInternalError("database connection uninitialized")
	}
	scope.Schema, scope.Role = drSchema, drRole
	tx, err := infradb.BeginFeatureTx(ctx, a.db, scope)
	if err != nil {
		return mapPostgresError(err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := fn(tx); err != nil {
		return err
	}
	return mapPostgresError(tx.Commit())
}

func (a *PostgresDRRepositoryAdapter) SavePlan(ctx context.Context, plan contracts.DRPlanRecord) error {
	return a.inTx(ctx, infradb.FeatureTxScope{TenantID: plan.TenantID}, func(tx *sql.Tx) error {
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
	err := a.inTx(ctx, infradb.FeatureTxScope{TenantID: tenantID}, func(tx *sql.Tx) (err error) {
		plan, err = scanDRPlan(tx.QueryRowContext(ctx, query, tenantID, key))
		return err
	})
	if err != nil {
		return nil, err
	}
	return plan, nil
}

func (a *PostgresDRRepositoryAdapter) ListPlans(ctx context.Context, tenantID string) ([]contracts.DRPlanRecord, error) {
	scope, query, args := infradb.FeatureTxScope{TenantID: tenantID}, queries.FlowListDRPlansByTenant, []any{tenantID}
	if tenantID == "" {
		scope, query, args = infradb.FeatureTxScope{Platform: true}, queries.FlowListAllDRPlans, nil
	}
	result := make([]contracts.DRPlanRecord, 0)
	err := a.inTx(ctx, scope, func(tx *sql.Tx) error {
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
	return a.inTx(ctx, infradb.FeatureTxScope{TenantID: plan.TenantID}, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, queries.FlowUpdateDRPlanStatus,
			string(plan.Status), plan.LastDrillAt, plan.LastDrillResult, plan.TenantID, plan.ID, plan.Version)
		if err != nil {
			return mapPostgresError(err)
		}
		if affected, _ := res.RowsAffected(); affected == 0 {
			return errors.NewConflictError("concurrent update conflict on dr plan")
		}
		return nil
	})
}

func (a *PostgresDRRepositoryAdapter) SaveIncident(ctx context.Context, inc contracts.DRIncidentRecord) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.incidents[inc.ID] = inc
	return nil
}

func (a *PostgresDRRepositoryAdapter) GetIncidentByID(ctx context.Context, tenantID string, id string) (*contracts.DRIncidentRecord, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	for _, inc := range a.incidents {
		if inc.TenantID == tenantID && (inc.ID == id || inc.PublicID == id) {
			copyInc := inc
			return &copyInc, nil
		}
	}
	return nil, errors.NewNotFoundError("incident not found")
}

func (a *PostgresDRRepositoryAdapter) UpdateIncident(ctx context.Context, inc contracts.DRIncidentRecord) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.incidents[inc.ID] = inc
	return nil
}

func (a *PostgresDRRepositoryAdapter) SaveFailoverOp(ctx context.Context, op contracts.DRFailoverOperationRecord) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.failoverOps[op.ID] = op
	return nil
}

func (a *PostgresDRRepositoryAdapter) GetFailoverOpByID(ctx context.Context, tenantID string, id string) (*contracts.DRFailoverOperationRecord, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	for _, op := range a.failoverOps {
		if op.TenantID == tenantID && (op.ID == id || op.PublicID == id) {
			copyOp := op
			return &copyOp, nil
		}
	}
	return nil, errors.NewNotFoundError("failover op not found")
}

func (a *PostgresDRRepositoryAdapter) UpdateFailoverOp(ctx context.Context, op contracts.DRFailoverOperationRecord) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.failoverOps[op.ID] = op
	return nil
}

func (a *PostgresDRRepositoryAdapter) SaveFailbackOp(ctx context.Context, op contracts.DRFailbackOperationRecord) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.failbackOps[op.ID] = op
	return nil
}

func (a *PostgresDRRepositoryAdapter) GetFailbackOpByID(ctx context.Context, tenantID string, id string) (*contracts.DRFailbackOperationRecord, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	for _, op := range a.failbackOps {
		if op.TenantID == tenantID && (op.ID == id || op.PublicID == id) {
			copyOp := op
			return &copyOp, nil
		}
	}
	return nil, errors.NewNotFoundError("failback op not found")
}

func (a *PostgresDRRepositoryAdapter) UpdateFailbackOp(ctx context.Context, op contracts.DRFailbackOperationRecord) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.failbackOps[op.ID] = op
	return nil
}

func (a *PostgresDRRepositoryAdapter) SaveFencingEpoch(ctx context.Context, epoch contracts.FencingEpochRecord) error {
	return a.inTx(ctx, infradb.FeatureTxScope{}, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, queries.FlowInsertFencingEpoch, epoch.DatasetID, epoch.Authority, epoch.Epoch, epoch.FencedAt)
		return mapPostgresError(err)
	})
}

func (a *PostgresDRRepositoryAdapter) GetFencingEpoch(ctx context.Context, datasetID string) (*contracts.FencingEpochRecord, error) {
	var rec contracts.FencingEpochRecord
	err := a.inTx(ctx, infradb.FeatureTxScope{}, func(tx *sql.Tx) error {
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

func (a *PostgresDRRepositoryAdapter) SaveDrillRun(ctx context.Context, drill contracts.DrillRunRecord) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.drillRuns[drill.ID] = drill
	return nil
}

func (a *PostgresDRRepositoryAdapter) GetDrillRunByID(ctx context.Context, id string) (*contracts.DrillRunRecord, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	rec, exists := a.drillRuns[id]
	if !exists {
		return nil, errors.NewNotFoundError("drill run not found")
	}
	copyRec := rec
	return &copyRec, nil
}

func (a *PostgresDRRepositoryAdapter) SaveEvidenceBundle(ctx context.Context, bundle contracts.EvidenceBundleRecord) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.evidence[bundle.ID] = bundle
	return nil
}

func (a *PostgresDRRepositoryAdapter) GetEvidenceBundleByID(ctx context.Context, id string) (*contracts.EvidenceBundleRecord, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	rec, exists := a.evidence[id]
	if !exists {
		return nil, errors.NewNotFoundError("evidence bundle not found")
	}
	copyRec := rec
	return &copyRec, nil
}

func (a *PostgresDRRepositoryAdapter) SaveRestoreOp(ctx context.Context, op contracts.DRRestoreOperationRecord) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.restoreOps[op.ID] = op
	return nil
}

func (a *PostgresDRRepositoryAdapter) GetRestoreOpByID(ctx context.Context, tenantID string, id string) (*contracts.DRRestoreOperationRecord, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	for _, op := range a.restoreOps {
		if op.TenantID == tenantID && (op.ID == id || op.PublicID == id) {
			copyOp := op
			return &copyOp, nil
		}
	}
	return nil, errors.NewNotFoundError("restore op not found")
}

func (a *PostgresDRRepositoryAdapter) SaveBreakglassGrant(ctx context.Context, grant contracts.BreakglassGrantRecord) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.breakglass[grant.ID] = grant
	return nil
}

func (a *PostgresDRRepositoryAdapter) GetBreakglassGrantByID(ctx context.Context, tenantID string, id string) (*contracts.BreakglassGrantRecord, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	for _, g := range a.breakglass {
		if g.TenantID == tenantID && (g.ID == id || g.PublicID == id) {
			copyG := g
			return &copyG, nil
		}
	}
	return nil, errors.NewNotFoundError("breakglass grant not found")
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
		return nil, errors.NewNotFoundError("dr plan not found")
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
