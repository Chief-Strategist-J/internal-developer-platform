/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IN-MEMORY REPOSITORY ADAPTER (V.3 role 11, Testing)

1. Purpose:
   - Provides thread-safe in-memory RepositoryPort implementation for unit and conformance tests.
2. Invariants:
   - Mirrors PostgreSQL tenant isolation, version CAS, and freeze persistence semantics.
   - Zero inline comments below this header.
*/

package adapters

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"

	"internal-developer-platform/src/features/automated-rollback/internal/contracts"
	sharederrors "internal-developer-platform/src/shared/errors"
)

type MemoryRepositoryAdapter struct {
	mu       sync.RWMutex
	events   map[string]contracts.RollbackEvent
	freezes  map[string]contracts.ServiceFreeze
	outbox   []memOutbox
	settings map[string]contracts.TenantSettings
	reasons  map[string]map[string]contracts.RollbackReason
}

func NewMemoryRepositoryAdapter() *MemoryRepositoryAdapter {
	return &MemoryRepositoryAdapter{
		events:   make(map[string]contracts.RollbackEvent),
		freezes:  make(map[string]contracts.ServiceFreeze),
		settings: make(map[string]contracts.TenantSettings),
	}
}

func (m *MemoryRepositoryAdapter) AppendOutboxEvent(_ context.Context, tenantID, aggregateID, eventType string, payload any) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.appendOutboxLocked(tenantID, aggregateID, eventType, payload)
	return nil
}

func (m *MemoryRepositoryAdapter) appendOutboxLocked(tenantID, aggregateID, eventType string, payload any) {
	body, _ := json.Marshal(map[string]any{"eventType": eventType, "payload": payload})
	m.outbox = append(m.outbox, memOutbox{rec: contracts.OutboxRecord{
		ID: uuid.NewString(), TenantID: tenantID, AggregateID: aggregateID, EventType: eventType, Payload: body, OccurredAt: time.Now().UTC(),
	}})
}

func eventKey(tenantID, publicID string) string {
	return fmt.Sprintf("%s::%s", tenantID, publicID)
}

func freezeKey(tenantID, serviceName string) string {
	return fmt.Sprintf("%s::%s", tenantID, serviceName)
}

func (m *MemoryRepositoryAdapter) GetServiceFreeze(_ context.Context, tenantID, serviceName string) (*contracts.ServiceFreeze, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	f, ok := m.freezes[freezeKey(tenantID, serviceName)]
	if !ok {
		return nil, nil
	}
	cp := f
	cp.RolledBackSHAs = append([]string(nil), f.RolledBackSHAs...)
	return &cp, nil
}

func (m *MemoryRepositoryAdapter) SaveRollbackAndFreeze(_ context.Context, event contracts.RollbackEvent, freeze contracts.ServiceFreeze, eventType string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	fk := freezeKey(freeze.TenantID, freeze.ServiceName)
	if existing, ok := m.freezes[fk]; ok {
		if existing.Version != freeze.Version {
			return sharederrors.NewConflictError("concurrent freeze version conflict")
		}
		freeze.Version++
	}
	m.events[eventKey(event.TenantID, event.PublicID)] = event
	cp := freeze
	cp.RolledBackSHAs = append([]string(nil), freeze.RolledBackSHAs...)
	m.freezes[fk] = cp
	m.appendOutboxLocked(event.TenantID, event.PublicID, eventType, event)
	return nil
}

func (m *MemoryRepositoryAdapter) GetRollbackByPublicID(_ context.Context, tenantID, publicID string) (*contracts.RollbackEvent, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	ev, ok := m.events[eventKey(tenantID, publicID)]
	if !ok {
		return nil, sharederrors.NewNotFoundError("rollback event not found")
	}
	cp := ev
	return &cp, nil
}

func (m *MemoryRepositoryAdapter) ListRollbacks(_ context.Context, tenantID string) ([]contracts.RollbackEvent, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]contracts.RollbackEvent, 0)
	for _, ev := range m.events {
		if ev.TenantID == tenantID {
			out = append(out, ev)
		}
	}
	return out, nil
}

func (m *MemoryRepositoryAdapter) UpdateRollbackStatus(_ context.Context, event contracts.RollbackEvent, eventType string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := eventKey(event.TenantID, event.PublicID)
	existing, ok := m.events[k]
	if !ok {
		return sharederrors.NewNotFoundError("rollback event not found")
	}
	if existing.Version != event.Version {
		return sharederrors.NewConflictError("concurrent rollback version conflict")
	}
	event.Version++
	m.events[k] = event
	m.appendOutboxLocked(event.TenantID, event.PublicID, eventType, event)
	return nil
}

func (m *MemoryRepositoryAdapter) ResetServiceBreaker(_ context.Context, freeze contracts.ServiceFreeze, eventType string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	fk := freezeKey(freeze.TenantID, freeze.ServiceName)
	existing, ok := m.freezes[fk]
	if !ok {
		return sharederrors.NewNotFoundError("service freeze not found")
	}
	if existing.Version != freeze.Version {
		return sharederrors.NewConflictError("concurrent freeze version conflict")
	}
	freeze.Version++
	m.freezes[fk] = freeze
	m.appendOutboxLocked(freeze.TenantID, freeze.ServiceName, eventType, freeze)
	return nil
}
