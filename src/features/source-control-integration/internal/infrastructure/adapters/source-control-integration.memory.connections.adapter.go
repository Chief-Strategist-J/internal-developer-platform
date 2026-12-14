/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL MEMORY CONNECTION AND REPOSITORY STORE (V.3 role 11)

 1. Role:
    - ConnectionStore and RepositoryStore for the memory adapter.
 2. Invariants:
    - Name and full-name uniqueness mirror the Postgres constraints; removed repositories free their name.
    - Zero inline comments below this header.
*/
package adapters

import (
	"context"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
)

func connTenant(c contracts.Connection) string { return c.TenantID }
func connPublic(c contracts.Connection) string { return c.PublicID }
func repoTenant(r contracts.Repository) string { return r.TenantID }
func repoPublic(r contracts.Repository) string { return r.PublicID }

func (m *MemoryAdapter) InsertConnection(ctx context.Context, c contracts.Connection) error {
	if err := requireUnit(ctx); err != nil {
		return err
	}
	for _, other := range m.data.connections {
		if other.TenantID == c.TenantID && other.Name == c.Name {
			return contracts.ErrDuplicate
		}
	}
	m.data.connections[c.PublicID] = c
	return nil
}

func (m *MemoryAdapter) GetConnection(ctx context.Context, tenantID, publicID string) (contracts.Connection, error) {
	return memGet(ctx, m.data.connections, publicID, connTenant, tenantID)
}

func (m *MemoryAdapter) LockConnection(ctx context.Context, tenantID, publicID string) (contracts.Connection, error) {
	return m.GetConnection(ctx, tenantID, publicID)
}

func (m *MemoryAdapter) UpdateConnection(ctx context.Context, c contracts.Connection) error {
	if _, err := m.GetConnection(ctx, c.TenantID, c.PublicID); err != nil {
		return err
	}
	m.data.connections[c.PublicID] = c
	return nil
}

func (m *MemoryAdapter) ListConnections(ctx context.Context, q contracts.ListQuery) ([]contracts.Connection, error) {
	if err := requireUnit(ctx); err != nil {
		return nil, err
	}
	keep := func(c contracts.Connection) bool {
		return c.TenantID == q.TenantID && (q.StateFilter == "" || c.State == q.StateFilter)
	}
	return memList(m.data.connections, keep, connPublic, q.AfterID, q.Limit), nil
}

func (m *MemoryAdapter) CountConnections(ctx context.Context, tenantID string) (int, error) {
	if err := requireUnit(ctx); err != nil {
		return 0, err
	}
	count := 0
	for _, c := range m.data.connections {
		if c.TenantID == tenantID && c.State != contracts.ConnectionRevoked {
			count++
		}
	}
	return count, nil
}

func (m *MemoryAdapter) ResolveConnectionTenant(ctx context.Context, publicID string) (string, error) {
	if err := requireUnit(ctx); err != nil {
		return "", err
	}
	c, ok := m.data.connections[publicID]
	if !ok {
		return "", contracts.ErrNotFound
	}
	return c.TenantID, nil
}

func (m *MemoryAdapter) InsertRepository(ctx context.Context, r contracts.Repository) error {
	if err := requireUnit(ctx); err != nil {
		return err
	}
	for _, other := range m.data.repositories {
		same := other.TenantID == r.TenantID && other.ConnectionID == r.ConnectionID && other.FullName() == r.FullName()
		if same && other.State != contracts.RepositoryRemoved {
			return contracts.ErrDuplicate
		}
	}
	m.data.repositories[r.PublicID] = r
	return nil
}

func (m *MemoryAdapter) GetRepository(ctx context.Context, tenantID, publicID string) (contracts.Repository, error) {
	return memGet(ctx, m.data.repositories, publicID, repoTenant, tenantID)
}

func (m *MemoryAdapter) LockRepository(ctx context.Context, tenantID, publicID string) (contracts.Repository, error) {
	return m.GetRepository(ctx, tenantID, publicID)
}

func (m *MemoryAdapter) UpdateRepository(ctx context.Context, r contracts.Repository) error {
	if _, err := m.GetRepository(ctx, r.TenantID, r.PublicID); err != nil {
		return err
	}
	m.data.repositories[r.PublicID] = r
	return nil
}

func (m *MemoryAdapter) ListRepositories(ctx context.Context, q contracts.ListQuery) ([]contracts.Repository, error) {
	if err := requireUnit(ctx); err != nil {
		return nil, err
	}
	keep := func(r contracts.Repository) bool {
		return r.TenantID == q.TenantID && r.State != contracts.RepositoryRemoved &&
			(q.ParentID == "" || r.ConnectionID == q.ParentID) && (q.ServiceRef == "" || r.ServiceRef == q.ServiceRef) && (q.StateFilter == "" || r.State == q.StateFilter)
	}
	return memList(m.data.repositories, keep, repoPublic, q.AfterID, q.Limit), nil
}

func (m *MemoryAdapter) CountRepositories(ctx context.Context, tenantID, connectionID string) (int, error) {
	rows, err := m.ListRepositories(ctx, contracts.ListQuery{TenantID: tenantID, ParentID: connectionID})
	return len(rows), err
}

func (m *MemoryAdapter) FindRepository(ctx context.Context, tenantID, connectionID, fullName string) (contracts.Repository, error) {
	rows, err := m.ListRepositories(ctx, contracts.ListQuery{TenantID: tenantID, ParentID: connectionID})
	for _, r := range rows {
		if r.FullName() == fullName {
			return r, nil
		}
	}
	if err != nil {
		return contracts.Repository{}, err
	}
	return contracts.Repository{}, contracts.ErrNotFound
}
