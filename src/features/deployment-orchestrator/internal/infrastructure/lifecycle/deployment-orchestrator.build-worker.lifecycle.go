/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR BUILD WORKER LIFECYCLE (V.3 role 16, O-30)
 1. Role:
    - Background worker implementing kernel.Lifecycle that claims queued server and ci build runs and advances them one pass per tick.
 2. Invariants:
    - Started only by the composition root; interval, tick timeout, per-replica concurrency and shutdown wait come from build.worker_interval_seconds, build.worker_tick_timeout_seconds, build.max_concurrent_builds and build.worker_shutdown_timeout_seconds.
    - The tick only claims runs; each claimed run advances on its own goroutine bound to the loop context (not the tick context), limited by a slot semaphore. A panic in a tick or in a run is recovered and the loop continues.
    - Stop cancels the loop context and waits for in-flight runs, bounded by the shutdown timeout; cancelled runs are released by the service, never failed. Zero goroutines in the constructor; zero inline comments below this header.
*/
package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
)

const (
	buildWorkerName      = "deployment-orchestrator-build-worker"
	buildWorkerSpan      = "deployment-orchestrator.lifecycle.build_worker.run"
	buildWorkerPanicSpan = "deployment-orchestrator.lifecycle.build_worker.panic"
	buildWorkerFailLog   = "build worker iteration error"
	buildWorkerRunLog    = "build worker run error"
	buildWorkerDoneLog   = "build worker advanced runs"
	buildWorkerPanicLog  = "build worker panic recovered"
	advancedAttrKey      = "advanced"
	panicTypeAttrKey     = "panic_type"
	runIDAttrKey         = "run_id"
)

var errBuildWorkerStopTimeout = errors.New("build worker did not stop within the shutdown timeout")

type BuildAdvancer interface {
	ClaimPendingBuilds(ctx context.Context, limit int) ([]contracts.DeploymentRun, error)
	AdvanceBuild(ctx context.Context, run contracts.DeploymentRun) error
}

type BuildWorkerSettings struct {
	Interval        time.Duration
	TickTimeout     time.Duration
	MaxConcurrent   int
	ShutdownTimeout time.Duration
}

type BuildWorkerLifecycle struct {
	svc      BuildAdvancer
	settings BuildWorkerSettings
	slots    chan struct{}
	wg       sync.WaitGroup
	cancel   context.CancelFunc
	ready    atomic.Bool
}

func NewBuildWorkerLifecycle(svc BuildAdvancer, settings BuildWorkerSettings) *BuildWorkerLifecycle {
	return &BuildWorkerLifecycle{svc: svc, settings: settings, slots: make(chan struct{}, max(settings.MaxConcurrent, 1))}
}

func (l *BuildWorkerLifecycle) Name() string { return buildWorkerName }

func (l *BuildWorkerLifecycle) Ready() bool { return l.ready.Load() }

func (l *BuildWorkerLifecycle) Start(ctx context.Context) error {
	runCtx, cancel := context.WithCancel(ctx)
	l.cancel = cancel
	l.ready.Store(true)
	l.wg.Add(1)
	instrument.Launch(runCtx, l.runLoop)
	return nil
}

func (l *BuildWorkerLifecycle) Stop(ctx context.Context) error {
	if l.cancel != nil {
		l.cancel()
	}
	l.ready.Store(false)
	done := make(chan struct{})
	instrument.Launch(ctx, func(context.Context) {
		l.wg.Wait()
		close(done)
	})
	timer := time.NewTimer(l.settings.ShutdownTimeout)
	defer timer.Stop()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return errBuildWorkerStopTimeout
	}
}

func (l *BuildWorkerLifecycle) Wait() { l.wg.Wait() }

func (l *BuildWorkerLifecycle) runLoop(loopCtx context.Context) {
	defer l.wg.Done()
	ticker := time.NewTicker(l.settings.Interval)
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

func (l *BuildWorkerLifecycle) recoverPanic(ctx context.Context) {
	if r := recover(); r != nil {
		panicType := fmt.Sprintf("%T", r)
		_ = instrument.Span(ctx, buildWorkerPanicSpan, func(context.Context) error {
			return instrument.NewError(panicType, buildWorkerPanicLog)
		})
		instrument.Log(ctx, observability.LogLevelError, buildWorkerPanicLog, observability.String(panicTypeAttrKey, panicType))
	}
}

func (l *BuildWorkerLifecycle) RunOnce(ctx context.Context) {
	defer l.recoverPanic(ctx)
	free := cap(l.slots) - len(l.slots)
	if free <= 0 {
		return
	}
	var runs []contracts.DeploymentRun
	tickCtx, cancel := context.WithTimeout(ctx, l.settings.TickTimeout)
	defer cancel()
	err := instrument.Span(tickCtx, buildWorkerSpan, func(spanCtx context.Context) error {
		var claimErr error
		runs, claimErr = l.svc.ClaimPendingBuilds(spanCtx, free)
		return claimErr
	}, attribute.String(featureAttrKey, featureAttrValue), attribute.String(roleAttrKey, roleAttrValue))
	if err != nil {
		instrument.Log(ctx, observability.LogLevelWarn, buildWorkerFailLog, observability.String(errorAttrKey, err.Error()))
	}
	for _, run := range runs {
		l.dispatch(ctx, run)
	}
	if len(runs) > 0 {
		instrument.Log(ctx, observability.LogLevelInfo, buildWorkerDoneLog, observability.Int(advancedAttrKey, len(runs)))
	}
}

func (l *BuildWorkerLifecycle) dispatch(ctx context.Context, run contracts.DeploymentRun) {
	l.slots <- struct{}{}
	l.wg.Add(1)
	instrument.Launch(ctx, func(runCtx context.Context) {
		defer l.release()
		defer l.recoverPanic(runCtx)
		if err := l.svc.AdvanceBuild(runCtx, run); err != nil {
			instrument.Log(runCtx, observability.LogLevelWarn, buildWorkerRunLog, observability.String(runIDAttrKey, run.ID), observability.String(errorAttrKey, err.Error()))
		}
	})
}

func (l *BuildWorkerLifecycle) release() {
	<-l.slots
	l.wg.Done()
}
