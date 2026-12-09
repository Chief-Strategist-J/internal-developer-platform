/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INFRASTRUCTURE AS CODE FAKE STATE ADAPTER (V.3 role 11, Invariant A)

1. Purpose:
   - FAKE StatePort double. Real S3 and GCS state inspection and version restore are NOT implemented; production without one is fail-closed through the unconfigured adapter.
2. Invariants:
   - Inspect advances the serial and keeps the lineage unless a test overrides Next; Restore calls are recorded.
   - Zero inline comments below this header.
*/

package adapters

import (
	"context"
	"sync"

	"internal-developer-platform/src/features/infrastructure-as-code/internal/contracts"
)

type FakeStateAdapter struct {
	mu       sync.Mutex
	serial   int64
	Next     *contracts.StateMeta
	Restored []string
	Err      error
}

func NewFakeStateAdapter() *FakeStateAdapter {
	return &FakeStateAdapter{}
}

func (a *FakeStateAdapter) Inspect(_ context.Context, stackKey string) (contracts.StateMeta, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.Err != nil {
		return contracts.StateMeta{}, a.Err
	}
	if a.Next != nil {
		return *a.Next, nil
	}
	a.serial++
	return contracts.StateMeta{Hash: "state-" + stackKey + "-" + string(rune('a'+a.serial%26)), Lineage: "lineage-" + stackKey, Serial: a.serial, ResourceCount: 1, Valid: true}, nil
}

func (a *FakeStateAdapter) Restore(_ context.Context, stackKey, _, _ string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.Restored = append(a.Restored, stackKey)
	return a.Err
}
