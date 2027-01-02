/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVER LOG COLLECTOR WORKER (V.3 role 11)

 1. Role:
    - Runs one log copy pass per interval on one replica.
*/
package lifecycle

import (
	"context"
	"sync/atomic"
	"time"

	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
)

type LogCollector interface {
	CollectLogs(ctx context.Context) error
}

type LogCollectorLifecycle struct {
	exclusive db.Exclusive
	collector LogCollector
	interval  time.Duration
	ready     atomic.Bool
	cancel    context.CancelFunc
	done      chan struct{}
}

func NewLogCollectorLifecycle(c LogCollector, interval time.Duration, e db.Exclusive) *LogCollectorLifecycle {
	return &LogCollectorLifecycle{collector: c, interval: interval, exclusive: e, done: make(chan struct{})}
}

func (l *LogCollectorLifecycle) Name() string { return "server-deployment-log-collector" }

func (l *LogCollectorLifecycle) Ready() bool { return l.ready.Load() }

func (l *LogCollectorLifecycle) Start(ctx context.Context) error {
	child, cancel := context.WithCancel(ctx)
	l.cancel = cancel
	instrument.Launch(child, l.run)
	return nil
}

func (l *LogCollectorLifecycle) Stop(ctx context.Context) error {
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

func (l *LogCollectorLifecycle) run(ctx context.Context) {
	defer close(l.done)
	tick := time.NewTicker(l.interval)
	defer tick.Stop()
	l.ready.Store(true)
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			l.exclusive.Run(ctx, l.once)
		}
	}
}

func (l *LogCollectorLifecycle) once(ctx context.Context) {
	if err := instrument.LinkedRootSpan(ctx, "lifecycle.server-deployment.log_collector", nil, l.collector.CollectLogs); err != nil {
		observability.GetLogger().Warn(ctx, "log collection pass failed", observability.String("error", err.Error()))
	}
}
