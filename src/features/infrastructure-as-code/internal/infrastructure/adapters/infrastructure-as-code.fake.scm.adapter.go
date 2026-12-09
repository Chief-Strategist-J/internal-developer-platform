/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INFRASTRUCTURE AS CODE FAKE SCM ADAPTER (V.3 role 11, Invariant A)

1. Purpose:
   - FAKE SCMPort double. A real Git host adapter (signed bot commit on a branch plus a pull request) is NOT implemented; production without one is fail-closed through the unconfigured adapter.
2. Invariants:
   - Commits are keyed by the idempotency key so a replay returns the same reference and never a second commit.
   - Zero inline comments below this header.
*/

package adapters

import (
	"context"
	"sync"

	"internal-developer-platform/src/features/infrastructure-as-code/internal/contracts"
)

type FakeSCMAdapter struct {
	mu      sync.Mutex
	commits map[string]string
	Err     error
}

func NewFakeSCMAdapter() *FakeSCMAdapter {
	return &FakeSCMAdapter{commits: map[string]string{}}
}

func (a *FakeSCMAdapter) CommitConfig(_ context.Context, run contracts.Run, _, key string) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.Err != nil {
		return "", a.Err
	}
	if ref, ok := a.commits[key]; ok {
		return ref, nil
	}
	ref := "fake-pr/" + run.PublicID
	a.commits[key] = ref
	return ref, nil
}

func (a *FakeSCMAdapter) Commits() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.commits)
}
