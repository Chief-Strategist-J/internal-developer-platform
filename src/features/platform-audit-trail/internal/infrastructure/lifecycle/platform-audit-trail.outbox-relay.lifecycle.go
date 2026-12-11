/*
ALGORITHM & ARCHITECTURE BLUEPRINT: PLATFORM AUDIT TRAIL OUTBOX RELAY LIFECYCLE (V.3 role 16, G-11, L-04, D-03)

 1. Role:
    - Periodically relays audit_outbox rows into the append-only audit_events ledger under db.Exclusive, then prunes published rows past retention.
 2. Invariants:
    - Started only through instrument.Launch; no goroutines in constructors.
    - Each run is a root span (OB-10, OB-51); relay errors are logged per run and recorded at origin.
    - Zero inline comments below this header.
*/
package lifecycle

import (
	"context"
	"errors"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/platform-audit-trail/internal/contracts"
	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
)

type Relayer interface {
	RelayPending(ctx context.Context, limit int) (int, error)
	PruneOutbox(ctx context.Context, retention contracts.Retention) (int64, error)
}

type OutboxRelayLifecycle struct {
	relayer   Relayer
	interval  time.Duration
	batchSize int
	retention contracts.Retention
	ready     atomic.Bool
	cancel    context.CancelFunc
	done      chan struct{}
	exclusive db.Exclusive
}

func NewOutboxRelayLifecycle(relayer Relayer, interval time.Duration, batchSize int, retention contracts.Retention) *OutboxRelayLifecycle {
	return &OutboxRelayLifecycle{relayer: relayer, interval: interval, batchSize: batchSize, retention: retention, done: make(chan struct{})}
}

func (l *OutboxRelayLifecycle) SetExclusive(e db.Exclusive) { l.exclusive = e }

func (l *OutboxRelayLifecycle) Name() string { return "platform-audit-trail.outbox-relay" }

func (l *OutboxRelayLifecycle) Ready() bool { return l.ready.Load() }

func (l *OutboxRelayLifecycle) Start(ctx context.Context) error {
	child, cancel := context.WithCancel(ctx)
	l.cancel = cancel
	instrument.Launch(child, l.run)
	return nil
}

func (l *OutboxRelayLifecycle) Stop(ctx context.Context) error {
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

func (l *OutboxRelayLifecycle) run(ctx context.Context) {
	defer close(l.done)
	ticker := time.NewTicker(l.interval)
	defer ticker.Stop()
	l.ready.Store(true)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			l.exclusive.Run(ctx, l.tick)
		}
	}
}

func (l *OutboxRelayLifecycle) tick(ctx context.Context) {
	_ = instrument.LinkedRootSpan(ctx, contracts.SpanRelayRun, nil, func(ctx context.Context) error {
		_, relayErr := l.relayer.RelayPending(ctx, l.batchSize)
		_, pruneErr := l.relayer.PruneOutbox(ctx, l.retention)
		err := errors.Join(relayErr, pruneErr)
		if err != nil {
			instrument.Log(ctx, observability.LogLevelError, "audit outbox relay tick failed", observability.String("error", err.Error()))
		}
		return err
	}, attribute.String(contracts.AttrFeature, contracts.FeatureName), attribute.String(contracts.AttrRole, contracts.RoleLifecycle))
}
