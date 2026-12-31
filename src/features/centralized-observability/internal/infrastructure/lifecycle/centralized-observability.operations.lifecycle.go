/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY OPERATIONS LIFECYCLE (V.3 role 16)

 1. Role:
    - Runs due health checks and investigations on an interval.
 2. Invariants:
    - Claims skip locked rows, so several workers do not repeat one item. Zero inline comments below this header.
*/
package lifecycle

import (
	"context"
	"sync"
	"time"

	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
)

type OperationsLifecycle struct {
	run      func(context.Context) error
	adopt    func(context.Context) error
	single   db.Exclusive
	enabled  func() bool
	interval time.Duration

	mu     sync.Mutex
	cancel context.CancelFunc
	done   chan struct{}
}

func NewOperationsLifecycle(run, adopt func(context.Context) error, single db.Exclusive, enabled func() bool, interval time.Duration) *OperationsLifecycle {
	return &OperationsLifecycle{run: run, adopt: adopt, single: single, enabled: enabled, interval: interval}
}

func (l *OperationsLifecycle) Name() string { return "centralized-observability.operations" }

func (l *OperationsLifecycle) Start(ctx context.Context) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.cancel != nil {
		return nil
	}
	ctx, l.cancel = context.WithCancel(context.WithoutCancel(ctx))
	l.done = make(chan struct{})
	go l.loop(ctx, l.done)
	return nil
}

func (l *OperationsLifecycle) loop(ctx context.Context, done chan struct{}) {
	defer close(done)
	ticker := time.NewTicker(l.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if !l.enabled() {
				continue
			}
			l.single.Run(ctx, func(ctx context.Context) {
				if err := l.adopt(ctx); err != nil && ctx.Err() == nil {
					instrument.Log(ctx, observability.LogLevelWarn, "application health checks were not adopted", observability.Field{Key: "error", Value: err.Error()})
				}
			})
			if err := l.run(ctx); err != nil && ctx.Err() == nil {
				instrument.Log(ctx, observability.LogLevelError, "monitoring worker run failed", observability.Field{Key: "error", Value: err.Error()})
			}
		}
	}
}

func (l *OperationsLifecycle) Stop(ctx context.Context) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.cancel == nil {
		return nil
	}
	l.cancel()
	l.cancel = nil
	select {
	case <-l.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (l *OperationsLifecycle) Ready() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.cancel != nil
}
