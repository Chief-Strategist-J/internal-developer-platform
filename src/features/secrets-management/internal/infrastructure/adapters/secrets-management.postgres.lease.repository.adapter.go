/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SECRETS MANAGEMENT POSTGRES LEASE STORE (V.3 role 11, DM-102)

 1. Role:
    - Database roles and leases on the secrets_management schema, inside the caller's unit of work.
 2. Invariants:
    - LockLease and LiveLeasesByConnection lock their rows. Zero inline comments below this header.
*/
package adapters

import (
	"context"
	"time"

	"github.com/lib/pq"

	"internal-developer-platform/src/features/secrets-management/internal/contracts"
	"internal-developer-platform/src/features/secrets-management/internal/infrastructure/queries"
)

func scanRole(row scanner) (r contracts.DatabaseRole, err error) {
	err = row.Scan(&r.ID, &r.PublicID, &r.TenantID, &r.Name, &r.Engine, &r.ConnectionPath, pq.Array(&r.GrantRoles), &r.DefaultTTLSeconds, &r.MaxTTLSeconds, &r.CreatedAt)
	return r, err
}

func scanLease(row scanner) (l contracts.Lease, err error) {
	err = row.Scan(&l.ID, &l.PublicID, &l.TenantID, &l.RoleName, &l.ConnectionPath, &l.Username, &l.Target, &l.State, &l.Reason, &l.RequestKey, &l.IssuedBy,
		&l.LastErrorCode, &l.Version, &l.Attempts, &l.TTLSeconds, &l.IssuedAt, &l.ExpiresAt, &l.MaxExpiresAt, &l.DueAt, &l.RevokedAt)
	return l, err
}

func scanLeaseKey(row scanner) (k contracts.LeaseKey, err error) {
	err = row.Scan(&k.TenantID, &k.PublicID)
	return k, err
}

func (a *PostgresAdapter) InsertDatabaseRole(ctx context.Context, r contracts.DatabaseRole) error {
	return exec(ctx, "db.insert database_roles", queries.FlowInsertDatabaseRole,
		r.ID, r.PublicID, r.TenantID, r.Name, r.Engine, r.ConnectionPath, pq.Array(r.GrantRoles), r.DefaultTTLSeconds, r.MaxTTLSeconds, r.CreatedAt)
}

func (a *PostgresAdapter) DatabaseRoleByName(ctx context.Context, tenantID, name string) (contracts.DatabaseRole, error) {
	return first(selectRows(ctx, "db.select database_roles", queries.FlowSelectDatabaseRole, scanRole, tenantID, name))
}

func (a *PostgresAdapter) InsertLease(ctx context.Context, l contracts.Lease) error {
	return exec(ctx, "db.insert leases", queries.FlowInsertLease,
		l.ID, l.PublicID, l.TenantID, l.RoleName, l.ConnectionPath, l.Username, l.Target, l.State, l.Reason, l.RequestKey, l.IssuedBy,
		l.LastErrorCode, l.Version, l.Attempts, l.TTLSeconds, l.IssuedAt, l.ExpiresAt, l.MaxExpiresAt, l.DueAt, l.RevokedAt)
}

func (a *PostgresAdapter) LeaseByRequest(ctx context.Context, tenantID, issuedBy, requestKey string) (contracts.Lease, error) {
	return first(selectRows(ctx, "db.select leases", queries.FlowSelectLeaseByRequest, scanLease, tenantID, issuedBy, requestKey))
}

func (a *PostgresAdapter) LockLease(ctx context.Context, tenantID, publicID string) (contracts.Lease, error) {
	return first(selectRows(ctx, "db.select leases", queries.FlowLockLease, scanLease, tenantID, publicID))
}

func (a *PostgresAdapter) UpdateLease(ctx context.Context, l contracts.Lease) error {
	return exec(ctx, "db.update leases", queries.FlowUpdateLease,
		l.TenantID, l.PublicID, l.State, l.Reason, l.LastErrorCode, l.Version, l.Attempts, l.ExpiresAt, l.DueAt, l.RevokedAt)
}

func (a *PostgresAdapter) ListLeases(ctx context.Context, q contracts.LeaseQuery) ([]contracts.Lease, error) {
	return selectRows(ctx, "db.select leases", queries.FlowListLeases, scanLease, q.TenantID, q.AfterID, q.Limit)
}

func (a *PostgresAdapter) LiveLeasesByConnection(ctx context.Context, tenantID, path string) ([]contracts.Lease, error) {
	return selectRows(ctx, "db.select leases", queries.FlowLiveLeasesByConnection, scanLease, tenantID, path)
}

func (a *PostgresAdapter) DueLeases(ctx context.Context, now time.Time, limit int) ([]contracts.LeaseKey, error) {
	return selectRows(ctx, "db.select leases", queries.FlowDueLeases, scanLeaseKey, now, limit)
}

func (a *PostgresAdapter) InsertRetrieval(ctx context.Context, r contracts.Retrieval, now time.Time) error {
	if err := exec(ctx, "db.delete lease_retrievals", queries.FlowPruneRetrievals, r.TenantID, now); err != nil {
		return err
	}
	return exec(ctx, "db.insert lease_retrievals", queries.FlowInsertRetrieval, r.TenantID, r.LeaseID, r.TokenHash, r.Ciphertext, r.ExpiresAt)
}

func (a *PostgresAdapter) TakeRetrieval(ctx context.Context, tenantID, leaseID string, tokenHash []byte, now time.Time) ([]byte, error) {
	return first(selectRows(ctx, "db.delete lease_retrievals", queries.FlowTakeRetrieval, scanCiphertext, tenantID, leaseID, tokenHash, now))
}

func scanCiphertext(row scanner) (out []byte, err error) {
	return out, row.Scan(&out)
}

func (a *PostgresAdapter) UpsertOrphanResolution(ctx context.Context, item contracts.OrphanLeaseResolution) error {
	return exec(ctx, "db.insert orphan_lease_resolutions", queries.FlowUpsertOrphanResolution,
		item.ID, item.TenantID, item.LeaseID, item.LeasePublicID, item.Username, item.Target,
		item.ConnectionPath, item.RoleName, item.LastErrorCode, item.Attempts, item.Status, item.CreatedAt)
}

func (a *PostgresAdapter) ResolveOrphanResolution(ctx context.Context, tenantID, leaseID, resolvedBy string, resolvedAt time.Time) error {
	return exec(ctx, "db.update orphan_lease_resolutions", queries.FlowResolveOrphanResolution,
		tenantID, leaseID, resolvedAt, resolvedBy)
}
