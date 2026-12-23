/*
ALGORITHM & ARCHITECTURE BLUEPRINT: AUTOMATED ROLLBACK OUTBOX RELAY LIFECYCLE (V.3 role 16, D-03, G-11)
 1. Role:
    - Background worker implementing kernel.Lifecycle that relays automated_rollback.outbox rows in order.
 2. Invariants:
    - Started only by the composition root; interval and batch size come from rollback.outbox.* config and
    the worker is not built when either is unset.
    - With no publisher wired the service relays nothing and marks nothing.
    - Zero inline comments below this header; <= 30 lines per function.
*/
package lifecycle

import (
	"context"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/automated-rollback/internal/contracts"
	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
)

const (
	outboxRelayName = "automated-rollback-outbox-relay"
)

type OutboxRelayer interface {
	RelayOutbox(ctx context.Context, batch int) (int, error)
}

type OutboxRelayLifecycle struct {
	svc       OutboxRelayer
	interval  time.Duration
	batch     int
	cancel    context.CancelFunc
	ready     atomic.Bool
	exclusive db.Exclusive
}

func (l *OutboxRelayLifecycle) SetExclusive(e db.Exclusive) { l.exclusive = e }

func NewOutboxRelayLifecycle(svc OutboxRelayer, interval time.Duration, batch int) *OutboxRelayLifecycle {
	return &OutboxRelayLifecycle{svc: svc, interval: interval, batch: batch}
}

func (l *OutboxRelayLifecycle) Name() string { return outboxRelayName }

func (l *OutboxRelayLifecycle) Ready() bool { return l.ready.Load() }

func (l *OutboxRelayLifecycle) Start(ctx context.Context) error {
	runCtx, cancel := context.WithCancel(ctx)
	l.cancel = cancel
	l.ready.Store(true)
	instrument.Launch(runCtx, l.runLoop)
	return nil
}

func (l *OutboxRelayLifecycle) Stop(_ context.Context) error {
	if l.cancel != nil {
		l.cancel()
	}
	l.ready.Store(false)
	return nil
}

func (l *OutboxRelayLifecycle) runLoop(loopCtx context.Context) {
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

func (l *OutboxRelayLifecycle) RunOnce(ctx context.Context) {
	err := instrument.LinkedRootSpan(ctx, contracts.SpanOutboxRelayRun, nil, func(spanCtx context.Context) error {
		relayed, relayErr := l.svc.RelayOutbox(spanCtx, l.batch)
		instrument.SetAttrs(spanCtx, attribute.Int(contracts.AttrRelayBatch, l.batch), attribute.Int(contracts.AttrRelayRelayed, relayed))
		return relayErr
	}, attribute.String(featureAttrKey, featureAttrValue), attribute.String(roleAttrKey, roleAttrValue))
	if err != nil {
		instrument.Log(ctx, observability.LogLevelWarn, "outbox relay iteration error", observability.String(errorAttrKey, err.Error()))
	}
}
