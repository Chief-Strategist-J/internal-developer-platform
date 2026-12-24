/*
ALGORITHM & ARCHITECTURE BLUEPRINT: POSTGRESQL WORKLOAD REPOSITORY ADAPTER

1. Persistence Flow Execution:
  - Implements WorkloadStorePort backed by PostgreSQL 18.
  - Enforces the 5-identifier roles contract: id (surrogate), public_id (external), tenant_id (scope),
    source + external_id (natural key), and correlation_id (causation trace).
  - Validates entity boundary prerequisites before issuing parameterized SQL statements.
  - Maps database rows to strongly typed WorkloadProvisionRecord domain entities.
  - Integrates W3C distributed tracing with standard OpenTelemetry db.system attributes.

2. Invariants:
  - Zero inline comments inside method bodies.
  - All methods strictly maintain a length <= 25 lines.
  - Zero raw SQL queries; all statements reference queries.FLOW_* constants.
*/
package adapters

import (
	"context"
	"database/sql"
	"encoding/json"
	"internal-developer-platform/src/infra/effect"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/errors"
)

func beginWorkloadFeatureTx(ctx context.Context, pool *sql.DB, tenantID string) (*sql.Tx, error) {
	return db.BeginFeatureTx(ctx, pool, db.FeatureTxScope{Schema: clusterDBSchema, Role: clusterDBRole, TenantID: tenantID})
}

type PostgresWorkloadRepositoryAdapter struct {
	db *sql.DB
}

type rowScanner interface {
	Scan(dest ...any) error
}

func NewPostgresWorkloadRepositoryAdapter(db *sql.DB) *PostgresWorkloadRepositoryAdapter {
	return &PostgresWorkloadRepositoryAdapter{db: db}
}

func (a *PostgresWorkloadRepositoryAdapter) Save(ctx context.Context, record contracts.WorkloadProvisionRecord) error {
	return instrument.ClientSpan(ctx, contracts.SpanDBWorkloadInsert, func(ctx context.Context) error {
		return a.save(ctx, record)
	}, workloadDBAttrs(contracts.DBOpInsert, record.TenantID, record.ID)...)
}

func (a *PostgresWorkloadRepositoryAdapter) save(ctx context.Context, record contracts.WorkloadProvisionRecord) error {
	if record.TenantID == "" || record.ID == "" {
		return errors.NewValidationError("tenantId and id are required")
	}

	args := resolveRecordFields(record)
	tx, err := beginWorkloadFeatureTx(ctx, a.db, record.TenantID)
	if err != nil {
		return instrument.FromExternal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, queries.FLOW_INSERT_WORKLOAD_PROVISION, args...); err != nil {
		return errors.NewConflictError(err.Error())
	}
	return instrument.FromExternal(effect.Commit(ctx, tx))
}

func (a *PostgresWorkloadRepositoryAdapter) GetByID(ctx context.Context, tenantID string, id string) (*contracts.WorkloadProvisionRecord, error) {
	return instrument.ClientSpanResult(ctx, contracts.SpanDBWorkloadSelect, func(ctx context.Context) (*contracts.WorkloadProvisionRecord, error) {
		return a.getByID(ctx, tenantID, id)
	}, workloadDBAttrs(contracts.DBOpSelect, tenantID, id)...)
}

func (a *PostgresWorkloadRepositoryAdapter) getByID(ctx context.Context, tenantID string, id string) (*contracts.WorkloadProvisionRecord, error) {
	if tenantID == "" || id == "" {
		return nil, errors.NewValidationError("tenantId and id are required")
	}
	tx, err := beginWorkloadFeatureTx(ctx, a.db, tenantID)
	if err != nil {
		return nil, instrument.FromExternal(err)
	}
	defer func() { _ = tx.Rollback() }()
	rec, err := scanWorkloadRecord(tx.QueryRowContext(ctx, queries.FLOW_SELECT_WORKLOAD_BY_ID, tenantID, id))
	if err == sql.ErrNoRows {
		return nil, errors.NewNotFoundError("workload provision record not found")
	}
	if err != nil {
		return nil, instrument.FromExternal(err)
	}
	return rec, instrument.FromExternal(effect.Commit(ctx, tx))
}

