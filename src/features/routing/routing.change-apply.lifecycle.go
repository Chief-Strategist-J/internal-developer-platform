/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Routing CHANGE APPLY LIFECYCLE

  - Runs the apply workflow on an interval and each tick reads the stored runner lease.
*/
package routing

import (
	"context"
	"sync"
	"time"

	"internal-developer-platform/src/features/routing/internal/service"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/shared/ids"
)

const (
	lifecycleName = "routing_change-apply"
	ownerBytes    = 16
)

type changeApplyLifecycle struct {
	service  *service.RoutingService
	interval time.Duration
	enabled  bool
	owner    string
	cancel   context.CancelFunc
	done     sync.WaitGroup
}

func newChangeApplyLifecycle(svc *service.RoutingService, intervalSeconds int) *changeApplyLifecycle {
	return &changeApplyLifecycle{
		service: svc, interval: time.Duration(intervalSeconds) * time.Second,
		enabled: intervalSeconds > 0, owner: ids.Hex(ownerBytes),
	}
}

func (l *changeApplyLifecycle) Name() string { return lifecycleName }
func (l *changeApplyLifecycle) Ready() bool  { return true }

func (l *changeApplyLifecycle) Start(ctx context.Context) error {
	if !l.enabled {
		return nil
	}
	runCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	l.cancel = cancel
	l.done.Add(1)
	go l.run(runCtx)
	return nil
}

func (l *changeApplyLifecycle) run(ctx context.Context) {
	defer l.done.Done()
	ticker := time.NewTicker(l.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := l.service.Tick(ctx, l.owner); err != nil {
				observability.GetLogger().Error(ctx, "routing.change-apply.tick_failed", observability.String("error", err.Error()))
			}
		}
	}
}

func (l *changeApplyLifecycle) Stop(context.Context) error {
	if l.cancel != nil {
		l.cancel()
		l.done.Wait()
	}
	return nil
}
