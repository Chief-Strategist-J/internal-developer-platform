package tests

import (
	"context"
	"testing"
	"time"

	"internal-developer-platform/src/features/gitops-reconciliation/internal/contracts"
	"internal-developer-platform/src/features/gitops-reconciliation/internal/infrastructure/adapters"
)

func TestReconciliationListPagesAndFilters(t *testing.T) {
	store := adapters.NewPostgresGitOpsRepositoryAdapter(openDatabase(t))
	ctx, tenant, service := context.Background(), unique("tenant"), unique("service")
	for _, app := range []string{"first", "second"} {
		now := time.Now().UTC()
		record := contracts.ReconciliationRecord{ID: unique("rec"), TenantID: tenant, ServiceID: service, AppName: app,
			SyncPhase: contracts.SyncPhase("Synced"), HealthStatus: contracts.HealthStatus("Healthy"), IdempotencyKey: unique("key"), Version: 1, CreatedAt: now, UpdatedAt: now}
		if err := store.Save(ctx, record); err != nil {
			t.Fatal(err)
		}
	}
	filter := contracts.FilterCriteria{TenantID: tenant, ServiceID: service, Limit: 1}
	first, err := store.List(ctx, filter)
	if err != nil || len(first) != 2 {
		t.Fatalf("first page: %d rows, %v", len(first), err)
	}
	filter.LastID = first[0].ID
	second, err := store.List(ctx, filter)
	if err != nil || len(second) != 1 || second[0].ID != first[1].ID {
		t.Fatalf("second page: %+v, %v", second, err)
	}
	filter.ServiceID, filter.LastID = unique("other"), ""
	if other, err := store.List(ctx, filter); err != nil || len(other) != 0 {
		t.Fatalf("filtered list: %d rows, %v", len(other), err)
	}
}
