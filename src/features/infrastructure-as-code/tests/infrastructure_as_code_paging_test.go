package tests

import (
	"context"
	"fmt"
	"testing"
	"time"

	"internal-developer-platform/src/features/infrastructure-as-code/internal/contracts"
	"internal-developer-platform/src/features/infrastructure-as-code/internal/infrastructure/adapters"
)

func TestDriftFindingsArePagedInTheDatabase(t *testing.T) {
	repo, ctx := adapters.NewPostgresRepositoryAdapter(tfpOpenDB(t)), context.Background()
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	tenant := "page-" + suffix
	ids := []string{"drf_a" + suffix, "drf_b" + suffix, "drf_c" + suffix}
	for _, id := range ids {
		finding := contracts.DriftFinding{PublicID: id, TenantID: tenant, StackKey: "stack", Status: "OPEN", Version: 1, CreatedAt: time.Now().UTC()}
		if err := repo.SaveDrift(ctx, finding, nil); err != nil {
			t.Fatal(err)
		}
	}
	first, err := repo.ListDrift(ctx, tenant, "", contracts.PageAfter{Limit: 2})
	if err != nil || len(first) != 2 || first[0].PublicID != ids[0] || first[1].PublicID != ids[1] {
		t.Fatalf("first page %v err %v", first, err)
	}
	rest, err := repo.ListDrift(ctx, tenant, "", contracts.PageAfter{ID: ids[1], Limit: 2})
	if err != nil || len(rest) != 1 || rest[0].PublicID != ids[2] {
		t.Fatalf("next page %v err %v", rest, err)
	}
	all, err := repo.ListDrift(ctx, tenant, "stack", contracts.PageAfter{})
	if err != nil || len(all) != 3 {
		t.Fatalf("unpaged %v err %v", all, err)
	}
}
