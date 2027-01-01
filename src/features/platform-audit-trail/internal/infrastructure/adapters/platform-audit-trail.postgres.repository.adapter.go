/*
ALGORITHM & ARCHITECTURE BLUEPRINT: PLATFORM AUDIT TRAIL POSTGRES ADAPTER (V.3 role 11, P0-01, DM-102)

 1. Role:
    - Implements the ports on the platform_audit_trail schema under role svc_platform_audit_trail.
    - Append joins the caller-supplied transaction so the audit row commits atomically with the mutation.
 2. Invariants:
    - Tier-0 Append without a caller transaction fails closed; no silent separate-transaction write.
    - The relay runs under the dedicated relay role, never a statement_scope GUC; reads and inserts of the ledger never UPDATE or DELETE.
    - Zero inline comments below this header.
*/
package adapters

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"internal-developer-platform/src/infra/effect"
	"time"

	"github.com/lib/pq"

	"internal-developer-platform/src/features/platform-audit-trail/internal/contracts"
	"internal-developer-platform/src/features/platform-audit-trail/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/kernel"
)

const (
	auditSchema   = "platform_audit_trail"
	auditRole     = "svc_platform_audit_trail"
	relayRole     = "svc_platform_audit_trail_relay"
	uniqueCode    = "23505"
	guardCode     = "P0001"
	privilegeCode = "42501"
)

type constraintClass uint8

const (
	constraintConflict constraintClass = iota + 1
	constraintValidation
)

var (
	invalidClasses     = map[pq.ErrorClass]bool{"22": true, "23": true}
	unavailableClasses = map[pq.ErrorClass]bool{"08": true, "40": true, "53": true, "55": true, "57": true}
	namedConstraints   = map[string]constraintClass{
		"audit_outbox_pk":                  constraintConflict,
		"audit_outbox_relay_attempts_ck":   constraintValidation,
		"audit_outbox_tenant_ck":           constraintValidation,
		"audit_outbox_id_ck":               constraintValidation,
		"audit_outbox_aggregate_type_ck":   constraintValidation,
		"audit_outbox_aggregate_id_ck":     constraintValidation,
		"audit_outbox_type_ck":             constraintValidation,
		"audit_outbox_schema_version_ck":   constraintValidation,
		"audit_outbox_tier_ck":             constraintValidation,
		"audit_outbox_payload_ck":          constraintValidation,
		"audit_outbox_headers_ck":          constraintValidation,
		"audit_events_pk":                  constraintConflict,
		"audit_events_tenant_ck":           constraintValidation,
		"audit_events_type_ck":             constraintValidation,
		"audit_events_id_ck":               constraintValidation,
		"audit_events_source_ck":           constraintValidation,
		"audit_events_actor_subject_id_ck": constraintValidation,
		"audit_events_action_verb_ck":      constraintValidation,
		"audit_events_target_type_ck":      constraintValidation,
		"audit_events_target_id_ck":        constraintValidation,
		"audit_events_tier_ck":             constraintValidation,
		"audit_events_outcome_ck":          constraintValidation,
		"audit_events_subject_ck":          constraintValidation,
		"audit_events_correlation_ck":      constraintValidation,
		"audit_events_causation_ck":        constraintValidation,
		"audit_events_payload_ck":          constraintValidation,
		"audit_events_headers_ck":          constraintValidation,
		"audit_events_chain_seq_ck":        constraintValidation,
		"audit_events_prev_hash_ck":        constraintValidation,
		"audit_events_event_hash_ck":       constraintValidation,
		"audit_events_chain_ck":            constraintValidation,
		"audit_events_tenant_chain_seq_uq": constraintConflict,
		"audit_chain_roots_pk":             constraintConflict,
		"audit_chain_roots_tenant_ck":      constraintValidation,
		"audit_chain_roots_id_ck":          constraintValidation,
		"audit_chain_roots_worm_ref_ck":    constraintValidation,
		"audit_chain_roots_range_ck":       constraintValidation,
		"audit_chain_roots_leaf_count_ck":  constraintValidation,
		"audit_chain_roots_root_ck":        constraintValidation,
		"audit_chain_roots_range_uq":       constraintConflict,
		"audit_processed_events_pk":        constraintConflict,
		"audit_processed_events_tenant_ck": constraintValidation,
		"audit_processed_events_id_ck":     constraintValidation,
		"audit_processed_events_type_ck":   constraintValidation,
		"audit_retention_settings_pk":      constraintConflict,
		"audit_retention_tenant_ck":        constraintValidation,
		"audit_retention_days_ck":          constraintValidation,
		"audit_retention_version_ck":       constraintValidation,
	}
)

