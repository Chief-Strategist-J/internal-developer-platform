/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL WEBHOOK INBOX LIFECYCLE (V.3 role 16, G-11, H-53)

 1. Role:
    - Periodically processes pending webhook_inbox rows under db.Exclusive and records asynchronous processing status.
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

type InboxProcessor interface {
	ProcessInbox(ctx context.Context, limit int) (int, error)
}

type WebhookInboxLifecycle struct {
	processor InboxProcessor
	interval  time.Duration
	batchSize int
	ready     atomic.Bool
	cancel    context.CancelFunc
	done      chan struct{}
	exclusive db.Exclusive
}

func NewWebhookInboxLifecycle(processor InboxProcessor, cfg contracts.Config) *WebhookInboxLifecycle {
	interval := time.Duration(max(1, cfg.RelayIntervalSeconds)) * time.Second
	batch := max(1, cfg.RelayBatchSize)
	return &WebhookInboxLifecycle{
		processor: processor, interval: interval, batchSize: batch, done: make(chan struct{}),
	}
}

func (l *WebhookInboxLifecycle) SetExclusive(e db.Exclusive) { l.exclusive = e }

func (l *WebhookInboxLifecycle) Name() string { return contracts.FeatureName + ".webhook-inbox" }

func (l *WebhookInboxLifecycle) Ready() bool { return l.ready.Load() }

func (l *WebhookInboxLifecycle) Start(ctx context.Context) error {
	child, cancel := context.WithCancel(ctx)
	l.cancel = cancel
	instrument.Launch(child, l.run)
	return nil
}

func (l *WebhookInboxLifecycle) Stop(ctx context.Context) error {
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

func (l *WebhookInboxLifecycle) run(ctx context.Context) {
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

func (l *WebhookInboxLifecycle) tick(ctx context.Context) {
	err := instrument.LinkedRootSpan(ctx, contracts.SpanInboxRun, nil, func(ctx context.Context) error {
		_, procErr := l.processor.ProcessInbox(ctx, l.batchSize)
		return procErr
	})
	if err != nil {
		instrument.Log(ctx, observability.LogLevelError, "source-control webhook inbox tick failed", observability.String("error", err.Error()))
	}
}
