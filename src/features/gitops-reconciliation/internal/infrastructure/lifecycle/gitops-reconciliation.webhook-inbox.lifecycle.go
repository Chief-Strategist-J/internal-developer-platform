/*
ALGORITHM & ARCHITECTURE BLUEPRINT: GITOPS WEBHOOK INBOX WORKER LIFECYCLE (I-50)

 1. Role:
    - Periodically drains gitops_reconciliation.webhook_inbox under db.Exclusive and invokes ArgoCD refresh asynchronously.
 2. Invariants:
    - Started only via instrument.Launch; never starts goroutines in constructors (G-11).
    - Zero mid-function inline comments.
*/
package lifecycle

import (
	"context"
	"sync/atomic"
	"time"

	"internal-developer-platform/src/features/gitops-reconciliation/internal/contracts"
	"internal-developer-platform/src/features/gitops-reconciliation/internal/service"
	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
)

type GitOpsWebhookInboxLifecycle struct {
	svc       *service.GitOpsReconciliationService
	interval  time.Duration
	batchSize int
	ready     atomic.Bool
	cancel    context.CancelFunc
	done      chan struct{}
	exclusive db.Exclusive
}

func NewGitOpsWebhookInboxLifecycle(svc *service.GitOpsReconciliationService, interval time.Duration, batchSize int) *GitOpsWebhookInboxLifecycle {
	if interval <= 0 {
		interval = defaultGitOpsRelayInterval
	}
	if batchSize <= 0 {
		batchSize = defaultGitOpsRelayBatchSize
	}
	return &GitOpsWebhookInboxLifecycle{
		svc:       svc,
		interval:  interval,
		batchSize: batchSize,
		done:      make(chan struct{}),
	}
}

func (l *GitOpsWebhookInboxLifecycle) SetExclusive(e db.Exclusive) { l.exclusive = e }

func (l *GitOpsWebhookInboxLifecycle) Name() string {
	return "gitops.webhook-inbox"
}

func (l *GitOpsWebhookInboxLifecycle) Ready() bool {
	return l.ready.Load()
}

func (l *GitOpsWebhookInboxLifecycle) Start(ctx context.Context) error {
	child, cancel := context.WithCancel(ctx)
	l.cancel = cancel
	instrument.Launch(child, l.run)
	return nil
}

func (l *GitOpsWebhookInboxLifecycle) Stop(ctx context.Context) error {
	if l.cancel != nil {
		l.cancel()
	}
	select {
	case <-l.done:
	case <-ctx.Done():
	}
	return nil
}

func (l *GitOpsWebhookInboxLifecycle) run(ctx context.Context) {
	defer close(l.done)
	ticker := time.NewTicker(l.interval)
	defer ticker.Stop()
	l.ready.Store(true)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			l.exclusive.Run(ctx, l.processOnce)
		}
	}
}

func (l *GitOpsWebhookInboxLifecycle) processOnce(ctx context.Context) {
	if l.svc == nil {
		return
	}
	err := instrument.LinkedRootSpan(ctx, contracts.SpanWebhookInboxRun, nil, func(ctx context.Context) error {
		_, processErr := l.svc.ProcessPendingWebhooks(ctx, l.batchSize)
		return processErr
	})
	if err != nil {
		observability.GetLogger().Error(ctx, "gitops webhook inbox cycle failed",
			observability.String("error", err.Error()),
		)
	}
}
