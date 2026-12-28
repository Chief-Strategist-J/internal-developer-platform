/*
ALGORITHM & ARCHITECTURE BLUEPRINT: PLATFORM AUDIT TRAIL EVENT CONSUMER LIFECYCLE (V.3 role 16, G-11, L-04)

 1. Role:
    - Subscribes the events handler to the injected broker source and unsubscribes on stop.
 2. Invariants:
    - A broker that is not reachable yet is retried; startup of the process is never blocked.
    - Zero inline comments below this header.
*/
package lifecycle

import (
	"context"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/platform-audit-trail/internal/contracts"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
)

type EventSource interface {
	Subscribe(ctx context.Context, handle func(context.Context, contracts.InboundEvent) error) (func(), error)
}

type EventConsumerLifecycle struct {
	source EventSource
	handle func(context.Context, contracts.InboundEvent) error
	ready  atomic.Bool
	cancel context.CancelFunc
	done   chan struct{}
}

func NewEventConsumerLifecycle(source EventSource, handle func(context.Context, contracts.InboundEvent) error) *EventConsumerLifecycle {
	return &EventConsumerLifecycle{source: source, handle: handle, done: make(chan struct{})}
}

func (l *EventConsumerLifecycle) Name() string { return contracts.FeatureName + ".event-consumer" }

func (l *EventConsumerLifecycle) Ready() bool { return l.ready.Load() }

func (l *EventConsumerLifecycle) Start(ctx context.Context) error {
	child, cancel := context.WithCancel(ctx)
	l.cancel = cancel
	instrument.Launch(child, l.run)
	return nil
}

func (l *EventConsumerLifecycle) Stop(ctx context.Context) error {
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

func (l *EventConsumerLifecycle) run(ctx context.Context) {
	defer close(l.done)
	for attempt := 1; ; attempt++ {
		stop, err := l.subscribe(ctx, attempt)
		if err == nil {
			l.ready.Store(true)
			<-ctx.Done()
			stop()
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(contracts.SubscribeRetryInterval):
		}
	}
}

func (l *EventConsumerLifecycle) subscribe(ctx context.Context, attempt int) (stop func(), err error) {
	err = instrument.LinkedRootSpan(ctx, contracts.SpanConsumerRun, nil, func(spanCtx context.Context) (subErr error) {
		stop, subErr = l.source.Subscribe(ctx, l.handle)
		if subErr = instrument.FromExternal(subErr); subErr != nil {
			instrument.Log(spanCtx, observability.LogLevelError, "audit event subscription failed", observability.String("error", subErr.Error()))
		}
		return subErr
	}, attribute.String(contracts.AttrFeature, contracts.FeatureName), attribute.String(contracts.AttrRole, contracts.RoleLifecycle), attribute.Int(contracts.AttrAttempt, attempt))
	return stop, err
}
