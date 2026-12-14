/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL STORE PORTS (V.3 role 10, D-03)

 1. Role:
    - Stores work inside a tenant unit of work; the relay and resolver units are the only cross-tenant access paths.
 2. Invariants:
    - Every method fails outside a unit of work, so a state change and its audit event commit together (DM-102).
    - Zero inline comments below this header.
*/
package ports

import (
	"context"
	"time"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
)

type UnitOfWork interface {
	RunTenant(ctx context.Context, tenantID string, fn func(ctx context.Context) error) error
	RunRelay(ctx context.Context, fn func(ctx context.Context) error) error
}

type ConnectionStore interface {
	InsertConnection(ctx context.Context, c contracts.Connection) error
	GetConnection(ctx context.Context, tenantID, publicID string) (contracts.Connection, error)
	LockConnection(ctx context.Context, tenantID, publicID string) (contracts.Connection, error)
	UpdateConnection(ctx context.Context, c contracts.Connection) error
	ListConnections(ctx context.Context, q contracts.ListQuery) ([]contracts.Connection, error)
	CountConnections(ctx context.Context, tenantID string) (int, error)
	ResolveConnectionTenant(ctx context.Context, publicID string) (string, error)
}

type RepositoryStore interface {
	InsertRepository(ctx context.Context, r contracts.Repository) error
	GetRepository(ctx context.Context, tenantID, publicID string) (contracts.Repository, error)
	LockRepository(ctx context.Context, tenantID, publicID string) (contracts.Repository, error)
	UpdateRepository(ctx context.Context, r contracts.Repository) error
	ListRepositories(ctx context.Context, q contracts.ListQuery) ([]contracts.Repository, error)
	CountRepositories(ctx context.Context, tenantID, connectionID string) (int, error)
	FindRepository(ctx context.Context, tenantID, connectionID, fullName string) (contracts.Repository, error)
}

type CIStore interface {
	InsertBinding(ctx context.Context, b contracts.CIBinding) error
	GetBinding(ctx context.Context, tenantID, publicID string) (contracts.CIBinding, error)
	ListBindings(ctx context.Context, q contracts.ListQuery) ([]contracts.CIBinding, error)
	CountBindings(ctx context.Context, tenantID, repositoryID string) (int, error)
	InsertRun(ctx context.Context, r contracts.CIRun) error
	GetRun(ctx context.Context, tenantID, publicID string) (contracts.CIRun, error)
	LockRun(ctx context.Context, tenantID, publicID string) (contracts.CIRun, error)
	UpdateRun(ctx context.Context, r contracts.CIRun) error
	ListRuns(ctx context.Context, q contracts.ListQuery) ([]contracts.CIRun, error)
	FindRunByKey(ctx context.Context, tenantID, bindingID, key string) (contracts.CIRun, error)
	FindRunByProviderID(ctx context.Context, tenantID, repositoryID, providerRunID string) (contracts.CIRun, error)
	OpenRuns(ctx context.Context, limit int) ([]contracts.RunKey, error)
}

type OperationStore interface {
	ReserveOperation(ctx context.Context, op contracts.Operation) (contracts.Operation, bool, error)
	CompleteOperation(ctx context.Context, op contracts.Operation) error
	PendingConfirmOperations(ctx context.Context, limit int) ([]contracts.Operation, error)
}

type ExternalIDStore interface {
	PutExternalID(ctx context.Context, e contracts.ExternalID) error
	FindExternalOwner(ctx context.Context, tenantID, kind, externalID string) (contracts.ExternalID, error)
	FindExternalOwnerRelay(ctx context.Context, kind, externalID string) (contracts.ExternalID, error)
}

type InboxStore interface {
	InsertInbox(ctx context.Context, e contracts.InboxEntry) error
	CountInboxSince(ctx context.Context, tenantID, connectionID string, since time.Time) (int, error)
	PendingInbox(ctx context.Context, maxAttempts, limit int) ([]contracts.InboxEntry, error)
	MarkInboxProcessed(ctx context.Context, tenantID, id string, at time.Time) error
	MarkInboxFailed(ctx context.Context, tenantID, id, lastError string) error
	MarkInboxDeadLetter(ctx context.Context, tenantID, id, lastError string, at time.Time) error
	ListDeadLetters(ctx context.Context, q contracts.ListQuery) ([]contracts.InboxEntry, error)
	GetInboxEntry(ctx context.Context, tenantID, id string) (contracts.InboxEntry, error)
	ReplayDeadLetter(ctx context.Context, tenantID, id string) error
	PruneInbox(ctx context.Context, before time.Time) error
}

type LocalGitStore interface {
	UpsertWorkspace(ctx context.Context, w contracts.LocalWorkspace) (contracts.LocalWorkspace, error)
	GetWorkspaceByOwner(ctx context.Context, tenantID, owner, repoID string) (contracts.LocalWorkspace, error)
	GetWorkspace(ctx context.Context, tenantID, publicID string) (contracts.LocalWorkspace, error)
	LockWorkspace(ctx context.Context, tenantID, publicID string) (contracts.LocalWorkspace, error)
	UpdateWorkspace(ctx context.Context, w contracts.LocalWorkspace) error
	InsertJob(ctx context.Context, j contracts.ExecutionJob) error
	GetJob(ctx context.Context, tenantID, publicID string) (contracts.ExecutionJob, error)
	LockJob(ctx context.Context, tenantID, publicID string) (contracts.ExecutionJob, error)
	UpdateJob(ctx context.Context, j contracts.ExecutionJob) error
	ListJobs(ctx context.Context, q contracts.ListQuery) ([]contracts.ExecutionJob, error)
	FindJobByKey(ctx context.Context, tenantID, repoID, key string) (contracts.ExecutionJob, error)
	ClaimQueuedJobs(ctx context.Context, limit int) ([]contracts.ExecutionJob, error)
	FailStaleRunningJobs(ctx context.Context, staleBefore time.Time, limit int) ([]contracts.ExecutionJob, error)
	AppendLog(ctx context.Context, l contracts.ExecutionLog) error
	ListJobLogs(ctx context.Context, tenantID, jobID string) ([]contracts.ExecutionLog, error)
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

type Repository interface {
	UnitOfWork
	ConnectionStore
	RepositoryStore
	CIStore
	OperationStore
	ExternalIDStore
	InboxStore
	LocalGitStore
	EventAppender
	OutboxRelay
}