type txKey struct{}

type PostgresAdapter struct {
	db      *sql.DB
	timeout time.Duration
}

func NewPostgresAdapter(pool *sql.DB, requestTimeout time.Duration) *PostgresAdapter {
	return &PostgresAdapter{db: pool, timeout: requestTimeout}
}

func ctxTx(ctx context.Context) (*sql.Tx, bool) {
	tx, ok := ctx.Value(txKey{}).(*sql.Tx)
	return tx, ok && tx != nil
}

func (a *PostgresAdapter) begin(ctx context.Context, scope db.FeatureTxScope) (*sql.Tx, error) {
	scope.Schema = auditSchema
	if scope.Role == "" {
		scope.Role = auditRole
	}
	return db.BeginFeatureTx(ctx, a.db, scope)
}

func finishTx(ctx context.Context, tx *sql.Tx, err error) error {
	if err != nil {
		if rbErr := tx.Rollback(); rbErr != nil {
			return errors.Join(err, mapError(rbErr))
		}
		return err
	}
	return mapError(effect.Commit(ctx, tx))
}

func (a *PostgresAdapter) Run(ctx context.Context, fn func(ctx context.Context) error) error {
	if tx, nested := ctxTx(ctx); nested {
		return inSavepoint(ctx, tx, fn)
	}
	return instrument.ClientSpan(ctx, "db.tx audit_relay", func(ctx context.Context) error {
		tx, err := a.begin(ctx, db.FeatureTxScope{Role: relayRole, Platform: true})
		if err != nil {
			return fmt.Errorf("begin audit unit of work: %w", mapError(err))
		}
		return finishTx(ctx, tx, fn(context.WithValue(ctx, txKey{}, tx)))
	})
}

func inSavepoint(ctx context.Context, tx *sql.Tx, fn func(ctx context.Context) error) error {
	if _, err := tx.ExecContext(ctx, queries.FlowRelaySavepoint); err != nil {
		return mapError(err)
	}
	if err := fn(ctx); err != nil {
		_, rbErr := tx.ExecContext(ctx, queries.FlowRelayRollbackToSavepoint)
		return errors.Join(err, mapError(rbErr))
	}
	_, err := tx.ExecContext(ctx, queries.FlowRelayReleaseSavepoint)
	return mapError(err)
}

func (a *PostgresAdapter) withTenantTx(ctx context.Context, tenantID string, fn func(tx *sql.Tx) error) error {
	if tx, ok := ctxTx(ctx); ok {
		return fn(tx)
	}
	tx, err := a.begin(ctx, db.FeatureTxScope{TenantID: tenantID})
	if err != nil {
		return mapError(err)
	}
	return finishTx(ctx, tx, fn(tx))
}

func insertOutbox(ctx context.Context, tx *sql.Tx, ev contracts.AuditEvent) error {
	row, err := contracts.ToRow(ev)
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, queries.FlowSetCurrentTenantIfUnset, ev.TenantID); err != nil {
		return mapError(err)
	}
	_, err = tx.ExecContext(ctx, queries.FlowInsertAuditOutbox,
		row.ID, row.TenantID, ev.Data.Target.Type, ev.Data.Target.ResourceID, row.EventType,
		contracts.SchemaVersion, row.Tier, row.Payload, row.Headers, ev.Time.UTC(), row.OccurredAtNS)
	return mapError(err)
}

