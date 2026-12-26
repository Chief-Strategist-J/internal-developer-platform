/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IDEMPOTENCY EFFECT & OPERATION TRACKER

1. Purpose:
  - Tracks within a request context whether an irreversible side effect or downstream mutation has begun and captures any emitted operation public identifier.
  - Enables IdempotencyMiddleware to distinguish safe retry cleanup (pre-effect 5xx) from pending_confirmation fail-safe responses (post-effect 5xx or timeout per AP-41).

2. Invariants:
  - Thread-safe per-request tracker via atomic/mutex state; safe no-op when called outside idempotent requests.
  - Zero inline comments inside function bodies.
*/
package middleware

import (
	"context"
	"sync"

	"internal-developer-platform/src/infra/effect"
)

type idempotencyTrackerKey struct{}

type idempotencyTracker struct {
	mu            sync.Mutex
	effectStarted bool
	operationID   string
}

func withIdempotencyTracker(ctx context.Context) (context.Context, *idempotencyTracker) {
	t := &idempotencyTracker{}
	ctx = context.WithValue(ctx, idempotencyTrackerKey{}, t)
	return effect.With(ctx, t.markStarted), t
}

func (t *idempotencyTracker) markStarted() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.effectStarted = true
}

func SetOperationID(ctx context.Context, opID string) {
	if ctx == nil || opID == "" {
		return
	}
	if t, ok := ctx.Value(idempotencyTrackerKey{}).(*idempotencyTracker); ok && t != nil {
		t.mu.Lock()
		t.effectStarted = true
		t.operationID = opID
		t.mu.Unlock()
	}
}

func (t *idempotencyTracker) snapshot() (bool, string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.effectStarted, t.operationID
}
