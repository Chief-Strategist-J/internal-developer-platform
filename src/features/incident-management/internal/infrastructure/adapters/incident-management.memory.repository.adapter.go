/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INCIDENT MANAGEMENT MEMORY ADAPTER (V.3 role 11, TS-02)

 1. Role:
    - Unit-tier Repository that passes the same conformance suite as Postgres.
 2. Invariants:
    - A failed unit of work restores the previous state. Never bound in production.
    - Zero inline comments below this header.
*/
package adapters

import (
	"context"
	"errors"
	"maps"
	"slices"
	"sort"
	"sync"
	"time"

	"internal-developer-platform/src/features/incident-management/internal/contracts"
)

type memoryDelivery struct {
	delivery    contracts.Delivery
	processedAt *time.Time
	attempts    int
}

type memoryKey struct{ tenant, id string }

type MemoryAdapter struct {
	mu        sync.Mutex
	inbox     map[memoryKey]memoryDelivery
	incidents map[memoryKey]contracts.Incident
	timeline  map[memoryKey]contracts.TimelineEntry
}

type memoryTxKey struct{}

func NewMemoryAdapter() *MemoryAdapter {
	return &MemoryAdapter{inbox: map[memoryKey]memoryDelivery{}, incidents: map[memoryKey]contracts.Incident{}, timeline: map[memoryKey]contracts.TimelineEntry{}}
}

func (a *MemoryAdapter) run(ctx context.Context, tenantID string, fn func(context.Context) error) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	inbox, incidents, timeline := maps.Clone(a.inbox), maps.Clone(a.incidents), maps.Clone(a.timeline)
	err := fn(context.WithValue(ctx, memoryTxKey{}, tenantID))
	if err != nil {
		a.inbox, a.incidents, a.timeline = inbox, incidents, timeline
	}
	return err
}

func (a *MemoryAdapter) RunTenant(ctx context.Context, tenantID string, fn func(context.Context) error) error {
	if tenantID == "" {
		return contracts.ErrInvalid
	}
	return a.run(ctx, tenantID, fn)
}

func (a *MemoryAdapter) RunWorker(ctx context.Context, fn func(context.Context) error) error {
	return a.run(ctx, "", fn)
}

func inUnit(ctx context.Context, tenantID string) error {
	scope, ok := ctx.Value(memoryTxKey{}).(string)
	if !ok {
		return errors.New("incident repository requires a unit of work")
	}
	if scope != "" && scope != tenantID {
		return contracts.ErrNotFound
	}
	return nil
}

func (a *MemoryAdapter) SaveDelivery(ctx context.Context, d contracts.Delivery, redeliverBefore time.Time) error {
	if err := inUnit(ctx, d.TenantID); err != nil {
		return err
	}
	key := memoryKey{d.TenantID, d.ID}
	old, ok := a.inbox[key]
	if !ok || (old.processedAt != nil && old.processedAt.Before(redeliverBefore)) {
		a.inbox[key] = memoryDelivery{delivery: d}
	}
	return nil
}

func (a *MemoryAdapter) PendingDeliveries(ctx context.Context, maxAttempts, limit int) ([]contracts.Delivery, error) {
	var out []contracts.Delivery
	for _, row := range a.inbox {
		if row.processedAt == nil && row.attempts < maxAttempts {
			out = append(out, row.delivery)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ReceivedAt.Before(out[j].ReceivedAt) })
	return out[:min(len(out), limit)], inUnit(ctx, "")
}

func (a *MemoryAdapter) LockDelivery(ctx context.Context, tenantID, id string) (contracts.Delivery, error) {
	row, ok := a.inbox[memoryKey{tenantID, id}]
	if !ok || row.processedAt != nil {
		return contracts.Delivery{}, contracts.ErrNotFound
	}
	return row.delivery, inUnit(ctx, tenantID)
}

