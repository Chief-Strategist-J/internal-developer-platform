/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR MEMORY ADAPTER (V.3 role 11)

 1. Role:
    - Thread-safe in-memory repository fallback for unit testing and DB-less dev runs,
    including step_results idempotency store and atomic outcome + outbox ledger.
 2. Invariants:
    - Enforces tenant isolation; every function <= 30 non-blank lines; zero inline comments below header.
*/
package adapters

import (
	"context"
	"sort"
	"sync"
	"time"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/shared/kernel/orchestration"
)

type MemoryOrchestratorRepository struct {
	mu          sync.RWMutex
	runs        map[string]contracts.DeploymentRun
	stepResults map[string]contracts.StepResultRecord
	outcomes    map[string]contracts.ProcessOutcomeRecord
	outbox      map[string][]contracts.OutboxEventRecord
}

func NewMemoryOrchestratorRepository() *MemoryOrchestratorRepository {
	return &MemoryOrchestratorRepository{
		runs:        make(map[string]contracts.DeploymentRun),
		stepResults: make(map[string]contracts.StepResultRecord),
		outcomes:    make(map[string]contracts.ProcessOutcomeRecord),
		outbox:      make(map[string][]contracts.OutboxEventRecord),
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

func (r *MemoryOrchestratorRepository) SaveStepResult(_ context.Context, rec contracts.StepResultRecord) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := rec.TenantID + "|" + rec.StepKey
	if _, exists := r.stepResults[key]; exists {
		return nil
	}
	rec.OutputJSON = append([]byte(nil), rec.OutputJSON...)
	r.stepResults[key] = rec
	return nil
}

func (r *MemoryOrchestratorRepository) FindStepResult(_ context.Context, tenantID string, stepKey string) (*orchestration.StepOutcome, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	rec, exists := r.stepResults[tenantID+"|"+stepKey]
	if !exists {
		return nil, nil
	}
	return &orchestration.StepOutcome{
		Succeeded: rec.Succeeded,
		Class:     orchestration.FailureClass(rec.OutcomeClass),
		Reason:    rec.Reason,
		Output:    append([]byte(nil), rec.OutputJSON...),
	}, nil
}

func (r *MemoryOrchestratorRepository) SaveOutcomeAndOutbox(_ context.Context, outcome contracts.ProcessOutcomeRecord, event contracts.OutboxEventRecord) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := outcome.TenantID + "|" + outcome.ProcessID + "|" + outcome.InstanceID
	if _, exists := r.outcomes[key]; exists {
		return nil
	}
	r.outcomes[key] = outcome
	event.PayloadJSON = append([]byte(nil), event.PayloadJSON...)
	r.outbox[outcome.TenantID] = append(r.outbox[outcome.TenantID], event)
	return nil
}

func (r *MemoryOrchestratorRepository) ListOutboxEvents(_ context.Context, tenantID string) ([]contracts.OutboxEventRecord, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	src := r.outbox[tenantID]
	out := make([]contracts.OutboxEventRecord, len(src))
	copy(out, src)
	for i := range out {
		out[i].PayloadJSON = append([]byte(nil), out[i].PayloadJSON...)
	}
	return out, nil
}

func (r *MemoryOrchestratorRepository) ListRunsAwaitingOutcome(_ context.Context, olderThan time.Time, limit int) ([]contracts.DeploymentRun, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	recorded := make(map[string]bool, len(r.outcomes))
	for _, o := range r.outcomes {
		recorded[o.TenantID+"|"+o.RunID] = true
	}
	var out []contracts.DeploymentRun
	for _, run := range r.runs {
		terminal := run.Status == contracts.RunStatusReady || run.Status == contracts.RunStatusBlocked || run.Status == contracts.RunStatusFailed
		if !terminal && run.UpdatedAt.Before(olderThan) && !recorded[run.TenantID+"|"+run.ID] && len(out) < limit {
			out = append(out, cloneRun(run))
		}
	}
	return out, nil
}

func cloneRun(run contracts.DeploymentRun) contracts.DeploymentRun {
	copied := run
	if run.Stages != nil {
		copied.Stages = append([]contracts.StageResult(nil), run.Stages...)
	}
	return copied
}
