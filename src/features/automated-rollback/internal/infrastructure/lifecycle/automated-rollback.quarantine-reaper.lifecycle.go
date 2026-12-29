/*
ALGORITHM & ARCHITECTURE BLUEPRINT: AUTOMATED ROLLBACK QUARANTINE REAPER LIFECYCLE (V.3 role 16, RB-11, EC-R15)
 1. Role:
    - Background worker implementing kernel.Lifecycle that deletes quarantined canary pods and their
    deny-all NetworkPolicy once the expiry written at isolation time has passed.
 2. Invariants:
    - Started only by the composition root; the tick interval comes from rollback.quarantine_reap_interval_seconds
    and the worker is not built when that value is unset.
    - A pod without a readable expiry is reported as an error each tick, never deleted.
    - Zero inline comments below this header; <= 30 lines per function.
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
	quarantineReaperName    = "automated-rollback-quarantine-reaper"
	quarantineReaperSpan    = "automated-rollback.lifecycle.quarantine_reaper.run"
	quarantineReaperFailLog = "quarantine reaper iteration error"
	quarantineReaperDoneLog = "quarantine reaper removed expired pods"
	featureAttrKey          = "app.feature"
	featureAttrValue        = "automated-rollback"
	roleAttrKey             = "app.role"
	roleAttrValue           = "lifecycle"
	reapedAttrKey           = "reaped"
	errorAttrKey            = "error"
)

type QuarantineReaper interface {
	WatchQuarantinedPods(ctx context.Context) error
	ReapExpiredQuarantines(ctx context.Context) (int, error)
}

type QuarantineReaperLifecycle struct {
	exclusive   db.Exclusive
	svc         QuarantineReaper
	interval    time.Duration
	tickTimeout time.Duration
	cancel      context.CancelFunc
	ready       atomic.Bool
}

func NewQuarantineReaperLifecycle(svc QuarantineReaper, interval, tickTimeout time.Duration) *QuarantineReaperLifecycle {
	return &QuarantineReaperLifecycle{svc: svc, interval: interval, tickTimeout: tickTimeout}
}

func (l *QuarantineReaperLifecycle) SetExclusive(e db.Exclusive) { l.exclusive = e }

func (l *QuarantineReaperLifecycle) Name() string { return quarantineReaperName }

func (l *QuarantineReaperLifecycle) Ready() bool { return l.ready.Load() }

func (l *QuarantineReaperLifecycle) Start(ctx context.Context) error {
	runCtx, cancel := context.WithCancel(ctx)
	l.cancel = cancel
	if err := l.svc.WatchQuarantinedPods(runCtx); err != nil {
		cancel()
		return err
	}
	l.ready.Store(true)
	instrument.Launch(runCtx, l.runLoop)
	return nil
}

func (l *QuarantineReaperLifecycle) Stop(_ context.Context) error {
	if l.cancel != nil {
		l.cancel()
	}
	l.ready.Store(false)
	return nil
}

func (l *QuarantineReaperLifecycle) runLoop(loopCtx context.Context) {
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

func (l *QuarantineReaperLifecycle) RunOnce(ctx context.Context) {
	var reaped int
	tickCtx, cancel := context.WithTimeout(ctx, l.tickTimeout)
	defer cancel()
	err := instrument.LinkedRootSpan(tickCtx, quarantineReaperSpan, nil, func(spanCtx context.Context) error {
		var reapErr error
		reaped, reapErr = l.svc.ReapExpiredQuarantines(spanCtx)
		return reapErr
	}, attribute.String(featureAttrKey, featureAttrValue), attribute.String(roleAttrKey, roleAttrValue))
	if err != nil {
		instrument.Log(ctx, observability.LogLevelWarn, quarantineReaperFailLog, observability.String(errorAttrKey, err.Error()))
	}
	if reaped > 0 {
		instrument.Log(ctx, observability.LogLevelInfo, quarantineReaperDoneLog, observability.Int(reapedAttrKey, reaped))
	}
}
