/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SECRETS MANAGEMENT STORE PORTS (V.3 role 10, D-03)

 1. Role:
    - SecretStore, LeaseStore and EventAppender work inside a tenant unit of work; OutboxRelay and LeaseDueQueue inside a relay unit of work.
 2. Invariants:
    - Every method fails outside a unit of work, so a state change and its audit event commit together (DM-102).
    - Zero inline comments below this header.
*/
package ports

import (
	"context"
	"time"

	"internal-developer-platform/src/features/secrets-management/internal/contracts"
)

type UnitOfWork interface {
	RunTenant(ctx context.Context, tenantID string, fn func(ctx context.Context) error) error
	RunRelay(ctx context.Context, fn func(ctx context.Context) error) error
}

type SecretStore interface {
	InsertTenantKey(ctx context.Context, key contracts.TenantKey) error
	ActiveTenantKey(ctx context.Context, tenantID string) (contracts.TenantKey, error)
	InsertSecret(ctx context.Context, secret contracts.Secret) error
	GetSecret(ctx context.Context, tenantID, path string) (contracts.Secret, error)
	SecretByPublicID(ctx context.Context, tenantID, publicID string) (contracts.Secret, error)
	LockSecret(ctx context.Context, tenantID, path string) (contracts.Secret, error)
	UpdateSecret(ctx context.Context, secret contracts.Secret) error
	ListSecrets(ctx context.Context, q contracts.ListQuery) ([]contracts.Secret, error)
	InsertVersion(ctx context.Context, version contracts.SecretVersion) error
	ListVersions(ctx context.Context, tenantID, secretID string) ([]contracts.SecretVersion, error)
	UpdateVersionState(ctx context.Context, version contracts.SecretVersion) error
	InsertBinding(ctx context.Context, binding contracts.Binding) error
	HasBinding(ctx context.Context, binding contracts.Binding) (bool, error)
}

type EventAppender interface {
	AppendEvent(ctx context.Context, ev contracts.OutboxEvent) error
}

type OutboxRelay interface {
	ClaimPending(ctx context.Context, limit int) ([]contracts.OutboxEvent, error)
	MarkPublished(ctx context.Context, tenantID, eventID string) error
	PrunePublished(ctx context.Context, retention time.Duration) error
}

type EventPublisher interface {
	Publish(ctx context.Context, ev contracts.OutboxEvent) error
}

type LeaseStore interface {
	InsertDatabaseRole(ctx context.Context, role contracts.DatabaseRole) error
	DatabaseRoleByName(ctx context.Context, tenantID, name string) (contracts.DatabaseRole, error)
	InsertLease(ctx context.Context, lease contracts.Lease) error
	LeaseByRequest(ctx context.Context, tenantID, issuedBy, requestKey string) (contracts.Lease, error)
	LockLease(ctx context.Context, tenantID, publicID string) (contracts.Lease, error)
	UpdateLease(ctx context.Context, lease contracts.Lease) error
	ListLeases(ctx context.Context, q contracts.LeaseQuery) ([]contracts.Lease, error)
	LiveLeasesByConnection(ctx context.Context, tenantID, path string) ([]contracts.Lease, error)
	InsertRetrieval(ctx context.Context, r contracts.Retrieval, now time.Time) error
	TakeRetrieval(ctx context.Context, tenantID, leaseID string, tokenHash []byte, now time.Time) ([]byte, error)
	UpsertOrphanResolution(ctx context.Context, item contracts.OrphanLeaseResolution) error
	ResolveOrphanResolution(ctx context.Context, tenantID, leaseID, resolvedBy string, resolvedAt time.Time) error
}

type LeaseDueQueue interface {
	DueLeases(ctx context.Context, now time.Time, limit int) ([]contracts.LeaseKey, error)
}

type Repository interface {
	UnitOfWork
	LeaseStore
	LeaseDueQueue
	SecretStore
	EventAppender
	OutboxRelay
}
