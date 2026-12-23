/*
ALGORITHM & ARCHITECTURE BLUEPRINT: PLATFORM RETENTION SCHEDULER LIFECYCLE (DC-131)

 1. Role:
    - Periodically executes db.PruneExpiredRecords to reclaim expired operational rows
    while respecting active legal holds and persisting retention evidence.
 2. Invariants:
    - Constructors never spawn goroutines or tickers (G-11); started via Start(ctx).
    - Every function <= 30 lines; zero inline comments below header (C-01).
*/
package app

import (
	"context"
	"database/sql"
	"sync/atomic"
	"time"

	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/observability/instrument"
)

const (
	defaultRetentionInterval = 1 * time.Hour
	defaultRetentionBatch    = 500
)

type RetentionLifecycle struct {
	db       *sql.DB
	interval time.Duration
	ready    atomic.Bool
	cancel   context.CancelFunc
	done     chan struct{}
}

func NewRetentionLifecycle(conn *sql.DB, interval time.Duration) *RetentionLifecycle {
	if interval <= 0 {
		interval = defaultRetentionInterval
	}
	return &RetentionLifecycle{db: conn, interval: interval, done: make(chan struct{})}
}

func (l *RetentionLifecycle) Name() string { return "platform.retention-pruner" }

func (l *RetentionLifecycle) Ready() bool { return l.ready.Load() }

func (l *RetentionLifecycle) Start(ctx context.Context) error {
	child, cancel := context.WithCancel(ctx)
	l.cancel = cancel
	instrument.Launch(child, l.run)
	return nil
}

func (l *RetentionLifecycle) Stop(ctx context.Context) error {
	if l.cancel != nil {
		l.cancel()
	}
	select {
	case <-l.done:
	case <-ctx.Done():
	}
	return nil
}

func (l *RetentionLifecycle) run(ctx context.Context) {
	defer close(l.done)
	ticker := time.NewTicker(l.interval)
	defer ticker.Stop()
	l.runCycle(ctx)
	l.ready.Store(true)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			l.runCycle(ctx)
		}
	}
}

func (l *RetentionLifecycle) runCycle(ctx context.Context) {
	_ = instrument.Span(ctx, "platform.retention.prune_expired_records", func(iterCtx context.Context) error {
		_, err := db.PruneExpiredRecords(iterCtx, l.db, defaultRetentionBatch)
		return err
	})
}
