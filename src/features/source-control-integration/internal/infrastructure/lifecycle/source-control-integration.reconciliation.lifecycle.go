/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL RECONCILIATION LIFECYCLE (V.3 role 16, G-11, L-04)

 1. Role:
    - Periodically reconciles active CI runs against configured external CI runners under db.Exclusive.
 2. Invariants:
    - Started only via instrument.Launch; constructors never spawn goroutines.
    - Each tick opens a fresh LinkedRootSpan and honors context cancellation. Zero inline comments below this header.
*/
package lifecycle

import (
	"context"
	"sync/atomic"
	"time"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
)

type RunReconciler interface {
	ReconcileRuns(ctx context.Context, limit int) (int, error)
}

type ReconciliationLifecycle struct {
	reconciler RunReconciler
	interval   time.Duration
	batchSize  int
	ready      atomic.Bool
	cancel     context.CancelFunc
	done       chan struct{}
	exclusive  db.Exclusive
}

func NewReconciliationLifecycle(reconciler RunReconciler, cfg contracts.Config) *ReconciliationLifecycle {
	interval := time.Duration(max(1, cfg.CIPollIntervalSeconds)) * time.Second
	batch := max(1, cfg.CIPollBatchSize)
	return &ReconciliationLifecycle{
		reconciler: reconciler, interval: interval, batchSize: batch, done: make(chan struct{}),
	}
}

func (l *ReconciliationLifecycle) SetExclusive(e db.Exclusive) { l.exclusive = e }

func (l *ReconciliationLifecycle) Name() string { return contracts.FeatureName + ".reconciliation" }

func (l *ReconciliationLifecycle) Ready() bool { return l.ready.Load() }

func (l *ReconciliationLifecycle) Start(ctx context.Context) error {
	child, cancel := context.WithCancel(ctx)
	l.cancel = cancel
	instrument.Launch(child, l.run)
	return nil
}

func (l *ReconciliationLifecycle) Stop(ctx context.Context) error {
	if l.cancel == nil {
		return nil
	}
	l.cancel()
	select {
	case <-l.done:
	case <-ctx.Done():
	}
	return nil
}

func (l *ReconciliationLifecycle) run(ctx context.Context) {
	defer close(l.done)
	ticker := time.NewTicker(l.interval)
	defer ticker.Stop()
	l.ready.Store(true)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			l.exclusive.Run(ctx, l.tick)
		}
	}
}

func (l *ReconciliationLifecycle) tick(ctx context.Context) {
	err := instrument.LinkedRootSpan(ctx, contracts.SpanPollRun, nil, func(ctx context.Context) error {
		_, recErr := l.reconciler.ReconcileRuns(ctx, l.batchSize)
		return recErr
	})
	if err != nil {
		instrument.Log(ctx, observability.LogLevelError, "source-control reconciliation tick failed", observability.String("error", err.Error()))
	}
}
