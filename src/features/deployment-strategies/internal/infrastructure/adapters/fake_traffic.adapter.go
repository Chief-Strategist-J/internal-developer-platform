/*
ALGORITHM & ARCHITECTURE BLUEPRINT: FAKE TRAFFIC ADAPTER (V.3 role 11, I-111 Port Conformance)

 1. Purpose:
    - Maintained fake implementation of ports.TrafficPort passing full port conformance suite.
    - Supports error, rate-limit, and kill-switch fault injection for conformance and failure-injection tests.
 2. Invariants:
    - Used in unit tests and dev sandbox only; zero inline comments below header.
*/

package adapters

import (
	"context"
	"fmt"
	"sync"

	"internal-developer-platform/src/shared/errors"
)

type FakeTrafficAdapter struct {
	mu          sync.RWMutex
	weights     map[string]int
	meshHealthy bool
	forceErr    error
}

func NewFakeTrafficAdapter() *FakeTrafficAdapter {
	return &FakeTrafficAdapter{
		weights:     make(map[string]int),
		meshHealthy: true,
	}
}

func (f *FakeTrafficAdapter) SetMeshHealthy(healthy bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.meshHealthy = healthy
}

func (f *FakeTrafficAdapter) SetForcedError(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.forceErr = err
}

func (f *FakeTrafficAdapter) CheckMeshHealth(ctx context.Context, _, _ string) error {
	if err := ctx.Err(); err != nil {
		return errors.NewDeadlineExceededError(err.Error())
	}
	f.mu.RLock()
	defer f.mu.RUnlock()
	if f.forceErr != nil {
		return f.forceErr
	}
	if !f.meshHealthy {
		return errors.NewConflictError("cloud service mesh unavailable or unhealthy: no fallback")
	}
	return nil
}

func (f *FakeTrafficAdapter) SetTrafficWeight(ctx context.Context, tenantID, workloadID string, weightPct int) error {
	if err := ctx.Err(); err != nil {
		return errors.NewDeadlineExceededError(err.Error())
	}
	if weightPct < 0 || weightPct > 100 {
		return errors.NewValidationError(fmt.Sprintf("invalid mesh weight %d: must be between 0 and 100", weightPct))
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.forceErr != nil {
		return f.forceErr
	}
	key := fmt.Sprintf("%s:%s", tenantID, workloadID)
	f.weights[key] = weightPct
	return nil
}

func (f *FakeTrafficAdapter) GetTrafficWeight(ctx context.Context, tenantID, workloadID string) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, errors.NewDeadlineExceededError(err.Error())
	}
	f.mu.RLock()
	defer f.mu.RUnlock()
	if f.forceErr != nil {
		return 0, f.forceErr
	}
	key := fmt.Sprintf("%s:%s", tenantID, workloadID)
	w, ok := f.weights[key]
	if !ok {
		return 0, errors.NewNotFoundError("traffic route not initialized for workload")
	}
	return w, nil
}
