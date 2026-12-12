/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SECRETS MANAGEMENT LEASE SWEEPER LIFECYCLE (V.3 role 16, G-11, L-04, Case 03)

 1. Role:
    - Revokes expired, abandoned and queued leases under db.Exclusive, once at start and then on every tick.
 2. Invariants:
    - Started only through instrument.Launch. Each run is a root span. Zero inline comments below this header.
*/
package lifecycle

import (
	"context"
	"sync/atomic"
	"time"

	"internal-developer-platform/src/features/secrets-management/internal/contracts"
	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
)

type Sweeper interface {
	SweepLeases(ctx context.Context, limit int) (int, error)
}

type LeaseSweeperLifecycle struct {
	sweeper   Sweeper
	interval  time.Duration
	batchSize int
	ready     atomic.Bool
	cancel    context.CancelFunc
	done      chan struct{}
	exclusive db.Exclusive
}

func NewLeaseSweeperLifecycle(sweeper Sweeper, cfg contracts.Config) *LeaseSweeperLifecycle {
	return &LeaseSweeperLifecycle{
		sweeper:   sweeper,
		interval:  contracts.Seconds(cfg.SweepIntervalSeconds),
		batchSize: cfg.SweepBatchSize,
		done:      make(chan struct{}),
	}
}

func (l *LeaseSweeperLifecycle) SetExclusive(e db.Exclusive) { l.exclusive = e }

func (l *LeaseSweeperLifecycle) Name() string { return contracts.FeatureName + ".lease-sweeper" }

func (l *LeaseSweeperLifecycle) Ready() bool { return l.ready.Load() }

func (l *LeaseSweeperLifecycle) Start(ctx context.Context) error {
	child, cancel := context.WithCancel(ctx)
	l.cancel = cancel
	instrument.Launch(child, l.run)
	return nil
}

func (l *LeaseSweeperLifecycle) Stop(ctx context.Context) error {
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

func (l *LeaseSweeperLifecycle) run(ctx context.Context) {
	defer close(l.done)
	ticker := time.NewTicker(l.interval)
	defer ticker.Stop()
	l.ready.Store(true)
	for {
		l.exclusive.Run(ctx, l.tick)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (l *LeaseSweeperLifecycle) tick(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, l.interval)
	defer cancel()
	err := instrument.LinkedRootSpan(ctx, contracts.SpanSweepRun, nil, func(ctx context.Context) error {
		_, sweepErr := l.sweeper.SweepLeases(ctx, l.batchSize)
		return sweepErr
	})
	if err != nil {
		instrument.Log(ctx, observability.LogLevelError, "lease sweep failed", observability.String("error", err.Error()))
	}
}
