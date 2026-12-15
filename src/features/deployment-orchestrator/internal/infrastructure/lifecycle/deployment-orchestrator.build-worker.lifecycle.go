/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR BUILD WORKER LIFECYCLE (V.3 role 16, O-30)
 1. Role:
    - Background worker implementing kernel.Lifecycle that claims queued server and ci build runs and advances them one pass per tick.
 2. Invariants:
    - Started only by the composition root; interval and tick timeout come from build.worker_interval_seconds and build.worker_tick_timeout_seconds.
    - Sequential within a tick, so concurrency per replica is bounded by build.batch_size. Zero goroutines in the constructor; zero inline comments below this header.
*/
package lifecycle

import (
	"context"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
)

const (
	buildWorkerName    = "deployment-orchestrator-build-worker"
	buildWorkerSpan    = "deployment-orchestrator.lifecycle.build_worker.tick"
	buildWorkerFailLog = "build worker iteration error"
	buildWorkerDoneLog = "build worker advanced runs"
	advancedAttrKey    = "advanced"
)

type BuildAdvancer interface {
	ProcessPendingBuilds(ctx context.Context) (int, error)
}

type BuildWorkerLifecycle struct {
	svc         BuildAdvancer
	interval    time.Duration
	tickTimeout time.Duration
	cancel      context.CancelFunc
	ready       atomic.Bool
}

func NewBuildWorkerLifecycle(svc BuildAdvancer, interval, tickTimeout time.Duration) *BuildWorkerLifecycle {
	return &BuildWorkerLifecycle{svc: svc, interval: interval, tickTimeout: tickTimeout}
}

func (l *BuildWorkerLifecycle) Name() string { return buildWorkerName }

func (l *BuildWorkerLifecycle) Ready() bool { return l.ready.Load() }

func (l *BuildWorkerLifecycle) Start(ctx context.Context) error {
	runCtx, cancel := context.WithCancel(ctx)
	l.cancel = cancel
	l.ready.Store(true)
	instrument.Launch(runCtx, l.runLoop)
	return nil
}

func (l *BuildWorkerLifecycle) Stop(_ context.Context) error {
	if l.cancel != nil {
		l.cancel()
	}
	l.ready.Store(false)
	return nil
}

func (l *BuildWorkerLifecycle) runLoop(loopCtx context.Context) {
	ticker := time.NewTicker(l.interval)
	defer ticker.Stop()
	for {
		select {
		case <-loopCtx.Done():
			return
		case <-ticker.C:
			l.RunOnce(loopCtx)
		}
	}
}

func (l *BuildWorkerLifecycle) RunOnce(ctx context.Context) {
	var advanced int
	tickCtx, cancel := context.WithTimeout(ctx, l.tickTimeout)
	defer cancel()
	err := instrument.Span(tickCtx, buildWorkerSpan, func(spanCtx context.Context) error {
		var advErr error
		advanced, advErr = l.svc.ProcessPendingBuilds(spanCtx)
		return advErr
	}, attribute.String(featureAttrKey, featureAttrValue), attribute.String(roleAttrKey, roleAttrValue))
	if err != nil {
		instrument.Log(ctx, observability.LogLevelWarn, buildWorkerFailLog, observability.String(errorAttrKey, err.Error()))
	}
	if advanced > 0 {
		instrument.Log(ctx, observability.LogLevelInfo, buildWorkerDoneLog, observability.Int(advancedAttrKey, advanced))
	}
}
