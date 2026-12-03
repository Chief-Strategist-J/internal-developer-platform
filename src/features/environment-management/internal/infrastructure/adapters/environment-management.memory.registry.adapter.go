/*
ALGORITHM & ARCHITECTURE BLUEPRINT: MEMORY REGISTRY ADAPTER (V.3 role 09)

 1. Role:
    - Thread-safe in-memory implementation of EnvironmentRegistryRepositoryPort.
 2. Invariants:
    - Zero inline comments below this header.
*/
package adapters

import (
	"context"
	"errors"
	"sync"
	"time"

	"internal-developer-platform/src/features/environment-management/internal/contracts"
)

var ErrRegistryNotFound = errors.New("registry record not found")

type MemoryRegistryAdapter struct {
	mu          sync.RWMutex
	classes     map[string]contracts.EnvironmentClass
	types       map[string]contracts.EnvironmentType
	envs        map[string]contracts.Environment
	previews    map[string]contracts.EphemeralPreview
	flows       map[string]contracts.CrossEnvFlow
	promotions  map[string]contracts.Promotion
	accessReqs  map[string]contracts.AccessRequest
	retiredIDs  map[string]time.Time
}

func NewMemoryRegistryAdapter() *MemoryRegistryAdapter {
	return &MemoryRegistryAdapter{
		classes:    make(map[string]contracts.EnvironmentClass),
		types:      make(map[string]contracts.EnvironmentType),
		envs:       make(map[string]contracts.Environment),
		previews:   make(map[string]contracts.EphemeralPreview),
		flows:      make(map[string]contracts.CrossEnvFlow),
		promotions: make(map[string]contracts.Promotion),
		accessReqs: make(map[string]contracts.AccessRequest),
		retiredIDs: make(map[string]time.Time),
	}
}

func (m *MemoryRegistryAdapter) UpsertEnvClass(_ context.Context, c contracts.EnvironmentClass) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.classes[c.ID] = c
	return nil
}

func (m *MemoryRegistryAdapter) GetEnvClass(_ context.Context, idOrName string) (contracts.EnvironmentClass, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if c, ok := m.classes[idOrName]; ok {
		return c, nil
	}
	for _, c := range m.classes {
		if c.Name == idOrName {
			return c, nil
		}
	}
	return contracts.EnvironmentClass{}, ErrRegistryNotFound
}

func (m *MemoryRegistryAdapter) ListEnvClasses(_ context.Context) ([]contracts.EnvironmentClass, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]contracts.EnvironmentClass, 0, len(m.classes))
	for _, c := range m.classes {
		out = append(out, c)
	}
	return out, nil
}

func (m *MemoryRegistryAdapter) UpsertEnvType(_ context.Context, t contracts.EnvironmentType) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.types[t.ID] = t
	return nil
}

func (m *MemoryRegistryAdapter) GetEnvType(_ context.Context, idOrName string) (contracts.EnvironmentType, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if t, ok := m.types[idOrName]; ok {
		return t, nil
	}
	for _, t := range m.types {
		if t.Name == idOrName {
			return t, nil
		}
	}
	return contracts.EnvironmentType{}, ErrRegistryNotFound
}

func (m *MemoryRegistryAdapter) ListEnvTypes(_ context.Context) ([]contracts.EnvironmentType, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]contracts.EnvironmentType, 0, len(m.types))
	for _, t := range m.types {
		out = append(out, t)
	}
	return out, nil
}

func (m *MemoryRegistryAdapter) SaveEnvironment(_ context.Context, env contracts.Environment) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.envs[env.EnvUID] = env
	return nil
}

func (m *MemoryRegistryAdapter) GetEnvironment(_ context.Context, envUID string) (contracts.Environment, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	env, ok := m.envs[envUID]
	if !ok {
		return contracts.Environment{}, ErrRegistryNotFound
	}
	return env, nil
}

func (m *MemoryRegistryAdapter) ListEnvironments(_ context.Context, tenantRef string) ([]contracts.Environment, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]contracts.Environment, 0)
	for _, env := range m.envs {
		if tenantRef == "" || env.TenantRef == tenantRef {
			out = append(out, env)
		}
	}
	return out, nil
}

func (m *MemoryRegistryAdapter) IsProjectIDRetired(_ context.Context, projectID string) (bool, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	_, ok := m.retiredIDs[projectID]
	return ok, nil
}

func (m *MemoryRegistryAdapter) RetireProjectID(_ context.Context, projectID string, retiredAt time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.retiredIDs[projectID] = retiredAt
	return nil
}

func (m *MemoryRegistryAdapter) SavePreview(_ context.Context, p contracts.EphemeralPreview) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.previews[p.ID] = p
	return nil
}

func (m *MemoryRegistryAdapter) GetPreview(_ context.Context, id string) (contracts.EphemeralPreview, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	p, ok := m.previews[id]
	if !ok {
		return contracts.EphemeralPreview{}, ErrRegistryNotFound
	}
	return p, nil
}

func (m *MemoryRegistryAdapter) ListExpiredPreviews(_ context.Context, now time.Time) ([]contracts.EphemeralPreview, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]contracts.EphemeralPreview, 0)
	for _, p := range m.previews {
		if p.State != contracts.EnvironmentStateRetired && !p.ReapAt.After(now) {
			out = append(out, p)
		}
	}
	return out, nil
}

func (m *MemoryRegistryAdapter) SaveFlow(_ context.Context, f contracts.CrossEnvFlow) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.flows[f.ID] = f
	return nil
}

func (m *MemoryRegistryAdapter) GetFlow(_ context.Context, id string) (contracts.CrossEnvFlow, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	f, ok := m.flows[id]
	if !ok {
		return contracts.CrossEnvFlow{}, ErrRegistryNotFound
	}
	return f, nil
}

func (m *MemoryRegistryAdapter) ListFlowsByEnv(_ context.Context, envUID string) ([]contracts.CrossEnvFlow, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]contracts.CrossEnvFlow, 0)
	for _, f := range m.flows {
		if f.SourceEnv == envUID || f.TargetEnv == envUID {
			out = append(out, f)
		}
	}
	return out, nil
}

func (m *MemoryRegistryAdapter) SavePromotion(_ context.Context, p contracts.Promotion) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.promotions[p.ID] = p
	return nil
}

func (m *MemoryRegistryAdapter) GetPromotion(_ context.Context, id string) (contracts.Promotion, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	p, ok := m.promotions[id]
	if !ok {
		return contracts.Promotion{}, ErrRegistryNotFound
	}
	return p, nil
}

func (m *MemoryRegistryAdapter) SaveAccessRequest(_ context.Context, a contracts.AccessRequest) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.accessReqs[a.ID] = a
	return nil
}

func (m *MemoryRegistryAdapter) ListAccessRequestsByEnv(_ context.Context, envUID string) ([]contracts.AccessRequest, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]contracts.AccessRequest, 0)
	for _, a := range m.accessReqs {
		if a.EnvUID == envUID {
			out = append(out, a)
		}
	}
	return out, nil
}
