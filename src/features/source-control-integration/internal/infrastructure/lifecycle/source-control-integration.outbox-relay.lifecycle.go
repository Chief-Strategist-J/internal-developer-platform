/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL OUTBOX RELAY LIFECYCLE (V.3 role 16, G-11, L-04, D-03)

 1. Role:
    - Periodically publishes source_control_outbox rows under a distributed db.Exclusive advisory lock.
 2. Invariants:
    - Started only via instrument.Launch; constructors never spawn goroutines.
    - Each tick opens a fresh LinkedRootSpan and honors context cancellation. Zero inline comments below this header.
*/
package lifecycle

import (
	"context"
	"sync/atomic"
	"time"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
)

type OutboxRelayer interface {
	RelayPending(ctx context.Context, limit int) (int, error)
}

type OutboxRelayLifecycle struct {
	relayer   OutboxRelayer
	interval  time.Duration
	batchSize int
	ready     atomic.Bool
	cancel    context.CancelFunc
	done      chan struct{}
	exclusive db.Exclusive
}

func NewOutboxRelayLifecycle(relayer OutboxRelayer, cfg contracts.Config) *OutboxRelayLifecycle {
	interval := time.Duration(max(1, cfg.RelayIntervalSeconds)) * time.Second
	batch := max(1, cfg.RelayBatchSize)
	return &OutboxRelayLifecycle{
		relayer: relayer, interval: interval, batchSize: batch, done: make(chan struct{}),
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
		instrument.Log(ctx, observability.LogLevelError, "source-control outbox relay tick failed", observability.String("error", err.Error()))
	}
}
