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
	"fmt"
	"time"

	"github.com/lib/pq"

	"internal-developer-platform/src/features/incident-management/internal/contracts"
	"internal-developer-platform/src/features/incident-management/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/observability/instrument"
)

const (
	schemaName = "incident_management"
	tenantRole = "svc_incident_management"
	workerRole = "svc_incident_management_worker"
)

type txKey struct{}

type PostgresAdapter struct {
	db *sql.DB
}

func NewPostgresAdapter(pool *sql.DB) *PostgresAdapter { return &PostgresAdapter{db: pool} }

func (a *PostgresAdapter) run(ctx context.Context, name string, scope db.FeatureTxScope, fn func(context.Context) error) error {
	scope.Schema = schemaName
	return instrument.HelperSpan(ctx, name, func(ctx context.Context) error {
		tx, err := db.BeginFeatureTx(ctx, a.db, scope)
		if err != nil {
			return originate(fmt.Errorf("begin incident unit of work: %w", err))
		}
		if err = fn(context.WithValue(ctx, txKey{}, tx)); err != nil {
			if rollbackErr := tx.Rollback(); rollbackErr != nil {
				err = errors.Join(err, rollbackErr)
			}
			return originate(err)
		}
		return originate(tx.Commit())
	})
}

func (a *PostgresAdapter) RunTenant(ctx context.Context, tenantID string, fn func(context.Context) error) error {
	if tenantID == "" {
		return contracts.ErrInvalid
	}
	return a.run(ctx, "db.tx incident tenant", db.FeatureTxScope{Role: tenantRole, TenantID: tenantID}, fn)
}

func (a *PostgresAdapter) RunWorker(ctx context.Context, fn func(context.Context) error) error {
	return a.run(ctx, "db.tx incident worker", db.FeatureTxScope{Role: workerRole}, fn)
}

func originate(err error) error { return instrument.Originate(contracts.ErrorType(err), err) }

func exec(ctx context.Context, name, query string, args ...any) error {
	tx, ok := ctx.Value(txKey{}).(*sql.Tx)
	if !ok {
		return errors.New("incident repository requires a unit of work")
	}
	return instrument.HelperSpan(ctx, name, func(ctx context.Context) error {
		_, err := tx.ExecContext(ctx, query, args...)
		return originate(err)
	})
}

type scanner interface {
	Scan(dest ...any) error
}

func selectRows[T any](ctx context.Context, name, query string, scan func(scanner) (T, error), args ...any) ([]T, error) {
	tx, ok := ctx.Value(txKey{}).(*sql.Tx)
	if !ok {
		return nil, errors.New("incident repository requires a unit of work")
	}
	var out []T
	err := instrument.HelperSpan(ctx, name, func(ctx context.Context) error {
		rows, qErr := tx.QueryContext(ctx, query, args...)
		if qErr != nil {
			return originate(qErr)
		}
		defer rows.Close()
		for rows.Next() {
			item, scanErr := scan(rows)
			if scanErr != nil {
				return originate(scanErr)
			}
			out = append(out, item)
		}
		return originate(rows.Err())
	})
	return out, err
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
		&i.ResolvedAt, &i.ResolvedBy, &i.PostMortemReviewDueAt, &i.PostMortemActionsDueAt)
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
		i.PostMortemReviewDueAt, i.PostMortemActionsDueAt)
}

func (a *PostgresAdapter) LockIncident(ctx context.Context, tenantID, id string) (contracts.Incident, error) {
	return first(selectRows(ctx, "db.select incidents", queries.FlowLockIncident, scanIncident, tenantID, id))
}

func (a *PostgresAdapter) UpdateIncident(ctx context.Context, i contracts.Incident) error {
	return exec(ctx, "db.update incidents", queries.FlowUpdateIncident,
		i.TenantID, i.ID, i.Severity, i.State, i.Tier, i.Attempts, i.Version, i.NextEscalationAt, i.LastAlertAt,
		i.AcknowledgedAt, i.AcknowledgedBy, i.ResolvedAt, i.ResolvedBy, i.PostMortemReviewDueAt, i.PostMortemActionsDueAt, i.Title)
}

func (a *PostgresAdapter) ListIncidents(ctx context.Context, q contracts.ListQuery) ([]contracts.Incident, error) {
	return selectRows(ctx, "db.select incidents", queries.FlowListIncidents, scanIncident, q.TenantID, q.AfterID, q.Limit)
}

func (a *PostgresAdapter) AppendTimeline(ctx context.Context, e contracts.TimelineEntry) error {
	detail := e.Detail
	if detail == nil {
		detail = map[string]string{}
	}
	raw, err := json.Marshal(detail)
	if err != nil {
		return err
	}
	return exec(ctx, "db.insert incident_timeline", queries.FlowAppendTimeline,
		e.TenantID, e.ID, e.IncidentID, e.Kind, e.AlertKey, string(raw), e.OccurredAt)
}

func (a *PostgresAdapter) ClaimDue(ctx context.Context, now, leaseUntil time.Time, limit int) ([]contracts.Incident, error) {
	return selectRows(ctx, "db.update incidents", queries.FlowClaimDue, scanIncident, now, leaseUntil, limit)
}
