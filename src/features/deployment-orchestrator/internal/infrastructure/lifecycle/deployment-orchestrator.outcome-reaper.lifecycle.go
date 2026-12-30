/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR OUTCOME REAPER LIFECYCLE (V.3 role 16)
 1. Role:
    - Background worker implementing kernel.Lifecycle that periodically finalizes runs whose
    record-outcome step never completed within temporal.outcome_recovery_window_seconds.
 2. Invariants:
    - Started only by the composition root; tick interval comes from temporal.outcome_reaper_interval_seconds.
    - Zero goroutines in the constructor; zero inline comments below this header; <= 30 lines per function.
*/
package lifecycle

import (
	"context"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
)

const (
	outcomeReaperName    = "deployment-orchestrator-outcome-reaper"
	outcomeReaperSpan    = "deployment-orchestrator.lifecycle.outcome_reaper.run"
	outcomeReaperFailLog = "outcome reaper iteration error"
	outcomeReaperDoneLog = "outcome reaper finalized stale runs"
	featureAttrKey       = "app.feature"
	featureAttrValue     = "deployment-orchestrator"
	roleAttrKey          = "app.role"
	roleAttrValue        = "lifecycle"
	recoveredAttrKey     = "recovered"
	errorAttrKey         = "error"
)

type OutcomeRecoverer interface {
	RecoverStaleOutcomes(ctx context.Context) (int, error)
}

type OutcomeReaperLifecycle struct {
	exclusive   db.Exclusive
	svc         OutcomeRecoverer
	interval    time.Duration
	tickTimeout time.Duration
	cancel      context.CancelFunc
	ready       atomic.Bool
}

func NewOutcomeReaperLifecycle(svc OutcomeRecoverer, interval, tickTimeout time.Duration) *OutcomeReaperLifecycle {
	return &OutcomeReaperLifecycle{svc: svc, interval: interval, tickTimeout: tickTimeout}
}

func (l *OutcomeReaperLifecycle) SetExclusive(e db.Exclusive) { l.exclusive = e }

func (l *OutcomeReaperLifecycle) Name() string { return outcomeReaperName }

func (l *OutcomeReaperLifecycle) Ready() bool { return l.ready.Load() }

func (l *OutcomeReaperLifecycle) Start(ctx context.Context) error {
	runCtx, cancel := context.WithCancel(ctx)
	l.cancel = cancel
	l.ready.Store(true)
	instrument.Launch(runCtx, l.runLoop)
	return nil
}

func (l *OutcomeReaperLifecycle) Stop(_ context.Context) error {
	if l.cancel != nil {
		l.cancel()
	}
	l.ready.Store(false)
	return nil
}

func (l *OutcomeReaperLifecycle) runLoop(loopCtx context.Context) {
	ticker := time.NewTicker(l.interval)
	defer ticker.Stop()
	for {
		select {
		case <-loopCtx.Done():
			return
		case <-ticker.C:
			l.exclusive.Run(loopCtx, l.RunOnce)
		}
	}
}

func (l *OutcomeReaperLifecycle) RunOnce(ctx context.Context) {
	var recovered int
	tickCtx, cancel := context.WithTimeout(ctx, l.tickTimeout)
	defer cancel()
	err := instrument.Span(tickCtx, outcomeReaperSpan, func(spanCtx context.Context) error {
		var recErr error
		recovered, recErr = l.svc.RecoverStaleOutcomes(spanCtx)
		return recErr
	}, attribute.String(featureAttrKey, featureAttrValue), attribute.String(roleAttrKey, roleAttrValue))
	if err != nil {
		instrument.Log(ctx, observability.LogLevelWarn, outcomeReaperFailLog, observability.String(errorAttrKey, err.Error()))
	}
	if recovered > 0 {
		instrument.Log(ctx, observability.LogLevelInfo, outcomeReaperDoneLog, observability.Int(recoveredAttrKey, recovered))
	}
}
