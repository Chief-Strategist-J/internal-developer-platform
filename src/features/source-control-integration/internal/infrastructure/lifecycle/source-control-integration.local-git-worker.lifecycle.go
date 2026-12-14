/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL LOCAL GIT WORKER LIFECYCLE (V.3 role 16, 5.G, G-11, OB-50)

 1. Role:
    - Periodically claims and executes queued local Git jobs via LocalGitJobRunner under db.Exclusive.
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

type LocalGitJobRunner interface {
	ProcessQueuedJobs(ctx context.Context, limit int) (int, error)
}

type LocalGitWorkerLifecycle struct {
	runner    LocalGitJobRunner
	interval  time.Duration
	batchSize int
	ready     atomic.Bool
	cancel    context.CancelFunc
	done      chan struct{}
	exclusive db.Exclusive
}

func NewLocalGitWorkerLifecycle(runner LocalGitJobRunner, cfg contracts.Config) *LocalGitWorkerLifecycle {
	interval := time.Duration(max(1, cfg.LocalGitPollIntervalSeconds)) * time.Second
	batch := max(1, cfg.LocalGitPollBatchSize)
	return &LocalGitWorkerLifecycle{
		runner: runner, interval: interval, batchSize: batch, done: make(chan struct{}),
	}
}

func (l *LocalGitWorkerLifecycle) SetExclusive(e db.Exclusive) { l.exclusive = e }

func (l *LocalGitWorkerLifecycle) Name() string { return contracts.FeatureName + ".local-git-worker" }

func (l *LocalGitWorkerLifecycle) Ready() bool { return l.ready.Load() }

func (l *LocalGitWorkerLifecycle) Start(ctx context.Context) error {
	child, cancel := context.WithCancel(ctx)
	l.cancel = cancel
	instrument.Launch(child, l.run)
	return nil
}

func (l *LocalGitWorkerLifecycle) Stop(ctx context.Context) error {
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

func (l *LocalGitWorkerLifecycle) run(ctx context.Context) {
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

func (l *LocalGitWorkerLifecycle) tick(ctx context.Context) {
	err := instrument.LinkedRootSpan(ctx, contracts.SpanLocalGitWorker, nil, func(ctx context.Context) error {
		_, runErr := l.runner.ProcessQueuedJobs(ctx, l.batchSize)
		return runErr
	})
	if err != nil {
		instrument.Log(ctx, observability.LogLevelError, "source-control local git worker tick failed", observability.String("error", err.Error()))
	}
}
