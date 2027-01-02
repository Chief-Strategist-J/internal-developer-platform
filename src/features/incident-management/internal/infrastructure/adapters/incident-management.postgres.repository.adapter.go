/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INCIDENT MANAGEMENT POSTGRES ADAPTER (V.3 role 11, DC-105)

 1. Role:
    - Implements Repository on schema incident_management; tenant work runs with the tenant GUC, claims run as the worker role.
 2. Invariants:
    - Every statement needs a unit of work. Zero inline comments below this header.
*/
package adapters

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"internal-developer-platform/src/infra/effect"
	"strings"
	"time"

	"github.com/lib/pq"
	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/incident-management/internal/contracts"
	"internal-developer-platform/src/features/incident-management/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/kernel"
)

const (
	schemaName          = "incident_management"
	tenantRole          = "svc_incident_management"
	workerRole          = "svc_incident_management_worker"
	pgCodeUnique        = "23505"
	pgCodeForeignKey    = "23503"
	pgCodeCheck         = "23514"
	pgCodeNotNull       = "23502"
	pgCodeExclusion     = "23P01"
	pgCodeGuard         = "P0001"
	pgCodePrivilege     = "42501"
	pgCodeSerialization = "40001"
	pgCodeDeadlock      = "40P01"
	pgCodeStmtTimeout   = "57014"
	pgClassData         = "22"
	pgClassConn         = "08"
	pgClassRes          = "53"
	pgClassObj          = "55"
	pgClassOp           = "57"
)

type constraintClass uint8

const (
	constraintConflict constraintClass = iota + 1
	constraintValidation
	constraintReference
)

var namedConstraints = map[string]constraintClass{
	"oncall_settings_pk":                 constraintConflict,
	"oncall_settings_tenant_ck":          constraintValidation,
	"oncall_settings_provider_ck":        constraintValidation,
	"oncall_settings_quiet_ck":           constraintValidation,
	"oncall_settings_delay_ck":           constraintValidation,
	"oncall_settings_pagerduty_ck":       constraintValidation,
	"oncall_settings_version_ck":         constraintValidation,
	"oncall_shifts_pk":                   constraintConflict,
	"oncall_shifts_tenant_ck":            constraintValidation,
	"oncall_shifts_user_ck":              constraintValidation,
	"oncall_shifts_role_ck":              constraintValidation,
	"oncall_shifts_window_ck":            constraintValidation,
	"webhook_inbox_pk":                   constraintConflict,
	"incidents_pk":                       constraintConflict,
	"incident_timeline_pk":               constraintConflict,
	"incident_outbox_pk":                 constraintConflict,
	"incident_timeline_incident_fk":      constraintReference,
	"webhook_inbox_tenant_ck":            constraintValidation,
	"webhook_inbox_attempts_ck":          constraintValidation,
	"incident_outbox_tenant_ck":          constraintValidation,
	"incident_outbox_id_ck":              constraintValidation,
	"incident_outbox_agg_ck":             constraintValidation,
	"incident_outbox_evt_ck":             constraintValidation,
	"incident_outbox_payload_ck":         constraintValidation,
	"incidents_tenant_ck":                constraintValidation,
	"incidents_severity_ck":              constraintValidation,
	"incidents_source_ck":                constraintValidation,
	"incidents_state_ck":                 constraintValidation,
	"incidents_counters_ck":              constraintValidation,
	"incidents_resolved_ck":              constraintValidation,
	"incidents_postmortem_ck":            constraintValidation,
	"incident_timeline_detail_ck":        constraintValidation,
	"oncall_handoffs_pk":                 constraintConflict,
	"oncall_handoff_settings_pk":         constraintConflict,
	"oncall_handoff_settings_tenant_ck":  constraintValidation,
	"oncall_handoff_settings_grace_ck":   constraintValidation,
	"oncall_handoff_settings_target_ck":  constraintValidation,
	"oncall_handoff_settings_version_ck": constraintValidation,
	"oncall_handoffs_tenant_ck":          constraintValidation,
	"oncall_handoffs_users_ck":           constraintValidation,
	"oncall_handoffs_state_ck":           constraintValidation,
	"oncall_handoffs_version_ck":         constraintValidation,
	"oncall_handoffs_accepted_ck":        constraintValidation,
	"oncall_handoff_notes_pk":            constraintConflict,
	"oncall_handoff_notes_handoff_fk":    constraintReference,
	"oncall_handoff_notes_incident_fk":   constraintReference,
	"oncall_handoff_notes_position_ck":   constraintValidation,
	"oncall_handoff_notes_confirm_ck":    constraintValidation,
}

