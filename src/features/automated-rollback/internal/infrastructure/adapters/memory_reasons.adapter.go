/*
ALGORITHM & ARCHITECTURE BLUEPRINT: MEMORY ROLLBACK REASONS REPOSITORY (V.3 role 11)

1. Purpose: tenant-scoped in-memory reasons for the memory repository (no global standard rows in memory).
2. Invariants: zero inline comments below this header.
*/
package adapters

import (
	"context"
	"sort"

	"internal-developer-platform/src/features/automated-rollback/internal/contracts"
)

func (m *MemoryRepositoryAdapter) ListReasons(_ context.Context, tenantID string) ([]contracts.RollbackReason, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := []contracts.RollbackReason{}
	for _, r := range m.reasons[tenantID] {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Code < out[j].Code })
	return out, nil
}

func (m *MemoryRepositoryAdapter) CreateReason(_ context.Context, tenantID, _ string, reason contracts.RollbackReason) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.reasons == nil {
		m.reasons = map[string]map[string]contracts.RollbackReason{}
	}
	if m.reasons[tenantID] == nil {
		m.reasons[tenantID] = map[string]contracts.RollbackReason{}
	}
	if _, exists := m.reasons[tenantID][reason.Code]; exists {
		return false, nil
	}
	m.reasons[tenantID][reason.Code] = reason
	return true, nil
}
