/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INCIDENT MANAGEMENT STORE PORTS (V.3 role 10, D-03, I-52)

 1. Role:
    - Inbox, incident and timeline stores work inside a tenant unit of work; claims work inside a worker unit of work.
 2. Invariants:
    - Every method fails outside a unit of work. Zero inline comments below this header.
*/
package ports

import (
	"context"
	"time"

	"internal-developer-platform/src/features/incident-management/internal/contracts"
)

type UnitOfWork interface {
	RunTenant(ctx context.Context, tenantID string, fn func(ctx context.Context) error) error
	RunWorker(ctx context.Context, fn func(ctx context.Context) error) error
}

type Inbox interface {
	SaveDelivery(ctx context.Context, d contracts.Delivery, redeliverBefore time.Time) error
	PendingDeliveries(ctx context.Context, maxAttempts, limit int) ([]contracts.Delivery, error)
	LockDelivery(ctx context.Context, tenantID, id string) (contracts.Delivery, error)
	MarkProcessed(ctx context.Context, tenantID, id string, at time.Time) error
	MarkFailed(ctx context.Context, tenantID, id string) error
}

type IncidentStore interface {
	LockFingerprint(ctx context.Context, tenantID, fingerprint string) error
	FindOpen(ctx context.Context, q contracts.OpenQuery) (contracts.Incident, error)
	InsertIncident(ctx context.Context, inc contracts.Incident) error
	LockIncident(ctx context.Context, tenantID, id string) (contracts.Incident, error)
	UpdateIncident(ctx context.Context, inc contracts.Incident) error
	ListIncidents(ctx context.Context, q contracts.ListQuery) ([]contracts.Incident, error)
	GetIncident(ctx context.Context, tenantID, id string) (contracts.Incident, error)
	ListTimeline(ctx context.Context, q contracts.TimelineQuery) ([]contracts.TimelineEntry, error)
	CountOpen(ctx context.Context, tenantID string) (int, error)
	ListOpen(ctx context.Context, tenantID string, limit int) ([]contracts.Incident, error)
	ListResolvedSince(ctx context.Context, tenantID string, since time.Time, limit int) ([]contracts.Incident, error)
	AppendTimeline(ctx context.Context, entry contracts.TimelineEntry) error
	AppendOutbox(ctx context.Context, ev contracts.OutboxEvent) error
}

type EscalationQueue interface {
	ClaimDue(ctx context.Context, now, leaseUntil time.Time, limit int) ([]contracts.Incident, error)
}

type HandoffStore interface {
	SnapshotOpenIncidents(ctx context.Context, tenantID, userID string, limit int) ([]contracts.HandoffNote, error)
	InsertHandoff(ctx context.Context, h contracts.Handoff) error
	GetHandoff(ctx context.Context, tenantID, id string) (contracts.Handoff, error)
	LockHandoff(ctx context.Context, tenantID, id string) (contracts.Handoff, error)
	ListHandoffs(ctx context.Context, q contracts.HandoffQuery) ([]contracts.Handoff, error)
	UpdateHandoffNote(ctx context.Context, tenantID, handoffID string, note contracts.HandoffNote) error
	UpdateHandoff(ctx context.Context, h contracts.Handoff) error
	DueHandoffs(ctx context.Context, now time.Time, limit int) ([]contracts.DueHandoff, error)
	MarkHandoffEscalation(ctx context.Context, tenantID, id string, escalatedAt *time.Time, triedAt time.Time) error
	GetHandoffSettings(ctx context.Context, tenantID string) (contracts.HandoffSettings, error)
	SaveHandoffSettings(ctx context.Context, s contracts.HandoffSettings, actor string, at time.Time) (int, error)
}

type Repository interface {
	UnitOfWork
	Inbox
	IncidentStore
	EscalationQueue
	HandoffStore
	OncallStore
}
