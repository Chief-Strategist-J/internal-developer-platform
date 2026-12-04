/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ENVIRONMENT MANAGEMENT PREVIEW REAPER LIFECYCLE (V.3 role 16, P3-1..P3-4)

 1. Role:
    - Long-running background worker implementing kernel.Lifecycle to reap expired ephemeral
      previews and warn on expiring cross-environment flows.
 2. Invariants:
    - Started exclusively by the composition root (G-11); idempotent Stop() draining cleanly.
    - Zero inline comments below this header; <= 30 lines per function.
*/
package lifecycle

import (
	"context"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/environment-management/internal/service"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
)

type PreviewReaperLifecycle struct {
	svc           *service.EnvironmentRegistryService
	interval      time.Duration
	driftInterval time.Duration
	lastDriftAt   time.Time
	cancel        context.CancelFunc
	ready         atomic.Bool
}

func NewPreviewReaperLifecycle(svc *service.EnvironmentRegistryService, interval time.Duration) *PreviewReaperLifecycle {
	if interval <= 0 {
		interval = 60 * time.Second
	}
	return &PreviewReaperLifecycle{svc: svc, interval: interval, driftInterval: 5 * time.Minute}
}

func (l *PreviewReaperLifecycle) SetDriftInterval(d time.Duration) {
	if d > 0 {
		l.driftInterval = d
	}
}

func (l *PreviewReaperLifecycle) Name() string {
	return "preview-reaper"
}

func (l *PreviewReaperLifecycle) Start(ctx context.Context) error {
	runCtx, cancel := context.WithCancel(ctx)
	l.cancel = cancel
	l.ready.Store(true)
	instrument.Launch(runCtx, l.runLoop)
	return nil
}

func (l *PreviewReaperLifecycle) runLoop(loopCtx context.Context) {
	ticker := time.NewTicker(l.interval)
	defer ticker.Stop()
	for {
		select {
		case <-loopCtx.Done():
			return
		case <-ticker.C:
			l.runOnce(loopCtx)
		}
	}
}

func (l *PreviewReaperLifecycle) runOnce(ctx context.Context) {
	if err := instrument.Span(ctx, "environment-management.lifecycle.reaper.tick", func(iterCtx context.Context) error {
		now := time.Now().UTC()
		if _, err := l.svc.ReapExpiredPreviews(iterCtx, now); err != nil {
			return err
		}
		if _, err := l.svc.DetectExpiringFlows(iterCtx); err != nil {
			return err
		}
		if _, err := l.svc.ExpireElapsedFlows(iterCtx, now); err != nil {
			return err
		}
		if now.Sub(l.lastDriftAt) >= l.driftInterval {
			_, _ = l.svc.ScanAllEnvironmentsDrift(iterCtx)
			l.lastDriftAt = now
		}
		_, err := l.svc.RelayOutboxEvents(iterCtx, 50)
		return err
	}, attribute.String("app.feature", "environment-management"), attribute.String("app.role", "lifecycle")); err != nil {
		instrument.Log(ctx, observability.LogLevelWarn, "preview reaper iteration error", observability.String("error", err.Error()))
	}
}

func (l *PreviewReaperLifecycle) Stop(_ context.Context) error {
	l.ready.Store(false)
	if l.cancel != nil {
		l.cancel()
	}
	return nil
}

func (l *PreviewReaperLifecycle) Ready() bool {
	return l.ready.Load()
}
