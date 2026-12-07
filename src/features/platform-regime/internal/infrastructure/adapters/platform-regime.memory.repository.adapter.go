/*
ALGORITHM & ARCHITECTURE BLUEPRINT: PLATFORM REGIME MEMORY REPOSITORY ADAPTER

1. In-Memory Store Adapter:
  - Thread-safe in-memory adapter for hermetic testing and runtime fallback.
  - Enforces Tier-4 infrastructure spans for all operations.
  - Zero comments inside method bodies.
*/
package adapters

import (
	"context"
	"sync"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/platform-regime/internal/contracts"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/errors"
)

type MemoryPlatformRegimeRepositoryAdapter struct {
	mu      sync.RWMutex
	records map[string]contracts.PlatformRegimePolicyRecord
}

func NewMemoryPlatformRegimeRepositoryAdapter() *MemoryPlatformRegimeRepositoryAdapter {
	return &MemoryPlatformRegimeRepositoryAdapter{
		records: make(map[string]contracts.PlatformRegimePolicyRecord),
	}
}

func (m *MemoryPlatformRegimeRepositoryAdapter) Save(ctx context.Context, record contracts.PlatformRegimePolicyRecord) error {
	return instrument.ClientSpan(ctx, "memory.regime.save", func(ctx context.Context) error {
		if m == nil {
			return errors.NewDownstreamUnavailableError("memory regime repository unavailable: fail-closed")
		}
		instrument.SetAttrs(ctx, attribute.String("tenant.id", record.TenantID))
		m.mu.Lock()
		defer m.mu.Unlock()
		if record.Status == contracts.RegimeStatusActive {
			m.supersedeActiveLocked(record.TenantID)
		}
		m.records[record.ID] = record
		return nil
	})
}

func (m *MemoryPlatformRegimeRepositoryAdapter) supersedeActiveLocked(tenantID string) {
	for k, v := range m.records {
		if v.TenantID == tenantID && v.Status == contracts.RegimeStatusActive {
			v.Status = contracts.RegimeStatusSuperseded
			m.records[k] = v
		}
	}
}

func (m *MemoryPlatformRegimeRepositoryAdapter) GetActive(ctx context.Context, tenantID string) (*contracts.PlatformRegimePolicyRecord, error) {
	return instrument.ClientSpanResult(ctx, "memory.regime.get_active", func(ctx context.Context) (*contracts.PlatformRegimePolicyRecord, error) {
		if m == nil {
			return nil, errors.NewDownstreamUnavailableError("memory regime repository unavailable: fail-closed")
		}
		instrument.SetAttrs(ctx, attribute.String("tenant.id", tenantID))
		m.mu.RLock()
		defer m.mu.RUnlock()
		for _, v := range m.records {
			if v.TenantID == tenantID && v.Status == contracts.RegimeStatusActive {
				rec := v
				return &rec, nil
			}
		}
		return nil, errors.NewNotFoundError("active platform regime policy not found")
	})
}

func (m *MemoryPlatformRegimeRepositoryAdapter) GetByID(ctx context.Context, tenantID string, id string) (*contracts.PlatformRegimePolicyRecord, error) {
	return instrument.ClientSpanResult(ctx, "memory.regime.get_by_id", func(ctx context.Context) (*contracts.PlatformRegimePolicyRecord, error) {
		if m == nil {
			return nil, errors.NewDownstreamUnavailableError("memory regime repository unavailable: fail-closed")
		}
		instrument.SetAttrs(ctx, attribute.String("tenant.id", tenantID))
		m.mu.RLock()
		defer m.mu.RUnlock()
		rec, exists := m.records[id]
		if !exists || rec.TenantID != tenantID {
			return nil, errors.NewNotFoundError("platform regime policy not found")
		}
		return &rec, nil
	})
}
