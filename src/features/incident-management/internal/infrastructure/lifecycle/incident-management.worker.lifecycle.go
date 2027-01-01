/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INCIDENT MANAGEMENT WORKER LIFECYCLE (V.3 role 16, G-11, I-54)

 1. Role:
    - Periodically drains the webhook inbox and runs due incident and handoff escalations under db.Exclusive.
 2. Invariants:
    - Started only through instrument.Launch; each run is a root span. Zero inline comments below this header.
*/
package lifecycle

import (
	"context"
	"errors"
	"sync/atomic"
	"time"

	"internal-developer-platform/src/features/incident-management/internal/contracts"
	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
)

type Worker interface {
	ProcessInbox(ctx context.Context) error
	Escalate(ctx context.Context) error
	EscalateHandoffs(ctx context.Context) error
}

type WorkerLifecycle struct {
	worker    Worker
	interval  time.Duration
	ready     atomic.Bool
	cancel    context.CancelFunc
	done      chan struct{}
	exclusive db.Exclusive
}

func NewWorkerLifecycle(worker Worker, interval time.Duration, exclusive db.Exclusive) *WorkerLifecycle {
	return &WorkerLifecycle{worker: worker, interval: interval, exclusive: exclusive, done: make(chan struct{})}
}

func (l *WorkerLifecycle) Name() string { return contracts.FeatureName + ".worker" }

func (l *WorkerLifecycle) Ready() bool { return l.ready.Load() }

func (l *WorkerLifecycle) Start(ctx context.Context) error {
	child, cancel := context.WithCancel(ctx)
	l.cancel = cancel
	instrument.Launch(child, l.run)
	return nil
}

func (l *WorkerLifecycle) Stop(ctx context.Context) error {
	if l.cancel == nil {
		return nil
	}
	l.cancel()
	select {
	case <-l.done:
	case <-ctx.Done():
		return instrument.FromExternal(ctx.Err())
	}
	return nil
}

func (l *WorkerLifecycle) run(ctx context.Context) {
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

func (l *WorkerLifecycle) tick(ctx context.Context) {
	_ = instrument.LinkedRootSpan(ctx, contracts.SpanWorkerRun, nil, func(ctx context.Context) error {
		err := errors.Join(l.worker.ProcessInbox(ctx), l.worker.Escalate(ctx), l.worker.EscalateHandoffs(ctx))
		if err != nil {
			instrument.Log(ctx, observability.LogLevelError, "incident worker tick failed", observability.String("error", err.Error()))
		}
		return err
	})
}
