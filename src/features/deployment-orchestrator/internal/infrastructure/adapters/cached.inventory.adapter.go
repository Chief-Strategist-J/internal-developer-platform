package adapters

import (
	"context"
	"log/slog"
	"time"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/snapshot"
)

const inventorySnapshotKey = "cluster-inventory"

type CachedInventoryAdapter struct {
	next   ports.WorkloadInventoryPort
	store  snapshot.Store
	maxAge time.Duration
}

func NewCachedInventoryAdapter(next ports.WorkloadInventoryPort, store snapshot.Store, maxAge time.Duration) *CachedInventoryAdapter {
	return &CachedInventoryAdapter{next: next, store: store, maxAge: maxAge}
}

func (a *CachedInventoryAdapter) ListWorkloads(ctx context.Context, tenantID string) (contracts.WorkloadInventory, error) {
	return instrument.ClientSpanResult(ctx, "cache.get cluster-inventory", func(ctx context.Context) (contracts.WorkloadInventory, error) {
		return a.listWorkloads(ctx, tenantID)
	})
}

func (a *CachedInventoryAdapter) listWorkloads(ctx context.Context, tenantID string) (contracts.WorkloadInventory, error) {
	inventory, at, err := snapshot.Cached(ctx, snapshot.Policy{Store: a.store, MaxAge: a.maxAge}, tenantID, inventorySnapshotKey, func(ctx context.Context) (contracts.WorkloadInventory, error) {
		return a.next.ListWorkloads(ctx, tenantID)
	})
	inventory.ScannedAt = at
	return inventory, err
}

// ClusterImages is never cached: it guards a deletion.
func (a *CachedInventoryAdapter) ClusterImages(ctx context.Context) ([]string, bool, error) {
	return a.next.ClusterImages(ctx)
}

func (a *CachedInventoryAdapter) Invalidate(ctx context.Context, tenantID string) {
	if a.store == nil {
		return
	}
	err := instrument.ClientSpan(ctx, "cache.expire cluster-inventory", func(ctx context.Context) error {
		return a.store.Expire(context.WithoutCancel(ctx), tenantID, inventorySnapshotKey)
	})
	if err != nil {
		slog.WarnContext(ctx, "cluster snapshot not expired", "error", err)
	}
}