func MapPostgresError(err error) error {
	return mapError(err)
}

func mapError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return kernel.NewPortError(kernel.PortErrorUnavailable, "audit store timed out", context.DeadlineExceeded)
	}
	var port *kernel.PortError
	var domain *contracts.DomainError
	if errors.As(err, &port) || errors.As(err, &domain) {
		return err
	}
	var pqErr *pq.Error
	if !errors.As(err, &pqErr) {
		return instrument.FromExternal(err)
	}
	if pqErr.Constraint != "" {
		return mapConstraint(pqErr.Constraint)
	}
	return mapSQLState(pqErr)
}

func mapConstraint(name string) error {
	switch namedConstraints[name] {
	case constraintConflict:
		return contracts.ErrDuplicateEvent
	case constraintValidation:
		return contracts.ErrInvalidEvent
	default:
		return kernel.NewPortError(kernel.PortErrorInternal, "audit store constraint violation", nil)
	}
}

func mapSQLState(pqErr *pq.Error) error {
	switch {
	case string(pqErr.Code) == uniqueCode:
		return contracts.ErrDuplicateEvent
	case string(pqErr.Code) == guardCode:
		return contracts.ErrAppendOnly
	case string(pqErr.Code) == privilegeCode:
		return kernel.NewPortError(kernel.PortErrorRejected, "audit store privilege denied", nil)
	case invalidClasses[pqErr.Code.Class()]:
		return contracts.ErrInvalidEvent
	case unavailableClasses[pqErr.Code.Class()]:
		return kernel.NewPortError(kernel.PortErrorUnavailable, "audit store unavailable", nil)
	}
	return kernel.NewPortError(kernel.PortErrorInternal, "audit store failure", nil)
}

func (a *PostgresAdapter) Append(ctx context.Context, tx *sql.Tx, ev contracts.AuditEvent) error {
	if tx == nil && ev.Tier == contracts.Tier0 {
		return contracts.ErrTxRequired
	}
	_, err := traced(ctx, a.timeout, dbSpan{"append_outbox", "db.insert audit_outbox"}, func(ctx context.Context) (struct{}, error) {
		if tx != nil {
			return struct{}{}, insertOutbox(ctx, tx, ev)
		}
		return struct{}{}, a.withTenantTx(ctx, ev.TenantID, func(own *sql.Tx) error { return insertOutbox(ctx, own, ev) })
	})
	return err
}

func scanEvents(rows *sql.Rows) ([]contracts.AuditEvent, error) {
	defer rows.Close()
	var out []contracts.AuditEvent
	for rows.Next() {
		var r contracts.Row
		if err := rows.Scan(&r.ID, &r.TenantID, &r.EventType, &r.Tier, &r.Payload, &r.Headers, &r.OccurredAtNS); err != nil {
			return nil, mapError(err)
		}
		ev, err := contracts.FromRow(r)
		if err != nil {
			return nil, err
		}
		out = append(out, ev)
	}
	return out, mapError(rows.Err())
}

func scanPending(rows *sql.Rows) ([]contracts.PendingEvent, error) {
	defer rows.Close()
	var out []contracts.PendingEvent
	for rows.Next() {
		var r contracts.Row
		if err := rows.Scan(&r.ID, &r.TenantID, &r.EventType, &r.Tier, &r.Payload, &r.Headers, &r.OccurredAtNS); err != nil {
			return nil, mapError(err)
		}
		ev, err := contracts.FromRow(r)
		if err != nil {
			ev = contracts.AuditEvent{ID: r.ID, TenantID: r.TenantID, Time: time.Unix(0, r.OccurredAtNS).UTC()}
		}
		out = append(out, contracts.PendingEvent{AuditEvent: ev, DecodeErr: err})
	}
	return out, mapError(rows.Err())
}

