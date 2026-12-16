/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SECRETS MANAGEMENT MEMORY LEASE STORE (V.3 role 11, TS-02)

 1. Role:
    - In-memory database roles and leases, passing the same conformance suite as postgres.
 2. Invariants:
    - Role names, and request keys per tenant and actor, are unique. Zero inline comments below this header.
*/
package adapters

import (
	"bytes"
	"cmp"
	"context"
	"slices"
	"time"

	"internal-developer-platform/src/features/secrets-management/internal/contracts"
)

func (a *MemoryAdapter) InsertDatabaseRole(ctx context.Context, r contracts.DatabaseRole) error {
	st, err := tenantState(ctx, r.TenantID)
	if err != nil {
		return err
	}
	if _, exists := st.roles[r.TenantID+"\x00"+r.Name]; exists {
		return contracts.ErrDuplicate
	}
	st.roles[r.TenantID+"\x00"+r.Name] = r
	return nil
}

func (a *MemoryAdapter) DatabaseRoleByName(ctx context.Context, tenantID, name string) (contracts.DatabaseRole, error) {
	st, err := tenantState(ctx, tenantID)
	if err != nil {
		return contracts.DatabaseRole{}, err
	}
	role, ok := st.roles[tenantID+"\x00"+name]
	if !ok {
		return role, contracts.ErrNotFound
	}
	return role, nil
}

func (a *MemoryAdapter) InsertLease(ctx context.Context, l contracts.Lease) error {
	st, err := tenantState(ctx, l.TenantID)
	if err != nil {
		return err
	}
	for _, other := range st.leases {
		if other.TenantID == l.TenantID && other.IssuedBy == l.IssuedBy && other.RequestKey == l.RequestKey {
			return contracts.ErrDuplicate
		}
	}
	return a.UpdateLease(ctx, l)
}

func (a *MemoryAdapter) LeaseByRequest(ctx context.Context, tenantID, issuedBy, requestKey string) (contracts.Lease, error) {
	st, err := tenantState(ctx, tenantID)
	if err != nil {
		return contracts.Lease{}, err
	}
	for _, lease := range st.leases {
		if lease.TenantID == tenantID && lease.IssuedBy == issuedBy && lease.RequestKey == requestKey {
			return lease, nil
		}
	}
	return contracts.Lease{}, contracts.ErrNotFound
}

func (a *MemoryAdapter) LockLease(ctx context.Context, tenantID, publicID string) (contracts.Lease, error) {
	st, err := tenantState(ctx, tenantID)
	if err != nil {
		return contracts.Lease{}, err
	}
	lease, ok := st.leases[tenantID+"\x00"+publicID]
	if !ok {
		return lease, contracts.ErrNotFound
	}
	return lease, nil
}

func (a *MemoryAdapter) UpdateLease(ctx context.Context, l contracts.Lease) error {
	st, err := tenantState(ctx, l.TenantID)
	if err != nil {
		return err
	}
	st.leases[l.TenantID+"\x00"+l.PublicID] = l
	return nil
}

func (a *MemoryAdapter) filterLeases(ctx context.Context, tenantID string, keep func(contracts.Lease) bool) ([]contracts.Lease, error) {
	st, err := tenantState(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	var out []contracts.Lease
	for _, l := range st.leases {
		if l.TenantID == tenantID && keep(l) {
			out = append(out, l)
		}
	}
	slices.SortFunc(out, func(x, y contracts.Lease) int { return cmp.Compare(x.PublicID, y.PublicID) })
	return out, nil
}

func (a *MemoryAdapter) ListLeases(ctx context.Context, q contracts.LeaseQuery) ([]contracts.Lease, error) {
	out, err := a.filterLeases(ctx, q.TenantID, func(l contracts.Lease) bool { return l.PublicID > q.AfterID })
	return out[:min(len(out), q.Limit)], err
}

func (a *MemoryAdapter) LiveLeasesByConnection(ctx context.Context, tenantID, path string) ([]contracts.Lease, error) {
	return a.filterLeases(ctx, tenantID, func(l contracts.Lease) bool {
		return l.ConnectionPath == path && l.State != contracts.LeaseRevoked
	})
}

func (a *MemoryAdapter) DueLeases(ctx context.Context, now time.Time, limit int) ([]contracts.LeaseKey, error) {
	st, err := relayState(ctx)
	if err != nil {
		return nil, err
	}
	var due []contracts.Lease
	for _, l := range st.leases {
		if l.DueAt != nil && !l.DueAt.After(now) {
			due = append(due, l)
		}
	}
	slices.SortFunc(due, func(x, y contracts.Lease) int { return x.DueAt.Compare(*y.DueAt) })
	out := make([]contracts.LeaseKey, 0, len(due))
	for _, l := range due[:min(len(due), limit)] {
		out = append(out, contracts.LeaseKey{TenantID: l.TenantID, PublicID: l.PublicID})
	}
	return out, nil
}

func (a *MemoryAdapter) InsertRetrieval(ctx context.Context, r contracts.Retrieval, _ time.Time) error {
	st, err := tenantState(ctx, r.TenantID)
	if err != nil {
		return err
	}
	st.handles[r.TenantID+"\x00"+r.LeaseID] = r
	return nil
}

func (a *MemoryAdapter) TakeRetrieval(ctx context.Context, tenantID, leaseID string, tokenHash []byte, now time.Time) ([]byte, error) {
	st, err := tenantState(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	key := tenantID + "\x00" + leaseID
	r, ok := st.handles[key]
	if !ok || !bytes.Equal(r.TokenHash, tokenHash) || !r.ExpiresAt.After(now) {
		return nil, contracts.ErrNotFound
	}
	delete(st.handles, key)
	return r.Ciphertext, nil
}
