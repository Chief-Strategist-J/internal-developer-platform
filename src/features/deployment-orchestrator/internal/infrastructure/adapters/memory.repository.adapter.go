/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR MEMORY ADAPTER (V.3 role 11)

 1. Role:
    - Thread-safe in-memory repository fallback for unit testing and DB-less dev runs.
 2. Invariants:
    - Enforces tenant isolation; zero inline comments below this header.
*/
package adapters

import (
	"context"
	"sort"
	"sync"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
)

type MemoryOrchestratorRepository struct {
	mu   sync.RWMutex
	runs map[string]contracts.DeploymentRun
}

func NewMemoryOrchestratorRepository() *MemoryOrchestratorRepository {
	return &MemoryOrchestratorRepository{
		runs: make(map[string]contracts.DeploymentRun),
	}
}

func (r *MemoryOrchestratorRepository) SaveRun(_ context.Context, run contracts.DeploymentRun) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.runs[run.TenantID+":"+run.ID] = cloneRun(run)
	return nil
}

func (r *MemoryOrchestratorRepository) UpdateRun(_ context.Context, run contracts.DeploymentRun) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.runs[run.TenantID+":"+run.ID] = cloneRun(run)
	return nil
}

func (r *MemoryOrchestratorRepository) GetRunByID(_ context.Context, tenantID string, id string) (*contracts.DeploymentRun, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	run, exists := r.runs[tenantID+":"+id]
	if !exists {
		return nil, nil
	}
	copied := cloneRun(run)
	return &copied, nil
}

func (r *MemoryOrchestratorRepository) ListRuns(_ context.Context, tenantID string) ([]contracts.DeploymentRun, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]contracts.DeploymentRun, 0)
	for _, run := range r.runs {
		if run.TenantID == tenantID {
			out = append(out, cloneRun(run))
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out, nil
}

func cloneRun(run contracts.DeploymentRun) contracts.DeploymentRun {
	copied := run
	if run.Stages != nil {
		copied.Stages = append([]contracts.StageResult(nil), run.Stages...)
	}
	return copied
}
