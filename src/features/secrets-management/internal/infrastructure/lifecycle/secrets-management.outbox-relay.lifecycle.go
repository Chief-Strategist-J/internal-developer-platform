/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SECRETS MANAGEMENT OUTBOX RELAY LIFECYCLE (V.3 role 16, G-11, L-04, D-03)

 1. Role:
    - Periodically publishes secrets_outbox rows under db.Exclusive.
 2. Invariants:
    - Started only through instrument.Launch; no goroutines in constructors. Each run is a root span.
    - Zero inline comments below this header.
*/
package lifecycle

import (
	"context"
	"sync/atomic"
	"time"

	"internal-developer-platform/src/features/secrets-management/internal/contracts"
	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
)

type Relayer interface {
	RelayPending(ctx context.Context, limit int) (int, error)
}

type OutboxRelayLifecycle struct {
	relayer   Relayer
	interval  time.Duration
	batchSize int
	ready     atomic.Bool
	cancel    context.CancelFunc
	done      chan struct{}
	exclusive db.Exclusive
}

func NewOutboxRelayLifecycle(relayer Relayer, cfg contracts.Config) *OutboxRelayLifecycle {
	return &OutboxRelayLifecycle{
		relayer:   relayer,
		interval:  time.Duration(cfg.RelayIntervalSeconds) * time.Second,
		batchSize: cfg.RelayBatchSize,
		done:      make(chan struct{}),
	}
}

func (l *OutboxRelayLifecycle) SetExclusive(e db.Exclusive) { l.exclusive = e }

func (l *OutboxRelayLifecycle) Name() string { return contracts.FeatureName + ".outbox-relay" }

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
	err := instrument.LinkedRootSpan(ctx, contracts.SpanRelayRun, nil, func(ctx context.Context) error {
		_, relayErr := l.relayer.RelayPending(ctx, l.batchSize)
		return relayErr
	})
	if err != nil {
		instrument.Log(ctx, observability.LogLevelError, "secrets outbox relay tick failed", observability.String("error", err.Error()))
	}
}
