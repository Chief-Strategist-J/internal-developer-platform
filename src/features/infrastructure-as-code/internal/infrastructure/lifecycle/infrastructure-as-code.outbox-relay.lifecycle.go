/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INFRASTRUCTURE AS CODE OUTBOX RELAY LIFECYCLE (V.3 role 16, Invariant G, G-09)

1. Purpose:
   - Polls unpublished outbox events and hands them to the PublisherPort through the service relay; started only by the composition root.
2. Invariants:
   - Never constructed without a real publisher: with none configured the module returns no relay, so nothing is ever marked published.
   - Zero goroutines or timers outside Start; zero inline comments below this header.
*/

package lifecycle

import (
	"context"
	"sync/atomic"
	"time"

	"internal-developer-platform/src/features/infrastructure-as-code/internal/contracts"
	"internal-developer-platform/src/features/infrastructure-as-code/internal/service"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
)

type OutboxRelayLifecycle struct {
	svc      *service.InfrastructureAsCodeService
	interval time.Duration
	timeout  time.Duration
	batch    int
	ready    atomic.Bool
	cancel   context.CancelFunc
	done     chan struct{}
}

func NewOutboxRelayLifecycle(svc *service.InfrastructureAsCodeService, interval, timeout time.Duration, batch int) *OutboxRelayLifecycle {
	return &OutboxRelayLifecycle{svc: svc, interval: interval, timeout: timeout, batch: batch, done: make(chan struct{})}
}

func (l *OutboxRelayLifecycle) Name() string {
	return "infrastructure-as-code.outbox-relay"
}

func (l *OutboxRelayLifecycle) Start(ctx context.Context) error {
	child, cancel := context.WithCancel(ctx)
	l.cancel = cancel
	instrument.Launch(child, l.run)
	return nil
}

func (l *OutboxRelayLifecycle) Stop(ctx context.Context) error {
	if l.cancel != nil {
		l.cancel()
	}
	select {
	case <-l.done:
	case <-ctx.Done():
	}
	return nil
}

func (l *OutboxRelayLifecycle) Ready() bool {
	return l.ready.Load()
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
			l.relayOnce(ctx)
		}
	}
}

func (l *OutboxRelayLifecycle) relayOnce(ctx context.Context) {
	tick, cancel := context.WithTimeout(ctx, l.timeout*time.Duration(l.batch))
	defer cancel()
	err := instrument.LinkedRootSpan(tick, contracts.SpanOutboxRelayRun, nil, func(ctx context.Context) error {
		_, err := l.svc.RelayOutbox(ctx, l.batch)
		return err
	})
	if err != nil {
		observability.GetLogger().Warn(tick, "infrastructure-as-code outbox relay failed", observability.String("error", err.Error()))
	}
}
