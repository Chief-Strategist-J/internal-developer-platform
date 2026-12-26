/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INFRASTRUCTURE AS CODE RUNNER LIFECYCLE (V.3 role 16, Invariant G, G-11)

1. Purpose:
   - Periodically drives every non-terminal run one durable step further (durable resume after restart), then runs the
     TTL, drift and stuck-lock sweeps. Started only by the composition root through Lifecycle.Start.
2. Invariants:
   - No timers or goroutines in constructors; the loop starts in Start via instrument.Launch and stops on Stop (safe to call twice).
   - Only the replica holding the advisory lock drives runs, so one run is never applied twice at once; the lock dies with its session.
   - A failing tick is logged and retried next tick; it never marks work done.
   - Zero inline comments below this header.
*/

package lifecycle

import (
	"context"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"internal-developer-platform/src/features/infrastructure-as-code/internal/contracts"
	"internal-developer-platform/src/features/infrastructure-as-code/internal/service"
	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
)

type RunnerLifecycle struct {
	svc      *service.InfrastructureAsCodeService
	interval time.Duration
	sweep    time.Duration
	step     time.Duration
	limit    int
	ready    atomic.Bool
	cancel   context.CancelFunc
	done     chan struct{}

	exclusive db.Exclusive
}

func NewRunnerLifecycle(svc *service.InfrastructureAsCodeService, interval, sweep, step time.Duration, limit int) *RunnerLifecycle {
	return &RunnerLifecycle{svc: svc, interval: interval, sweep: sweep, step: step, limit: limit, done: make(chan struct{})}
}

func (l *RunnerLifecycle) SetExclusive(e db.Exclusive) { l.exclusive = e }

func (l *RunnerLifecycle) Name() string {
	return "infrastructure-as-code.runner"
}

func (l *RunnerLifecycle) Start(ctx context.Context) error {
	child, cancel := context.WithCancel(ctx)
	l.cancel = cancel
	instrument.Launch(child, l.run)
	return nil
}

func (l *RunnerLifecycle) Stop(ctx context.Context) error {
	if l.cancel != nil {
		l.cancel()
	}
	select {
	case <-l.done:
	case <-ctx.Done():
	}
	return nil
}

func (l *RunnerLifecycle) Ready() bool {
	return l.ready.Load()
}

func (l *RunnerLifecycle) run(ctx context.Context) {
	defer close(l.done)
	runTick, sweepTick := time.NewTicker(l.interval), time.NewTicker(l.sweep)
	defer runTick.Stop()
	defer sweepTick.Stop()
	l.ready.Store(true)
	for {
		select {
		case <-ctx.Done():
			return
		case <-runTick.C:
			l.exclusive.Run(ctx, l.driveOnce)
		case <-sweepTick.C:
			l.sweepOnce(ctx)
		}
	}
}

func (l *RunnerLifecycle) driveOnce(ctx context.Context) {
	l.guarded(ctx, "drive", func(c context.Context) error { return l.svc.DriveActive(c, l.limit) })
}

func (l *RunnerLifecycle) sweepOnce(ctx context.Context) {
	l.guarded(ctx, "ttl", func(c context.Context) error { return l.svc.SweepExpired(c, l.limit) })
	l.guarded(ctx, "drift", func(c context.Context) error { return l.svc.SweepDrift(c, l.limit) })
	l.guarded(ctx, "locks", l.svc.SweepLocks)
}

func (l *RunnerLifecycle) guarded(ctx context.Context, name string, fn func(context.Context) error) {
	tick, cancel := context.WithTimeout(ctx, l.step)
	defer cancel()
	if err := instrument.LinkedRootSpan(tick, contracts.SpanRunnerRun, nil, fn, attribute.String(contracts.AttrStepName, name)); err != nil {
		observability.GetLogger().Warn(tick, "infrastructure-as-code runner tick failed", observability.String("tick", name), observability.String("error", err.Error()))
	}
}