func (a *MemoryAdapter) MarkProcessed(ctx context.Context, tenantID, id string, at time.Time) error {
	key := memoryKey{tenantID, id}
	row := a.inbox[key]
	row.processedAt = &at
	a.inbox[key] = row
	return inUnit(ctx, tenantID)
}

func (a *MemoryAdapter) MarkFailed(ctx context.Context, tenantID, id string) error {
	key := memoryKey{tenantID, id}
	row := a.inbox[key]
	row.attempts++
	a.inbox[key] = row
	return inUnit(ctx, tenantID)
}

func (a *MemoryAdapter) LockFingerprint(ctx context.Context, tenantID, _ string) error {
	return inUnit(ctx, tenantID)
}

func (a *MemoryAdapter) knows(q contracts.OpenQuery, incidentID string) bool {
	for _, e := range a.timeline {
		if e.TenantID == q.TenantID && e.IncidentID == incidentID && slices.Contains(q.AlertKeys, e.AlertKey) {
			return true
		}
	}
	return false
}

func (a *MemoryAdapter) FindOpen(ctx context.Context, q contracts.OpenQuery) (contracts.Incident, error) {
	var found contracts.Incident
	for _, inc := range a.incidents {
		if inc.TenantID != q.TenantID || inc.Fingerprint != q.Fingerprint || inc.State == contracts.StateResolved {
			continue
		}
		if (!inc.LastAlertAt.Before(q.Since) || a.knows(q, inc.ID)) && (found.ID == "" || inc.OpenedAt.After(found.OpenedAt)) {
			found = inc
		}
	}
	if found.ID == "" {
		return found, contracts.ErrNotFound
	}
	return found, inUnit(ctx, q.TenantID)
}

func (a *MemoryAdapter) InsertIncident(ctx context.Context, inc contracts.Incident) error {
	a.incidents[memoryKey{inc.TenantID, inc.ID}] = inc
	return inUnit(ctx, inc.TenantID)
}

func (a *MemoryAdapter) LockIncident(ctx context.Context, tenantID, id string) (contracts.Incident, error) {
	inc, ok := a.incidents[memoryKey{tenantID, id}]
	if !ok {
		return inc, contracts.ErrNotFound
	}
	return inc, inUnit(ctx, tenantID)
}

func (a *MemoryAdapter) UpdateIncident(ctx context.Context, inc contracts.Incident) error {
	a.incidents[memoryKey{inc.TenantID, inc.ID}] = inc
	return inUnit(ctx, inc.TenantID)
}

func (a *MemoryAdapter) ListIncidents(ctx context.Context, q contracts.ListQuery) ([]contracts.Incident, error) {
	var out []contracts.Incident
	for _, inc := range a.incidents {
		if inc.TenantID == q.TenantID && inc.ID > q.AfterID {
			out = append(out, inc)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out[:min(len(out), q.Limit)], inUnit(ctx, q.TenantID)
}

func (a *MemoryAdapter) AppendTimeline(ctx context.Context, e contracts.TimelineEntry) error {
	key := memoryKey{e.TenantID, e.ID}
	if _, ok := a.timeline[key]; !ok {
		a.timeline[key] = e
	}
	return inUnit(ctx, e.TenantID)
}

func (a *MemoryAdapter) ClaimDue(ctx context.Context, now, leaseUntil time.Time, limit int) ([]contracts.Incident, error) {
	var out []contracts.Incident
	for key, inc := range a.incidents {
		if len(out) == limit || inc.NextEscalationAt == nil || inc.NextEscalationAt.After(now) {
			continue
		}
		inc.NextEscalationAt = &leaseUntil
		a.incidents[key] = inc
		out = append(out, inc)
	}
	return out, inUnit(ctx, "")
}

func (a *MemoryAdapter) Timeline(tenantID, incidentID, kind string) int {
	a.mu.Lock()
	defer a.mu.Unlock()
	count := 0
	for _, e := range a.timeline {
		if e.TenantID == tenantID && e.IncidentID == incidentID && e.Kind == kind {
			count++
		}
	}
	return count
}
