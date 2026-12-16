/*
ALGORITHM & ARCHITECTURE BLUEPRINT: PLATFORM AUDIT TRAIL MEMORY ADAPTER (V.3 role 11, invariant A, TS-02)

 1. Role:
    - In-memory fake of AuditOutboxPort, AuditEventStorePort and UnitOfWork for the unit tier.
    - Passes the same conformance suite as the postgres adapter.
 2. Invariants:
    - Ledger has no update or delete path; duplicates are idempotent; tenant reads never cross tenants.
    - Zero inline comments below this header.
*/
package adapters

import (
	"context"
	"database/sql"
	"slices"
	"sort"
	"sync"
	"time"

	"internal-developer-platform/src/features/platform-audit-trail/internal/contracts"
)

type outboxEntry struct {
	event       contracts.AuditEvent
	published   bool
	publishedAt time.Time
	attempts    int
}

type MemoryAdapter struct {
	mu     sync.Mutex
	outbox map[string]*outboxEntry
	events map[string]contracts.AuditEvent
	inbox  map[string]time.Time
}

func NewMemoryAdapter() *MemoryAdapter {
	return &MemoryAdapter{outbox: map[string]*outboxEntry{}, events: map[string]contracts.AuditEvent{}}
}

func memoryKey(tenantID, eventID string) string { return tenantID + "/" + eventID }

func (m *MemoryAdapter) Run(ctx context.Context, fn func(ctx context.Context) error) error {
	return fn(ctx)
}

func (m *MemoryAdapter) Append(_ context.Context, tx *sql.Tx, ev contracts.AuditEvent) error {
	if tx == nil && ev.Tier == contracts.Tier0 {
		return contracts.ErrTxRequired
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	key := memoryKey(ev.TenantID, ev.ID)
	if _, exists := m.outbox[key]; exists {
		return contracts.ErrDuplicateEvent
	}
	m.outbox[key] = &outboxEntry{event: ev}
	return nil
}

func sortEvents(events []contracts.AuditEvent) {
	sort.Slice(events, func(i, j int) bool {
		return events[i].Time.Before(events[j].Time) || (events[i].Time.Equal(events[j].Time) && events[i].ID < events[j].ID)
	})
}

func (m *MemoryAdapter) ClaimPending(_ context.Context, limit int) ([]contracts.PendingEvent, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var events []contracts.AuditEvent
	for _, entry := range m.outbox {
		if !entry.published {
			events = append(events, entry.event)
		}
	}
	sortEvents(events)
	sort.SliceStable(events, func(i, j int) bool { return m.attemptsOf(events[i]) < m.attemptsOf(events[j]) })
	if limit > 0 && len(events) > limit {
		events = events[:limit]
	}
	pending := make([]contracts.PendingEvent, len(events))
	for i, ev := range events {
		pending[i] = contracts.PendingEvent{AuditEvent: ev}
	}
	return pending, nil
}

func (m *MemoryAdapter) attemptsOf(ev contracts.AuditEvent) int {
	return m.outbox[memoryKey(ev.TenantID, ev.ID)].attempts
}

func (m *MemoryAdapter) MarkFailed(_ context.Context, tenantID, eventID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if entry, ok := m.outbox[memoryKey(tenantID, eventID)]; ok {
		entry.attempts++
	}
	return nil
}

func (m *MemoryAdapter) PruneOutbox(_ context.Context, retention contracts.Retention) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var removed int64
	for key, entry := range m.outbox {
		if entry.published && time.Since(entry.publishedAt) > retention {
			delete(m.outbox, key)
			removed++
		}
	}
	return removed, nil
}

func (m *MemoryAdapter) MarkPublished(_ context.Context, tenantID, eventID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if entry, ok := m.outbox[memoryKey(tenantID, eventID)]; ok {
		entry.published, entry.publishedAt = true, time.Now()
	}
	return nil
}

func (m *MemoryAdapter) Insert(_ context.Context, ev contracts.AuditEvent) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := memoryKey(ev.TenantID, ev.ID)
	if _, exists := m.events[key]; exists {
		return false, nil
	}
	m.events[key] = ev
	return true, nil
}

func (m *MemoryAdapter) ListByTenant(_ context.Context, tenantID, afterID string, limit int) ([]contracts.AuditEvent, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []contracts.AuditEvent
	for _, ev := range m.events {
		if ev.TenantID == tenantID {
			out = append(out, ev)
		}
	}
	sortEvents(out)
	if afterID != "" {
		at := slices.IndexFunc(out, func(ev contracts.AuditEvent) bool { return ev.ID == afterID })
		if at < 0 {
			return nil, contracts.ErrCursorNotFound
		}
		out = out[at+1:]
	}
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (m *MemoryAdapter) IsPublished(tenantID, eventID string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	entry, ok := m.outbox[memoryKey(tenantID, eventID)]
	return ok && entry.published
}

func (m *MemoryAdapter) RunTenant(_ context.Context, _ string, fn func(tx *sql.Tx) error) error {
	return fn(nil)
}

func (m *MemoryAdapter) MarkProcessed(_ context.Context, _ *sql.Tx, ev contracts.InboundEvent) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.inbox == nil {
		m.inbox = map[string]time.Time{}
	}
	key := memoryKey(ev.TenantID, ev.ID)
	if _, seen := m.inbox[key]; seen {
		return false, nil
	}
	m.inbox[key] = time.Now()
	return true, nil
}

func (m *MemoryAdapter) PruneProcessed(_ context.Context, retention contracts.Retention) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var removed int64
	for key, at := range m.inbox {
		if time.Since(at) > retention {
			delete(m.inbox, key)
			removed++
		}
	}
	return removed, nil
}