func (a *PostgresWorkloadRepositoryAdapter) GetByIdempotencyKey(ctx context.Context, tenantID string, key string) (*contracts.WorkloadProvisionRecord, error) {
	return instrument.ClientSpanResult(ctx, contracts.SpanDBWorkloadSelect, func(ctx context.Context) (*contracts.WorkloadProvisionRecord, error) {
		return a.getByIdempotencyKey(ctx, tenantID, key)
	}, workloadDBAttrs(contracts.DBOpSelect, tenantID, "")...)
}

func (a *PostgresWorkloadRepositoryAdapter) getByIdempotencyKey(ctx context.Context, tenantID string, key string) (*contracts.WorkloadProvisionRecord, error) {
	if tenantID == "" || key == "" {
		return nil, errors.NewValidationError("tenantId and key are required")
	}
	tx, err := beginWorkloadFeatureTx(ctx, a.db, tenantID)
	if err != nil {
		return nil, instrument.FromExternal(err)
	}
	defer func() { _ = tx.Rollback() }()
	rec, err := scanWorkloadRecord(tx.QueryRowContext(ctx, queries.FLOW_SELECT_WORKLOAD_BY_IDEMPOTENCY, tenantID, key))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, instrument.FromExternal(err)
	}
	return rec, instrument.FromExternal(effect.Commit(ctx, tx))
}

func (a *PostgresWorkloadRepositoryAdapter) List(ctx context.Context, filter contracts.FilterCriteria) ([]contracts.WorkloadProvisionRecord, error) {
	return instrument.ClientSpanResult(ctx, contracts.SpanDBWorkloadSelect, func(ctx context.Context) ([]contracts.WorkloadProvisionRecord, error) {
		return a.list(ctx, filter)
	}, workloadDBAttrs(contracts.DBOpSelect, filter.TenantID, "")...)
}

func (a *PostgresWorkloadRepositoryAdapter) list(ctx context.Context, filter contracts.FilterCriteria) ([]contracts.WorkloadProvisionRecord, error) {
	if filter.TenantID == "" {
		return nil, errors.NewValidationError("tenantId is required")
	}
	limit, offset := sanitizePagination(filter.Limit, filter.Offset)
	tx, err := beginWorkloadFeatureTx(ctx, a.db, filter.TenantID)
	if err != nil {
		return nil, instrument.FromExternal(err)
	}
	defer func() { _ = tx.Rollback() }()
	rows, err := tx.QueryContext(ctx, queries.FLOW_LIST_WORKLOAD_PROVISIONS, filter.TenantID, limit, offset, filter.LastID)
	if err != nil {
		return nil, instrument.FromExternal(err)
	}
	defer rows.Close()
	out, scanErr := scanWorkloadRows(rows)
	if scanErr != nil {
		return nil, instrument.FromExternal(scanErr)
	}
	return out, instrument.FromExternal(effect.Commit(ctx, tx))
}

func (a *PostgresWorkloadRepositoryAdapter) Update(ctx context.Context, record contracts.WorkloadProvisionRecord) error {
	return instrument.ClientSpan(ctx, contracts.SpanDBWorkloadUpdate, func(ctx context.Context) error {
		return a.update(ctx, record)
	}, workloadDBAttrs(contracts.DBOpUpdate, record.TenantID, record.ID)...)
}

func (a *PostgresWorkloadRepositoryAdapter) update(ctx context.Context, record contracts.WorkloadProvisionRecord) error {
	if record.TenantID == "" || record.ID == "" {
		return errors.NewValidationError("tenantId and id are required")
	}
	tx, err := beginWorkloadFeatureTx(ctx, a.db, record.TenantID)
	if err != nil {
		return instrument.FromExternal(err)
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctx, queries.FLOW_UPDATE_WORKLOAD_PROVISION,
		string(record.Status), record.UpdatedAt, record.TenantID, record.ID, record.Version,
	)
	if err != nil {
		return instrument.FromExternal(err)
	}
	if err := verifyRowsAffected(res); err != nil {
		return err
	}
	return instrument.FromExternal(effect.Commit(ctx, tx))
}