type txKey struct{}

type PostgresAdapter struct {
	db *sql.DB
}

func NewPostgresAdapter(pool *sql.DB) *PostgresAdapter { return &PostgresAdapter{db: pool} }

func MapPostgresError(err error) error { return mapError(err) }

func mapError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, sql.ErrNoRows) {
		return contracts.ErrNotFound
	}
	var pqErr *pq.Error
	if !errors.As(err, &pqErr) {
		return err
	}
	if pqErr.Constraint != "" {
		return mapConstraint(pqErr.Constraint)
	}
	return mapSQLState(pqErr)
}

func mapConstraint(name string) error {
	switch namedConstraints[name] {
	case constraintConflict:
		return kernel.NewPortError(kernel.PortErrorConflict, "incident record already exists", nil)
	case constraintReference:
		return kernel.NewPortError(kernel.PortErrorRejected, "referenced incident record does not exist", nil)
	case constraintValidation:
		return contracts.ErrInvalid
	default:
		return kernel.NewPortError(kernel.PortErrorInternal, "incident store constraint violation", nil)
	}
}

func mapSQLState(pqErr *pq.Error) error {
	switch string(pqErr.Code) {
	case pgCodeUnique:
		return kernel.NewPortError(kernel.PortErrorConflict, "incident record already exists", nil)
	case pgCodeForeignKey:
		return kernel.NewPortError(kernel.PortErrorRejected, "referenced incident record does not exist", nil)
	case pgCodeCheck, pgCodeNotNull, pgCodeExclusion:
		return contracts.ErrInvalid
	case pgCodeGuard:
		return contracts.ErrTransition
	case pgCodePrivilege:
		return kernel.NewPortError(kernel.PortErrorRejected, "incident store privilege denied", nil)
	case pgCodeSerialization, pgCodeDeadlock, pgCodeStmtTimeout:
		return kernel.NewPortError(kernel.PortErrorUnavailable, "incident store temporarily unavailable", nil)
	}
	switch string(pqErr.Code.Class()) {
	case pgClassData:
		return contracts.ErrInvalid
	case pgClassConn, pgClassRes, pgClassObj, pgClassOp:
		return kernel.NewPortError(kernel.PortErrorUnavailable, "incident store unavailable", nil)
	}
	return kernel.NewPortError(kernel.PortErrorInternal, "incident store failure", nil)
}

func (a *PostgresAdapter) run(ctx context.Context, name string, scope db.FeatureTxScope, fn func(context.Context) error) error {
	scope.Schema = schemaName
	return instrument.HelperSpan(ctx, name, func(ctx context.Context) error {
		tx, err := db.BeginFeatureTx(ctx, a.db, scope)
		if err != nil {
			return boundary(ctx, err)
		}
		if err = fn(context.WithValue(ctx, txKey{}, tx)); err != nil {
			if rollbackErr := tx.Rollback(); rollbackErr != nil {
				err = errors.Join(err, boundary(ctx, rollbackErr))
			}
			return originate(err)
		}
		return boundary(ctx, effect.Commit(ctx, tx))
	})
}

func (a *PostgresAdapter) RunTenant(ctx context.Context, tenantID string, fn func(context.Context) error) error {
	if tenantID == "" {
		return contracts.ErrInvalid
	}
	return a.run(ctx, "db.tx incident tenant", db.FeatureTxScope{Role: tenantRole, TenantID: tenantID}, fn)
}

func (a *PostgresAdapter) RunWorker(ctx context.Context, fn func(context.Context) error) error {
	return a.run(ctx, "db.tx incident worker", db.FeatureTxScope{Role: workerRole, Platform: true}, fn)
}

func originate(err error) error { return instrument.Originate(contracts.ErrorType(err), err) }

func boundary(ctx context.Context, err error) error {
	var pqErr *pq.Error
	if errors.As(err, &pqErr) {
		instrument.AddEvent(ctx, "db.error", attribute.String("db.response.status_code", string(pqErr.Code)), attribute.String("db.constraint", pqErr.Constraint))
	}
	return originate(mapError(err))
}

func repositorySpan(statement string) string {
	return contracts.FeatureName + ".repository." + strings.NewReplacer("db.", "", " ", "_").Replace(statement)
}

func statementSpan(ctx context.Context, name, query string, fn func(context.Context) error) error {
	return instrument.ClientSpan(ctx, name, fn, attribute.String("db.query.text", query))
}

