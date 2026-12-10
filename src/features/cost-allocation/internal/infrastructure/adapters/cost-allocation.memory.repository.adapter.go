/*
ALGORITHM & ARCHITECTURE BLUEPRINT: COST ALLOCATION MEMORY REPOSITORY ADAPTER (V.3 role 11, Invariant A)

1. Purpose:
   - In-memory RepositoryPort used by unit tests and the port-conformance suite; concurrency-safe.
2. Invariants:
   - Infrastructure state only; safe to lose on restart (F-02). Returns copies so callers cannot mutate stored runs.
   - Zero inline comments below this header.
*/

package adapters

import (
	"context"
	"sync"

	"internal-developer-platform/src/features/cost-allocation/internal/contracts"
	"internal-developer-platform/src/shared/kernel"
)

type MemoryRepositoryAdapter struct {
	mu      sync.Mutex
	runs    map[string]contracts.Run
	billing map[string]string
}

func NewMemoryRepositoryAdapter() *MemoryRepositoryAdapter {
	return &MemoryRepositoryAdapter{runs: map[string]contracts.Run{}, billing: map[string]string{}}
}

func (a *MemoryRepositoryAdapter) SaveRun(_ context.Context, run contracts.Run) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if _, exists := a.runs[run.Input.RunID]; exists {
		return &kernel.PortError{Kind: kernel.PortErrorConflict, Message: "run already exists"}
	}
	a.runs[run.Input.RunID] = run
	return nil
}

func (a *MemoryRepositoryAdapter) GetRun(_ context.Context, runID string) (contracts.Run, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	run, ok := a.runs[runID]
	if !ok {
		return contracts.Run{}, &kernel.PortError{Kind: kernel.PortErrorNotFound, Message: "run not found"}
	}
	return run, nil
}

func (a *MemoryRepositoryAdapter) UpdateState(_ context.Context, runID string, from, to contracts.StatementState) (contracts.Run, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	run, ok := a.runs[runID]
	if !ok {
		return contracts.Run{}, &kernel.PortError{Kind: kernel.PortErrorNotFound, Message: "run not found"}
	}
	if run.Result.State != from {
		return contracts.Run{}, &kernel.PortError{Kind: kernel.PortErrorConflict, Message: "state changed concurrently"}
	}
	run.Result.State = to
	a.runs[runID] = run
	return run, nil
}

func (a *MemoryRepositoryAdapter) ListPublishedLines(_ context.Context, tenantID string) ([]contracts.StatementLine, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	lines := []contracts.StatementLine{}
	for _, run := range a.runs {
		if run.Result.State != contracts.StatementStatePublished {
			continue
		}
		for _, line := range run.Result.Lines {
			if line.TenantID == tenantID {
				lines = append(lines, line)
			}
		}
	}
	return lines, nil
}

func (a *MemoryRepositoryAdapter) ResolveTenantBillingAccount(_ context.Context, tenantID string) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	acct, ok := a.billing[tenantID]
	if !ok {
		return "", &kernel.PortError{Kind: kernel.PortErrorNotFound, Message: "tenant billing account not found"}
	}
	return acct, nil
}

func (a *MemoryRepositoryAdapter) UpsertTenantBillingAccount(_ context.Context, tenantID string, billingAccountID string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.billing[tenantID] = billingAccountID
	return nil
}
