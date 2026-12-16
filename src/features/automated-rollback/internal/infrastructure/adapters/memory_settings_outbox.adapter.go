/*
ALGORITHM & ARCHITECTURE BLUEPRINT: MEMORY SETTINGS & OUTBOX STORE (V.3 role 11, DM-14)

1. Purpose:
   - In-memory twin of the Postgres settings and outbox relay store; pinned to identical behavior by the
     repository conformance test.
2. Invariants:
   - Tenant-keyed; never returns another tenant's settings. Zero inline comments below this header.
*/

package adapters

import (
	"context"

	"internal-developer-platform/src/features/automated-rollback/internal/contracts"
	sharederrors "internal-developer-platform/src/shared/errors"
)

type memOutbox struct {
	rec       contracts.OutboxRecord
	published bool
	parked    bool
}

func (m *MemoryRepositoryAdapter) GetSettings(_ context.Context, tenantID string) (*contracts.TenantSettings, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	ts, ok := m.settings[tenantID]
	if !ok {
		return nil, nil
	}
	cp := ts
	cp.Overrides = make(map[string]any, len(ts.Overrides))
	for k, v := range ts.Overrides {
		cp.Overrides[k] = v
	}
	return &cp, nil
}

func (m *MemoryRepositoryAdapter) SaveSettings(_ context.Context, next contracts.TenantSettings, expected int64) (contracts.TenantSettings, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	cur, ok := m.settings[next.TenantID]
	if (!ok && expected != 0) || (ok && cur.Version != expected) {
		return contracts.TenantSettings{}, sharederrors.NewPreconditionFailedError("settings version does not match the current version")
	}
	next.Version = expected + 1
	m.settings[next.TenantID] = next
	m.appendOutboxLocked(next.TenantID, next.TenantID, string(contracts.LedgerEventSettingsChanged),
		map[string]any{"tenantId": next.TenantID, "version": next.Version, "updatedBy": next.UpdatedBy, "settings": next.Overrides})
	return next, nil
}

func (m *MemoryRepositoryAdapter) FetchUnpublishedOutbox(_ context.Context, limit int) ([]contracts.OutboxRecord, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]contracts.OutboxRecord, 0)
	for _, o := range m.outbox {
		if len(out) >= limit {
			break
		}
		if !o.published && !o.parked {
			out = append(out, o.rec)
		}
	}
	return out, nil
}

func (m *MemoryRepositoryAdapter) MarkOutboxPublished(_ context.Context, rec contracts.OutboxRecord) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.outbox {
		if m.outbox[i].rec.ID == rec.ID {
			m.outbox[i].published = true
		}
	}
	return nil
}

func (m *MemoryRepositoryAdapter) RecordOutboxFailure(_ context.Context, rec contracts.OutboxRecord, maxAttempts int, _ string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.outbox {
		if m.outbox[i].rec.ID == rec.ID && !m.outbox[i].published {
			m.outbox[i].rec.Attempts++
			m.outbox[i].parked = m.outbox[i].rec.Attempts >= maxAttempts
			return m.outbox[i].parked, nil
		}
	}
	return false, nil
}
