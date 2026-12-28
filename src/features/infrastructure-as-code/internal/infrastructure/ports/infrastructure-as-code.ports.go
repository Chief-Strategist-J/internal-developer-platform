/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INFRASTRUCTURE AS CODE OUTBOUND PORTS (V.3 role 10, X-03)

1. Purpose:
   - Narrow feature-owned contracts for the repository, the IaC engine runner, price estimation, Git config commits,
     per-tenant SCM target resolution, state inspection and event publishing.
2. Invariants:
   - Every method takes a context whose deadline bounds the call; mutating calls carry a deterministic idempotency key.
   - Repository methods are tenant-scoped by argument; the few platform-scope methods are named explicitly (Platform*).
   - Zero inline comments below this header.
*/

package ports

import (
	"context"
	"time"

	"internal-developer-platform/src/features/infrastructure-as-code/internal/contracts"
)

type RepositoryPort interface {
	CreateRun(ctx context.Context, run contracts.Run, ev contracts.OutboxEvent) (contracts.Run, bool, error)
	GetRun(ctx context.Context, tenantID, publicID string) (contracts.Run, error)
	ListRuns(ctx context.Context, tenantID string, f contracts.RunFilter) ([]contracts.Run, error)
	SaveRun(ctx context.Context, run contracts.Run, ev *contracts.OutboxEvent) error
	TenantSpend(ctx context.Context, tenantID string) (float64, error)
	GetResource(ctx context.Context, tenantID, publicID string) (contracts.Resource, error)
	ListResources(ctx context.Context, tenantID string, f contracts.ResourceFilter, page contracts.PageAfter) ([]contracts.Resource, error)
	UpsertResource(ctx context.Context, r contracts.Resource) error
	GetSettings(ctx context.Context, tenantID string) (*contracts.Settings, error)
	SaveSettings(ctx context.Context, s contracts.Settings, ev contracts.OutboxEvent) error
	ListSavings(ctx context.Context, tenantID string, page contracts.PageAfter) ([]contracts.Savings, error)
	GetSavings(ctx context.Context, tenantID, publicID string) (contracts.Savings, error)
	SaveSavings(ctx context.Context, s contracts.Savings, ev *contracts.OutboxEvent) error
	ListDrift(ctx context.Context, tenantID, stackKey string, page contracts.PageAfter) ([]contracts.DriftFinding, error)
	GetDrift(ctx context.Context, tenantID, publicID string) (contracts.DriftFinding, error)
	SaveDrift(ctx context.Context, f contracts.DriftFinding, ev *contracts.OutboxEvent) error
	GetStack(ctx context.Context, tenantID, key string) (*contracts.Stack, error)
	SaveStack(ctx context.Context, st contracts.Stack) error
	TryLock(ctx context.Context, tenantID, key, runID string, now time.Time) (bool, error)
	Unlock(ctx context.Context, tenantID, key, runID string) error
	RecordState(ctx context.Context, tenantID, runID, key string, meta contracts.StateMeta) error
	AppendOutbox(ctx context.Context, ev contracts.OutboxEvent) error
	PlatformActiveRuns(ctx context.Context, expiredBefore, staleBefore time.Time, limit int) ([]contracts.Run, error)
	PlatformCountActive(ctx context.Context, cloud string) (int, error)
	PlatformStuckLocks(ctx context.Context, before time.Time) ([]contracts.Stack, error)
	PlatformStacksForDrift(ctx context.Context, before time.Time, limit int) ([]contracts.Stack, error)
	PlatformExpiredResources(ctx context.Context, now time.Time, limit int) ([]contracts.Resource, error)
	PlatformFetchUnpublished(ctx context.Context, limit int) ([]contracts.OutboxEvent, error)
	PlatformMarkPublished(ctx context.Context, id string, now time.Time) error
}

type EnginePort interface {
	Plan(ctx context.Context, req contracts.PlanRequest) (contracts.PlanResult, error)
	Apply(ctx context.Context, run contracts.Run, id contracts.RunnerIdentity, key string) (contracts.ApplyResult, error)
	Verify(ctx context.Context, run contracts.Run, id contracts.RunnerIdentity, key string) (bool, error)
	Drift(ctx context.Context, tenantID, stackKey string, id contracts.RunnerIdentity) (contracts.DriftScan, error)
}

type PricingPort interface {
	Monthly(ctx context.Context, m contracts.Module, cloud, size string) (float64, error)
}

type SCMPort interface {
	CommitConfig(ctx context.Context, run contracts.Run, config, key string) (string, error)
}

type SCMTargetPort interface {
	Targets(ctx context.Context, tenantID string) ([]contracts.SCMTarget, error)
}

type StatePort interface {
	Inspect(ctx context.Context, stackKey string) (contracts.StateMeta, error)
	Restore(ctx context.Context, stackKey, hash, key string) error
}

type PublisherPort interface {
	Publish(ctx context.Context, ev contracts.OutboxEvent) error
}
