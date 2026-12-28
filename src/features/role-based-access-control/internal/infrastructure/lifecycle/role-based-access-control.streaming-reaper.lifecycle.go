/*
ALGORITHM & ARCHITECTURE BLUEPRINT: RBAC STREAMING SESSION REAPER LIFECYCLE

 1. Role (V.3 role 16, G-11, L-04):
    - Runs periodic sweeps to close streaming terminal sessions whose JWT or heartbeat window expired.
 2. Invariants:
    - Ticker lives strictly in lifecycle, never in RBACService (G-11).
    - Zero mid-function inline comments.
*/
package lifecycle

import (
	"context"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/role-based-access-control/internal/infrastructure/recovery"
	"internal-developer-platform/src/features/role-based-access-control/internal/service"
	"internal-developer-platform/src/infra/observability/instrument"
)

const defaultReaperInterval = 60 * time.Second

type StreamingReaperLifecycle struct {
	svc      *service.RBACService
	interval time.Duration
	ready    atomic.Bool
	cancel   context.CancelFunc
	done     chan struct{}
}

func NewStreamingReaperLifecycle(svc *service.RBACService, interval time.Duration) *StreamingReaperLifecycle {
	if interval <= 0 {
		interval = defaultReaperInterval
	}
	return &StreamingReaperLifecycle{
		svc:      svc,
		interval: interval,
		done:     make(chan struct{}),
	}
}

func (l *StreamingReaperLifecycle) Name() string {
	return "rbac.streaming-reaper"
}

func (l *StreamingReaperLifecycle) Start(ctx context.Context) error {
	child, cancel := context.WithCancel(ctx)
	l.cancel = cancel
	instrument.Launch(child, l.run)
	return nil
}

func (l *StreamingReaperLifecycle) Stop(ctx context.Context) error {
	if l.cancel != nil {
		l.cancel()
	}
	select {
	case <-l.done:
	case <-ctx.Done():
	}
	return nil
}

func (l *StreamingReaperLifecycle) Ready() bool {
	return l.ready.Load()
}

func (l *StreamingReaperLifecycle) run(ctx context.Context) {
	defer close(l.done)
	ticker := time.NewTicker(l.interval)
	defer ticker.Stop()
	l.ready.Store(true)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			err := instrument.LinkedRootSpan(ctx, "role-based-access-control.lifecycle.streaming_reaper.tick", nil, func(iterCtx context.Context) error {
				reaped := l.svc.ReapExpiredStreamingSessions(iterCtx)
				instrument.SetAttrs(iterCtx, attribute.Int("reaped_sessions", reaped))
				return nil
			}, attribute.String("app.feature", "role-based-access-control"), attribute.String("app.role", "lifecycle"))
			recovery.Note(ctx, "retry_next_tick", err)
		}
	}
}