func noUnitOfWork() error {
	return instrument.NewError("internal", "incident repository requires a unit of work")
}

func exec(ctx context.Context, name, query string, args ...any) error {
	tx, ok := ctx.Value(txKey{}).(*sql.Tx)
	if !ok {
		return noUnitOfWork()
	}
	return instrument.HelperSpan(ctx, repositorySpan(name), func(ctx context.Context) error {
		return statementSpan(ctx, name, query, func(ctx context.Context) error {
			_, err := tx.ExecContext(ctx, query, args...)
			return boundary(ctx, err)
		})
	})
}

type scanner interface {
	Scan(dest ...any) error
}

func selectRows[T any](ctx context.Context, name, query string, scan func(scanner) (T, error), args ...any) ([]T, error) {
	tx, ok := ctx.Value(txKey{}).(*sql.Tx)
	if !ok {
		return nil, noUnitOfWork()
	}
	var out []T
	err := instrument.HelperSpan(ctx, repositorySpan(name), func(ctx context.Context) error {
		return statementSpan(ctx, name, query, func(ctx context.Context) (err error) {
			out, err = queryRows(ctx, tx, query, scan, args...)
			return err
		})
	})
	return out, err
}

func queryRows[T any](ctx context.Context, tx *sql.Tx, query string, scan func(scanner) (T, error), args ...any) ([]T, error) {
	rows, qErr := tx.QueryContext(ctx, query, args...)
	if qErr != nil {
		return nil, boundary(ctx, qErr)
	}
	defer rows.Close()
	var out []T
	for rows.Next() {
		item, scanErr := scan(rows)
		if scanErr != nil {
			return nil, boundary(ctx, scanErr)
		}
		out = append(out, item)
	}
	return out, boundary(ctx, rows.Err())
}

func first[T any](items []T, err error) (T, error) {
	var zero T
	if err != nil {
		return zero, err
	}
	if len(items) == 0 {
		return zero, contracts.ErrNotFound
	}
	return items[0], nil
}

func scanDelivery(row scanner) (d contracts.Delivery, err error) {
	err = row.Scan(&d.TenantID, &d.ID, &d.Body, &d.ReceivedAt)
	return d, err
}

func scanIncident(row scanner) (i contracts.Incident, err error) {
	err = row.Scan(&i.ID, &i.TenantID, &i.Fingerprint, &i.Service, &i.Cluster, &i.Environment, &i.Title, &i.Severity, &i.State,
		&i.Tier, &i.Attempts, &i.Version, &i.NextEscalationAt, &i.OpenedAt, &i.LastAlertAt, &i.AcknowledgedAt, &i.AcknowledgedBy,
		&i.ResolvedAt, &i.ResolvedBy, &i.PostMortemReviewDueAt, &i.PostMortemActionsDueAt, &i.Source, &i.CommanderUserID)
	return i, err
}

func (a *PostgresAdapter) SaveDelivery(ctx context.Context, d contracts.Delivery, redeliverBefore time.Time) error {
	return exec(ctx, "db.insert webhook_inbox", queries.FlowSaveDelivery, d.TenantID, d.ID, d.Body, d.ReceivedAt, redeliverBefore)
}

func (a *PostgresAdapter) PendingDeliveries(ctx context.Context, maxAttempts, limit int) ([]contracts.Delivery, error) {
	return selectRows(ctx, "db.select webhook_inbox", queries.FlowPendingDeliveries, scanDelivery, maxAttempts, limit)
}

func (a *PostgresAdapter) LockDelivery(ctx context.Context, tenantID, id string) (contracts.Delivery, error) {
	return first(selectRows(ctx, "db.select webhook_inbox", queries.FlowLockDelivery, scanDelivery, tenantID, id))
}

func (a *PostgresAdapter) MarkProcessed(ctx context.Context, tenantID, id string, at time.Time) error {
	return exec(ctx, "db.update webhook_inbox", queries.FlowMarkProcessed, tenantID, id, at)
}

func (a *PostgresAdapter) MarkFailed(ctx context.Context, tenantID, id string) error {
	return exec(ctx, "db.update webhook_inbox", queries.FlowMarkFailed, tenantID, id)
}

func (a *PostgresAdapter) LockFingerprint(ctx context.Context, tenantID, fingerprint string) error {
	return exec(ctx, "db.select advisory_lock", queries.FlowLockFingerprint, tenantID, fingerprint)
}

func (a *PostgresAdapter) FindOpen(ctx context.Context, q contracts.OpenQuery) (contracts.Incident, error) {
	return first(selectRows(ctx, "db.select incidents", queries.FlowFindOpen, scanIncident, q.TenantID, q.Fingerprint, q.Since, pq.Array(q.AlertKeys)))
}

