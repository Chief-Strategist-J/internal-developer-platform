/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR APP EXECUTOR LIFECYCLE (V.3 role 16)
 1. Role:
    - Background worker implementing kernel.Lifecycle that advances unfinished Kubernetes application deployments one step per tick.
 2. Invariants:
    - Started only by the composition root; interval and tick timeout come from the temporal reaper settings.
    - Zero goroutines in the constructor; zero inline comments below this header.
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
	appExecutorName    = "deployment-orchestrator-app-executor"
	appExecutorSpan    = "deployment-orchestrator.lifecycle.app_executor.run"
	appExecutorFailLog = "app deployment executor iteration error"
	appExecutorDoneLog = "app deployment executor advanced deployments"
)

type AppDeploymentAdvancer interface {
	AdvanceAppDeployments(ctx context.Context) (int, error)
}

type AppExecutorLifecycle struct {
	svc         AppDeploymentAdvancer
	interval    time.Duration
	tickTimeout time.Duration
	cancel      context.CancelFunc
	done        chan struct{}
	ready       atomic.Bool
}

func NewAppExecutorLifecycle(svc AppDeploymentAdvancer, interval, tickTimeout time.Duration) *AppExecutorLifecycle {
	return &AppExecutorLifecycle{svc: svc, interval: interval, tickTimeout: tickTimeout}
}

func (l *AppExecutorLifecycle) Name() string { return appExecutorName }

func (l *AppExecutorLifecycle) Ready() bool { return l.ready.Load() }

func (l *AppExecutorLifecycle) Start(ctx context.Context) error {
	runCtx, cancel := context.WithCancel(ctx)
	l.cancel = cancel
	l.ready.Store(true)
	l.done = make(chan struct{})
	instrument.Launch(runCtx, func(loopCtx context.Context) {
		defer close(l.done)
		l.runLoop(loopCtx)
	})
	return nil
}

func (l *AppExecutorLifecycle) Stop(ctx context.Context) error {
	l.ready.Store(false)
	if l.cancel == nil {
		return nil
	}
	l.cancel()
	select {
	case <-l.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (l *AppExecutorLifecycle) runLoop(loopCtx context.Context) {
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

func (l *AppExecutorLifecycle) RunOnce(ctx context.Context) {
	var advanced int
	tickCtx, cancel := context.WithTimeout(ctx, l.tickTimeout)
	defer cancel()
	err := instrument.Span(tickCtx, appExecutorSpan, func(spanCtx context.Context) error {
		var advErr error
		advanced, advErr = l.svc.AdvanceAppDeployments(spanCtx)
		return advErr
	}, attribute.String(featureAttrKey, featureAttrValue), attribute.String(roleAttrKey, roleAttrValue))
	if err != nil {
		instrument.Log(ctx, observability.LogLevelWarn, appExecutorFailLog, observability.String(errorAttrKey, err.Error()))
	}
	if advanced > 0 {
		instrument.Log(ctx, observability.LogLevelInfo, appExecutorDoneLog, observability.Int(advancedAttrKey, advanced))
	}
}