func (a *PostgresAdapter) ClaimPending(ctx context.Context, limit int) ([]contracts.PendingEvent, error) {
	tx, ok := ctxTx(ctx)
	if !ok {
		return nil, instrument.NewError(instrument.ErrorTypeServer, "claim pending requires a unit of work")
	}
	return traced(ctx, a.timeout, dbSpan{"claim_pending", "db.select audit_outbox"}, func(ctx context.Context) ([]contracts.PendingEvent, error) {
		rows, err := tx.QueryContext(ctx, queries.FlowClaimPendingAuditOutbox, limit)
		if err != nil {
			return nil, mapError(err)
		}
		return scanPending(rows)
	})
}

type dbSpan struct {
	op        string
	statement string
}

func traced[T any](ctx context.Context, timeout time.Duration, span dbSpan, fn func(ctx context.Context) (T, error)) (out T, err error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	err = instrument.HelperSpan(ctx, contracts.SpanRepositoryPrefix+span.op, func(ctx context.Context) (inner error) {
		out, inner = instrument.ClientSpanResult(ctx, span.statement, fn)
		return inner
	})
	return out, err
}

func (a *PostgresAdapter) MarkPublished(ctx context.Context, tenantID, eventID string) error {
	tx, ok := ctxTx(ctx)
	if !ok {
		return instrument.NewError(instrument.ErrorTypeServer, "mark published requires a unit of work")
	}
	return a.updateOutbox(ctx, tx, queries.FlowMarkAuditOutboxPublished, tenantID, eventID)
}

func (a *PostgresAdapter) MarkFailed(ctx context.Context, tenantID, eventID string) error {
	tx, ok := ctxTx(ctx)
	if !ok {
		return instrument.NewError(instrument.ErrorTypeServer, "mark failed requires a unit of work")
	}
	return a.updateOutbox(ctx, tx, queries.FlowMarkAuditOutboxFailed, tenantID, eventID)
}

func (a *PostgresAdapter) updateOutbox(ctx context.Context, tx *sql.Tx, query, tenantID, eventID string) error {
	_, err := traced(ctx, a.timeout, dbSpan{"mark_outbox", "db.update audit_outbox"}, func(ctx context.Context) (struct{}, error) {
		_, e := tx.ExecContext(ctx, query, tenantID, eventID)
		return struct{}{}, mapError(e)
	})
	return err
}

func (a *PostgresAdapter) PruneOutbox(ctx context.Context, retention time.Duration) (int64, error) {
	tx, ok := ctxTx(ctx)
	if !ok {
		return 0, instrument.NewError(instrument.ErrorTypeServer, "prune outbox requires a unit of work")
	}
	return a.prune(ctx, tx, dbSpan{"prune_outbox", "db.call audit_outbox_prune"}, queries.FlowPruneAuditOutbox, retention)
}

func (a *PostgresAdapter) prune(ctx context.Context, tx *sql.Tx, span dbSpan, query string, retention time.Duration) (int64, error) {
	return traced(ctx, a.timeout, span, func(ctx context.Context) (int64, error) {
		var removed int64
		err := tx.QueryRowContext(ctx, query, fmt.Sprintf("%d microseconds", retention.Microseconds())).Scan(&removed)
		return removed, mapError(err)
	})
}

func (a *PostgresAdapter) PruneProcessed(ctx context.Context, retention time.Duration) (int64, error) {
	tx, ok := ctxTx(ctx)
	if !ok {
		return 0, instrument.NewError(instrument.ErrorTypeServer, "prune processed events requires a unit of work")
	}
	return a.prune(ctx, tx, dbSpan{"prune_processed", "db.call processed_events_prune"}, queries.FlowPruneProcessedEvents, retention)
}

func (a *PostgresAdapter) RunTenant(ctx context.Context, tenantID string, fn func(tx *sql.Tx) error) error {
	return instrument.ClientSpan(ctx, "db.tx audit_inbox", func(ctx context.Context) error {
		return a.withTenantTx(ctx, tenantID, fn)
	})
}

