/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INCIDENT MANAGEMENT HANDOFF ADAPTER (V.3 role 11)

 1. Role:
    - Handoff storage inside the tenant unit of work of the incident adapter.
 2. Invariants:
    - Every statement needs a unit of work. Zero inline comments below this header.
*/
package adapters

import (
	"context"
	"time"

	"internal-developer-platform/src/features/incident-management/internal/contracts"
	"internal-developer-platform/src/features/incident-management/internal/infrastructure/queries"
)

func scanSnapshot(row scanner) (n contracts.HandoffNote, err error) {
	err = row.Scan(&n.IncidentID, &n.Text, &n.Severity, &n.StateAtSnapshot)
	return n, err
}

func scanHandoff(row scanner) (h contracts.Handoff, err error) {
	err = row.Scan(&h.ID, &h.TenantID, &h.FromUserID, &h.ToUserID, &h.State, &h.Version, &h.CreatedAt, &h.AcceptedAt, &h.EscalatedAt)
	return h, err
}

func scanHandoffNote(row scanner) (n contracts.HandoffNote, err error) {
	err = row.Scan(&n.Position, &n.IncidentID, &n.Text, &n.Severity, &n.StateAtSnapshot, &n.CurrentState,
		&n.NeedsConfirmation, &n.DueAt, &n.ReadBackAt, &n.OwnerUserID, &n.ConfirmedAt)
	return n, err
}

func (a *PostgresAdapter) SnapshotOpenIncidents(ctx context.Context, tenantID, userID string, limit int) ([]contracts.HandoffNote, error) {
	return selectRows(ctx, "db.select incidents", queries.FlowSnapshotOpenIncidents, scanSnapshot, tenantID, userID, limit)
}

func (a *PostgresAdapter) InsertHandoff(ctx context.Context, h contracts.Handoff) error {
	err := exec(ctx, "db.insert oncall_handoffs", queries.FlowInsertHandoff,
		h.ID, h.TenantID, h.FromUserID, h.ToUserID, h.State, h.Version, h.CreatedAt, h.AcceptedAt)
	for _, n := range h.Notes {
		if err != nil {
			return err
		}
		err = exec(ctx, "db.insert oncall_handoff_notes", queries.FlowInsertHandoffNote,
			h.TenantID, h.ID, n.Position, n.IncidentID, n.Text, n.Severity, n.StateAtSnapshot, n.NeedsConfirmation, n.DueAt)
	}
	return err
}

func (a *PostgresAdapter) handoff(ctx context.Context, query, tenantID, id string) (contracts.Handoff, error) {
	found, err := selectRows(ctx, "db.select oncall_handoffs", query, scanHandoff, tenantID, id)
	if err != nil {
		return contracts.Handoff{}, err
	}
	if len(found) == 0 {
		return contracts.Handoff{}, contracts.ErrHandoffNotFound
	}
	h := found[0]
	h.Notes, err = selectRows(ctx, "db.select oncall_handoff_notes", queries.FlowListHandoffNotes, scanHandoffNote, tenantID, id)
	return h, err
}

func (a *PostgresAdapter) GetHandoff(ctx context.Context, tenantID, id string) (contracts.Handoff, error) {
	return a.handoff(ctx, queries.FlowGetHandoff, tenantID, id)
}

func (a *PostgresAdapter) LockHandoff(ctx context.Context, tenantID, id string) (contracts.Handoff, error) {
	return a.handoff(ctx, queries.FlowLockHandoff, tenantID, id)
}

func (a *PostgresAdapter) ListHandoffs(ctx context.Context, q contracts.HandoffQuery) ([]contracts.Handoff, error) {
	return selectRows(ctx, "db.select oncall_handoffs", queries.FlowListHandoffs, scanHandoff, q.TenantID, q.BeforeAt, q.BeforeID, q.Limit)
}

func (a *PostgresAdapter) UpdateHandoffNote(ctx context.Context, tenantID, handoffID string, n contracts.HandoffNote) error {
	return exec(ctx, "db.update oncall_handoff_notes", queries.FlowUpdateHandoffNote,
		tenantID, handoffID, n.Position, n.ReadBackAt, n.OwnerUserID, n.ConfirmedAt)
}

func (a *PostgresAdapter) UpdateHandoff(ctx context.Context, h contracts.Handoff) error {
	return exec(ctx, "db.update oncall_handoffs", queries.FlowUpdateHandoff, h.TenantID, h.ID, h.State, h.Version, h.AcceptedAt)
}

func scanDueHandoff(row scanner) (d contracts.DueHandoff, err error) {
	err = row.Scan(&d.TenantID, &d.HandoffID, &d.NotifyTarget)
	return d, err
}

func (a *PostgresAdapter) DueHandoffs(ctx context.Context, now time.Time, limit int) ([]contracts.DueHandoff, error) {
	return selectRows(ctx, "db.select oncall_handoffs", queries.FlowDueHandoffs, scanDueHandoff, now, limit)
}

func (a *PostgresAdapter) MarkHandoffEscalation(ctx context.Context, tenantID, id string, escalatedAt *time.Time, triedAt time.Time) error {
	return exec(ctx, "db.update oncall_handoffs", queries.FlowMarkHandoffEscalation, tenantID, id, escalatedAt, triedAt)
}

func (a *PostgresAdapter) GetHandoffSettings(ctx context.Context, tenantID string) (contracts.HandoffSettings, error) {
	found, err := selectRows(ctx, "db.select oncall_handoff_settings", queries.FlowGetHandoffSettings, func(row scanner) (s contracts.HandoffSettings, err error) {
		err = row.Scan(&s.GraceMinutes, &s.NotifyTarget, &s.Version)
		return s, err
	}, tenantID)
	out := contracts.HandoffSettings{}
	if len(found) > 0 {
		out = found[0]
	}
	out.TenantID = tenantID
	return out, err
}

func (a *PostgresAdapter) SaveHandoffSettings(ctx context.Context, s contracts.HandoffSettings, actor string, at time.Time) (int, error) {
	query, args := queries.FlowInsertHandoffSettings, []any{s.TenantID, s.GraceMinutes, s.NotifyTarget, actor, at}
	if s.Version > 0 {
		query, args = queries.FlowUpdateHandoffSettings, append(args, s.Version)
	}
	saved, err := selectRows(ctx, "db.upsert oncall_handoff_settings", query, func(row scanner) (v int, err error) {
		err = row.Scan(&v)
		return v, err
	}, args...)
	if err == nil && len(saved) == 0 {
		return 0, contracts.ErrHandoffSettingsStale
	}
	if err != nil {
		return 0, err
	}
	return saved[0], nil
}