func (a *PostgresAdapter) InsertIncident(ctx context.Context, i contracts.Incident) error {
	return exec(ctx, "db.insert incidents", queries.FlowInsertIncident,
		i.ID, i.TenantID, i.Fingerprint, i.Service, i.Cluster, i.Environment, i.Title, i.Severity, i.State, i.Tier, i.Attempts, i.Version,
		i.NextEscalationAt, i.OpenedAt, i.LastAlertAt, i.AcknowledgedAt, i.AcknowledgedBy, i.ResolvedAt, i.ResolvedBy,
		i.PostMortemReviewDueAt, i.PostMortemActionsDueAt, i.Source, i.CommanderUserID)
}

func (a *PostgresAdapter) LockIncident(ctx context.Context, tenantID, id string) (contracts.Incident, error) {
	return first(selectRows(ctx, "db.select incidents", queries.FlowLockIncident, scanIncident, tenantID, id))
}

func (a *PostgresAdapter) UpdateIncident(ctx context.Context, i contracts.Incident) error {
	return exec(ctx, "db.update incidents", queries.FlowUpdateIncident,
		i.TenantID, i.ID, i.Severity, i.State, i.Tier, i.Attempts, i.Version, i.NextEscalationAt, i.LastAlertAt,
		i.AcknowledgedAt, i.AcknowledgedBy, i.ResolvedAt, i.ResolvedBy, i.PostMortemReviewDueAt, i.PostMortemActionsDueAt, i.Title, i.CommanderUserID)
}

func (a *PostgresAdapter) ListIncidents(ctx context.Context, q contracts.ListQuery) ([]contracts.Incident, error) {
	return selectRows(ctx, "db.select incidents", queries.FlowListIncidents, scanIncident, q.TenantID, q.AfterID, q.Limit)
}

func (a *PostgresAdapter) ListIncidentsByService(ctx context.Context, q contracts.AppIncidentQuery) ([]contracts.Incident, error) {
	return selectRows(ctx, "db.select incidents", queries.FlowListIncidentsByService, scanIncident, q.TenantID, q.AppID, q.AppName, q.Status, q.AfterID, q.Limit)
}

func scanCount(row scanner) (n int, err error) {
	err = row.Scan(&n)
	return n, err
}

func (a *PostgresAdapter) CountOpen(ctx context.Context, tenantID string) (int, error) {
	counts, err := selectRows(ctx, "db.count incidents", queries.FlowCountOpen, scanCount, tenantID)
	if err != nil || len(counts) == 0 {
		return 0, err
	}
	return counts[0], nil
}

func (a *PostgresAdapter) ListOpen(ctx context.Context, tenantID string, limit int) ([]contracts.Incident, error) {
	return selectRows(ctx, "db.select incidents", queries.FlowListOpen, scanIncident, tenantID, limit)
}

func (a *PostgresAdapter) ListResolvedSince(ctx context.Context, tenantID string, since time.Time, limit int) ([]contracts.Incident, error) {
	return selectRows(ctx, "db.select incidents", queries.FlowListResolvedSince, scanIncident, tenantID, since, limit)
}

func (a *PostgresAdapter) AppendTimeline(ctx context.Context, e contracts.TimelineEntry) error {
	detail := e.Detail
	if detail == nil {
		detail = map[string]string{}
	}
	raw, err := json.Marshal(detail)
	if err != nil {
		return instrument.FromExternal(err)
	}
	return exec(ctx, "db.insert incident_timeline", queries.FlowAppendTimeline,
		e.TenantID, e.ID, e.IncidentID, e.Kind, e.AlertKey, string(raw), e.OccurredAt)
}

func (a *PostgresAdapter) AppendOutbox(ctx context.Context, ev contracts.OutboxEvent) error {
	payload := ev.Payload
	if payload == nil {
		payload = map[string]string{}
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return instrument.FromExternal(err)
	}
	return exec(ctx, "db.insert incident_management.outbox", queries.FlowAppendOutbox,
		ev.TenantID, ev.ID, ev.AggregateType, ev.AggregateID, ev.EventType, string(raw), ev.OccurredAt)
}

func (a *PostgresAdapter) ClaimDue(ctx context.Context, now, leaseUntil time.Time, limit int) ([]contracts.Incident, error) {
	return selectRows(ctx, "db.update incidents", queries.FlowClaimDue, scanIncident, now, leaseUntil, limit)
}
