/*
ALGORITHM & ARCHITECTURE BLUEPRINT: FAKE DR GUARD ADAPTER (V.3 role 11, I-111 Port Conformance)

 1. Purpose:
    - Maintained fake implementation of ports.DRGuardPort passing DR guard port conformance tests.
 2. Invariants:
    - Zero inline comments below header.
*/

package adapters

import (
	"context"
	"fmt"
	"sync"

	"internal-developer-platform/src/shared/errors"
)

type FakeDRGuardAdapter struct {
	mu       sync.RWMutex
	fenced   map[string]bool
	forceErr error
}

func NewFakeDRGuardAdapter() *FakeDRGuardAdapter {
	return &FakeDRGuardAdapter{
		fenced: make(map[string]bool),
	}
}

func (f *FakeDRGuardAdapter) SetWorkloadFenced(tenantID, workloadID string, fenced bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	key := fmt.Sprintf("%s:%s", tenantID, workloadID)
	f.fenced[key] = fenced
}

func (f *FakeDRGuardAdapter) SetForcedError(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.forceErr = err
}

func (f *FakeDRGuardAdapter) IsWorkloadFenced(ctx context.Context, tenantID, workloadID string) (bool, error) {
	if err := ctx.Err(); err != nil {
		return true, errors.NewDeadlineExceededError(err.Error())
	}
	f.mu.RLock()
	defer f.mu.RUnlock()
	if f.forceErr != nil {
		return true, f.forceErr
	}
	key := fmt.Sprintf("%s:%s", tenantID, workloadID)
	return f.fenced[key], nil
}
