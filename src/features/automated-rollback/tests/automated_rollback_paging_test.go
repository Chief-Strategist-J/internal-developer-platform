package tests

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"internal-developer-platform/src/features/automated-rollback/internal/contracts"
)

func TestRollbacksArePagedNewestFirstInTheDatabase(t *testing.T) {
	repo, tenant, ctx := newRepo(t), newTenant(), context.Background()
	start := time.Now().UTC().Truncate(time.Second)
	var ids []string
	for i := range 3 {
		id := uuid.NewString()
		event := contracts.RollbackEvent{ID: id, PublicID: "rbevt_" + strings.ReplaceAll(id, "-", ""), TenantID: tenant, ServiceName: "paging-" + id, RolloutID: id,
			AbortedSHA: "a", TargetSHA: "b", Mode: "CANARY_ABORT", Status: "ROLLED_BACK", Version: 1, CreatedAt: start.Add(time.Duration(i) * time.Second), UpdatedAt: start}
		freeze := contracts.ServiceFreeze{ID: uuid.NewString(), TenantID: tenant, ServiceName: event.ServiceName, BreakerState: contracts.BreakerClosed, RolledBackSHAs: []string{}, Version: 1, CreatedAt: start, UpdatedAt: start, WindowStartedAt: start}
		if err := repo.SaveRollbackAndFreeze(ctx, event, freeze, "paging.test.v1"); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, event.PublicID)
	}
	first, err := repo.PageRollbacks(ctx, tenant, "", 2)
	if err != nil || len(first) != 2 || first[0].PublicID != ids[2] || first[1].PublicID != ids[1] {
		t.Fatalf("first page %v err %v", first, err)
	}
	next, err := repo.PageRollbacks(ctx, tenant, first[1].PublicID, 2)
	if err != nil || len(next) != 1 || next[0].PublicID != ids[0] {
		t.Fatalf("next page %v err %v", next, err)
	}
}