func scanWorkloadRecord(s rowScanner) (*contracts.WorkloadProvisionRecord, error) {
	var rec contracts.WorkloadProvisionRecord
	var strategy string
	var status string
	var tier string
	err := s.Scan(
		&rec.ID, &rec.PublicID, &rec.TenantID, &rec.Source, &rec.ExternalID, &rec.CorrelationID,
		&rec.SpecHash, &rec.ApprovedSpecHash, &rec.ApproverRole,
		&rec.ImagePullPolicy, &rec.BreakglassJustification,
		&rec.ServiceID, &rec.Namespace, &rec.WorkloadName, &rec.CPURequest, &rec.CPULimit,
		&rec.MemoryRequest, &rec.MemoryLimit, &rec.Replicas, &strategy, &status,
		&rec.EnableDataAccessLogs, &rec.AuditDestinationBucket, &rec.AuditRetentionDays, &rec.AuditLockedRetention,
		&rec.OnCallPager, &rec.RunbookURL, &tier,
		&rec.IdempotencyKey, &rec.Version, &rec.CreatedAt, &rec.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	rec.Strategy = contracts.DeploymentStrategy(strategy)
	rec.Status = contracts.WorkloadStatus(status)
	rec.IncidentTier = contracts.IncidentTier(tier)
	return &rec, nil
}

func resolveImagePullPolicy(policy string) string {
	if policy == "" {
		return "IfNotPresent"
	}
	return policy
}

func resolveRecordFields(record contracts.WorkloadProvisionRecord) []interface{} {
	tier := string(record.IncidentTier)
	if tier == "" {
		tier = string(contracts.IncidentTier2)
	}
	return []interface{}{
		record.ID, resolvePublicID(record.PublicID, record.ID), record.TenantID,
		resolveSource(record.Source), resolveExternalID(record.ExternalID, record.ID),
		resolveCorrelationID(record.CorrelationID), record.SpecHash, record.ApprovedSpecHash,
		record.ApproverRole, resolveImagePullPolicy(record.ImagePullPolicy), record.BreakglassJustification,
		record.ServiceID, record.Namespace, record.WorkloadName, record.CPURequest, record.CPULimit,
		record.MemoryRequest, record.MemoryLimit, record.Replicas, resolveStrategy(record.Strategy),
		string(record.Status),
		record.EnableDataAccessLogs, record.AuditDestinationBucket, record.AuditRetentionDays, record.AuditLockedRetention,
		record.OnCallPager, record.RunbookURL, tier,
		record.IdempotencyKey, record.Version, record.CreatedAt, record.UpdatedAt,
	}
}

func scanWorkloadRows(rows *sql.Rows) ([]contracts.WorkloadProvisionRecord, error) {
	var records []contracts.WorkloadProvisionRecord
	for rows.Next() {
		rec, err := scanWorkloadRecord(rows)
		if err != nil {
			return nil, err
		}
		records = append(records, *rec)
	}
	return records, rows.Err()
}

func workloadDBAttrs(op, tenantID, workloadID string) []attribute.KeyValue {
	return []attribute.KeyValue{
		attribute.String(contracts.AttrDBSystem, contracts.DBSystemPostgres),
		attribute.String(contracts.AttrDBOperation, op),
		attribute.String(contracts.AttrDBTenantID, tenantID),
		attribute.String(contracts.AttrDBWorkloadID, workloadID),
	}
}

func resolveStrategy(strategy contracts.DeploymentStrategy) string {
	if strategy == "" {
		return string(contracts.StrategyCanary)
	}
	return string(strategy)
}

func resolvePublicID(publicID, id string) string {
	if publicID != "" {
		return publicID
	}
	clean := strings.ReplaceAll(id, "-", "")
	if len(clean) > 26 {
		clean = clean[:26]
	}
	return "wld_" + clean
}

func resolveSource(source string) string {
	if source != "" {
		return source
	}
	return "api"
}

func resolveExternalID(externalID, id string) string {
	if externalID != "" {
		return externalID
	}
	return id
}

func resolveCorrelationID(correlationID string) string {
	if _, err := uuid.Parse(correlationID); err == nil {
		return correlationID
	}
	return uuid.New().String()
}

const maxFetchRows = 101

func sanitizePagination(limit, offset int) (int, int) {
	if limit <= 0 || limit > maxFetchRows {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}
	return limit, offset
}

func (a *PostgresWorkloadRepositoryAdapter) RecordTimelineEvent(ctx context.Context, event contracts.IncidentTimelineEvent) error {
	return instrument.ClientSpan(ctx, contracts.SpanDBTimelineInsert, func(ctx context.Context) error {
		return a.recordTimelineEvent(ctx, event)
	}, workloadDBAttrs(contracts.DBOpInsert, event.TenantID, event.WorkloadID)...)
}

func (a *PostgresWorkloadRepositoryAdapter) recordTimelineEvent(ctx context.Context, event contracts.IncidentTimelineEvent) error {
	metaJSON, err := json.Marshal(event.Metadata)
	if err != nil {
		return instrument.FromExternal(err)
	}
	createdAt := event.CreatedAt
	if createdAt.IsZero() {
		createdAt = time.Now()
	}
	tx, err := beginWorkloadFeatureTx(ctx, a.db, event.TenantID)
	if err != nil {
		return instrument.FromExternal(err)
	}
	defer func() { _ = tx.Rollback() }()
	_, err = tx.ExecContext(ctx, queries.FLOW_INSERT_INCIDENT_TIMELINE_EVENT, event.ID, event.TenantID, event.WorkloadID, event.EventType, event.Description, event.Actor, string(metaJSON), createdAt)
	if err != nil {
		return instrument.FromExternal(err)
	}
	return instrument.FromExternal(effect.Commit(ctx, tx))
}

func (a *PostgresWorkloadRepositoryAdapter) ListTimelineEvents(ctx context.Context, tenantID string, workloadID string, limit int, offset int) ([]contracts.IncidentTimelineEvent, error) {
	return instrument.ClientSpanResult(ctx, contracts.SpanDBTimelineSelect, func(ctx context.Context) ([]contracts.IncidentTimelineEvent, error) {
		return a.listTimelineEvents(ctx, tenantID, workloadID, limit, offset)
	}, workloadDBAttrs(contracts.DBOpSelect, tenantID, workloadID)...)
}

func (a *PostgresWorkloadRepositoryAdapter) listTimelineEvents(ctx context.Context, tenantID string, workloadID string, limit int, offset int) ([]contracts.IncidentTimelineEvent, error) {
	limit, offset = sanitizePagination(limit, offset)
	tx, err := beginWorkloadFeatureTx(ctx, a.db, tenantID)
	if err != nil {
		return nil, instrument.FromExternal(err)
	}
	defer func() { _ = tx.Rollback() }()
	rows, err := tx.QueryContext(ctx, queries.FLOW_LIST_INCIDENT_TIMELINE_EVENTS, tenantID, workloadID, limit, offset)
	if err != nil {
		return nil, instrument.FromExternal(err)
	}
	defer rows.Close()
	events, scanErr := scanTimelineRows(rows)
	if scanErr != nil {
		return nil, instrument.FromExternal(scanErr)
	}
	return events, instrument.FromExternal(effect.Commit(ctx, tx))
}

func scanTimelineRows(rows *sql.Rows) ([]contracts.IncidentTimelineEvent, error) {
	events := []contracts.IncidentTimelineEvent{}
	for rows.Next() {
		var ev contracts.IncidentTimelineEvent
		var metaJSON string
		if err := rows.Scan(&ev.ID, &ev.TenantID, &ev.WorkloadID, &ev.EventType, &ev.Description, &ev.Actor, &metaJSON, &ev.CreatedAt); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(metaJSON), &ev.Metadata); err != nil {
			return nil, err
		}
		events = append(events, ev)
	}
	return events, rows.Err()
}

func verifyRowsAffected(res sql.Result) error {
	rowsAffected, err := res.RowsAffected()
	if err != nil {
		return instrument.FromExternal(err)
	}
	if rowsAffected == 0 {
		return errors.NewConflictError("optimistic lock failed: version mismatch or record not found")
	}
	return nil
}
