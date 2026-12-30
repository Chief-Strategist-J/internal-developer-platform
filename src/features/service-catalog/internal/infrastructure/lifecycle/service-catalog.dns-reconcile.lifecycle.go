package lifecycle

import (
	"context"
	"sync/atomic"
	"time"

	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
)

type RecordReconciler interface {
	ReconcileRecords(ctx context.Context) error
}

type DNSReconcileLifecycle struct {
	exclusive  db.Exclusive
	reconciler RecordReconciler
	interval   time.Duration
	ready      atomic.Bool
	cancel     context.CancelFunc
	done       chan struct{}
}

func NewDNSReconcileLifecycle(r RecordReconciler, interval time.Duration) *DNSReconcileLifecycle {
	return &DNSReconcileLifecycle{reconciler: r, interval: interval, done: make(chan struct{})}
}

func (l *DNSReconcileLifecycle) SetExclusive(e db.Exclusive) { l.exclusive = e }

func (l *DNSReconcileLifecycle) Name() string { return "service-catalog-dns-reconcile" }

func (l *DNSReconcileLifecycle) Ready() bool { return l.ready.Load() }

func (l *DNSReconcileLifecycle) Start(ctx context.Context) error {
	child, cancel := context.WithCancel(ctx)
	l.cancel = cancel
	instrument.Launch(child, l.run)
	return nil
}

func (l *DNSReconcileLifecycle) Stop(ctx context.Context) error {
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

func (l *DNSReconcileLifecycle) run(ctx context.Context) {
	defer close(l.done)
	tick := time.NewTicker(l.interval)
	defer tick.Stop()
	l.ready.Store(true)
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			l.exclusive.Run(ctx, l.once)
		}
	}
}

func (l *DNSReconcileLifecycle) once(ctx context.Context) {
	pass, cancel := context.WithTimeout(ctx, l.interval)
	defer cancel()
	err := instrument.LinkedRootSpan(pass, "lifecycle.service-catalog.dns_reconcile", nil, l.reconciler.ReconcileRecords)
	if err != nil {
		observability.GetLogger().Warn(pass, "dns reconcile pass failed", observability.String("error", err.Error()))
	}
}
