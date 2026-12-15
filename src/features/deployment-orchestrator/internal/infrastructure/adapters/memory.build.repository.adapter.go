/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR MEMORY BUILD QUEUE (V.3 role 11)

 1. Role:
    - In-memory build queue, claim lease and build result plus outbox ledger mirroring the Postgres adapter semantics.
 2. Invariants:
    - Claim and outbox insert are idempotent; enforces tenant isolation; zero inline comments below this header.
*/
package adapters

import (
	"context"
	"sort"
	"time"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/domain/rules"
)

func awaitsBuild(run contracts.DeploymentRun) bool {
	return run.Status == contracts.RunStatusPending && run.ImageDigest == "" && rules.IsPlatformBuilt(run.BuildMode)
}

func (r *MemoryOrchestratorRepository) ListRunsAwaitingBuild(_ context.Context, reclaimBefore time.Time, limit int) ([]contracts.DeploymentRun, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]contracts.DeploymentRun, 0)
	for key, run := range r.runs {
		if claimed, ok := r.claims[key]; awaitsBuild(run) && (!ok || claimed.Before(reclaimBefore)) {
			out = append(out, cloneRun(run))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (r *MemoryOrchestratorRepository) ClaimBuild(_ context.Context, tenantID string, runID string, now time.Time, reclaimBefore time.Time) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := tenantID + ":" + runID
	run, exists := r.runs[key]
	if !exists || !awaitsBuild(run) {
		return false, nil
	}
	if claimed, ok := r.claims[key]; ok && !claimed.Before(reclaimBefore) {
		return false, nil
	}
	r.claims[key] = now
	return true, nil
}

func (r *MemoryOrchestratorRepository) SaveBuildResult(_ context.Context, run contracts.DeploymentRun, event contracts.OutboxEventRecord) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.runs[run.TenantID+":"+run.ID] = cloneRun(run)
	for _, existing := range r.outbox[run.TenantID] {
		if existing.ID == event.ID {
			return nil
		}
	}
	event.PayloadJSON = append([]byte(nil), event.PayloadJSON...)
	r.outbox[run.TenantID] = append(r.outbox[run.TenantID], event)
	return nil
}

func (r *MemoryOrchestratorRepository) ReleaseBuild(_ context.Context, tenantID string, runID string, claimedAt time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.claims[tenantID+":"+runID] = claimedAt
	return nil
}