func (a *PostgresAdapter) MarkProcessed(ctx context.Context, tx *sql.Tx, ev contracts.InboundEvent) (bool, error) {
	return traced(ctx, a.timeout, dbSpan{"mark_processed", "db.insert processed_events"}, func(ctx context.Context) (bool, error) {
		if _, err := tx.ExecContext(ctx, queries.FlowSetCurrentTenantIfUnset, ev.TenantID); err != nil {
			return false, mapError(err)
		}
		res, err := tx.ExecContext(ctx, queries.FlowInsertProcessedEvent, ev.TenantID, ev.ID, ev.Type)
		if err != nil {
			return false, mapError(err)
		}
		n, err := res.RowsAffected()
		return n > 0, mapError(err)
	})
}

func (a *PostgresAdapter) Insert(ctx context.Context, ev contracts.AuditEvent) (bool, error) {
	tx, ok := ctxTx(ctx)
	if !ok {
		return false, instrument.NewError(instrument.ErrorTypeServer, "insert audit event requires a unit of work")
	}
	row, err := contracts.ToRow(ev)
	if err != nil {
		return false, err
	}
	return traced(ctx, a.timeout, dbSpan{"insert_event", "db.insert audit_events"}, func(ctx context.Context) (bool, error) {
		link, e := nextLink(ctx, tx, ev, row)
		if e != nil {
			return false, mapError(e)
		}
		args := append(eventArgs(ev, row), link.Seq, link.PrevHash[:], link.Hash[:], link.Nonce)
		res, e := tx.ExecContext(ctx, queries.FlowInsertAuditEvent, args...)
		if e != nil {
			return false, mapError(e)
		}
		n, e := res.RowsAffected()
		return n > 0, mapError(e)
	})
}

func eventArgs(ev contracts.AuditEvent, row contracts.Row) []any {
	d := ev.Data
	return []any{
		row.ID, row.TenantID, row.EventType, ev.Source, ev.Subject, ev.CorrelationID, ev.CausationID, row.Tier,
		d.Actor.SubjectID, d.Action.Verb, d.Target.Type, d.Target.ResourceID, d.Outcome.Status,
		row.Payload, row.Headers, ev.Time.UTC(), row.OccurredAtNS,
	}
}

func (a *PostgresAdapter) List(ctx context.Context, q contracts.ListQuery) ([]contracts.AuditEvent, error) {
	return traced(ctx, a.timeout, dbSpan{"list_by_tenant", "db.select audit_events"}, func(ctx context.Context) (out []contracts.AuditEvent, err error) {
		err = a.withTenantTx(ctx, q.TenantID, func(tx *sql.Tx) (qErr error) {
			out, qErr = queryEvents(ctx, tx, q)
			return qErr
		})
		return out, err
	})
}

func queryEvents(ctx context.Context, tx *sql.Tx, q contracts.ListQuery) ([]contracts.AuditEvent, error) {
	if err := requireCursorRow(ctx, tx, q.TenantID, q.AfterID); err != nil {
		return nil, err
	}
	query := queries.FlowListAuditEventsAsc
	if q.Descending {
		query = queries.FlowListAuditEventsDesc
	}
	rows, err := tx.QueryContext(ctx, query, q.TenantID, q.AfterID, q.Limit, q.Category, q.SensitiveOnly, q.HideSensitive)
	if err != nil {
		return nil, mapError(err)
	}
	return scanEvents(rows)
}

func requireCursorRow(ctx context.Context, tx *sql.Tx, tenantID, afterID string) error {
	if afterID == "" {
		return nil
	}
	return instrument.ClientSpan(ctx, "db.select audit_events", func(ctx context.Context) error {
		var found int
		err := tx.QueryRowContext(ctx, queries.FlowAuditEventExists, tenantID, afterID).Scan(&found)
		if errors.Is(err, sql.ErrNoRows) {
			return contracts.ErrCursorNotFound
		}
		return mapError(err)
	})
}
