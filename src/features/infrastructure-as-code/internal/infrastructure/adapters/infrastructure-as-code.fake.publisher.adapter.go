/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INFRASTRUCTURE AS CODE FAKE PUBLISHER ADAPTER (V.3 role 11, Invariant A)

1. Purpose:
   - FAKE PublisherPort double that records events and can be forced to fail so tests prove the outbox relay never marks an unpublished event.
2. Invariants:
   - Failure leaves the event unpublished; success records the event once.
   - Zero inline comments below this header.
*/

package adapters

import (
	"context"
	"sync"

	"internal-developer-platform/src/features/infrastructure-as-code/internal/contracts"
)

type FakePublisherAdapter struct {
	mu     sync.Mutex
	Events []contracts.OutboxEvent
	Err    error
}

func NewFakePublisherAdapter() *FakePublisherAdapter {
	return &FakePublisherAdapter{}
}

func (a *FakePublisherAdapter) Publish(_ context.Context, ev contracts.OutboxEvent) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.Err != nil {
		return a.Err
	}
	a.Events = append(a.Events, ev)
	return nil
}
