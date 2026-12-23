package tests

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"internal-developer-platform/src/features/image-security/internal/contracts"
	"internal-developer-platform/src/features/image-security/internal/infrastructure/adapters"
)

func TestPostgresRescanReadsEveryTenantsInventory(t *testing.T) {
	ctx := context.Background()
	repo := adapters.NewPostgresRepositoryAdapter(openDatabase(t))
	run := time.Now().UnixNano()
	want := map[string]bool{fmt.Sprintf("inv-a-%d", run): true, fmt.Sprintf("inv-b-%d", run): true}
	for tenant := range want {
		if err := repo.UpsertRuntimeInventory(ctx, contracts.RuntimeDigestInventoryEntry{
			ID: "inv_" + tenant, TenantID: tenant, ClusterID: "idp-cluster", Namespace: "dev", WorkloadName: tenant,
			Slot: contracts.SlotPrimaryContainer, ImageDigest: "sha256:" + strings.Repeat("a", 64),
		}); err != nil {
			t.Fatalf("upsert: %v", err)
		}
	}
	entries, err := repo.ListAllRuntimeInventory(ctx)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	for _, e := range entries {
		delete(want, e.TenantID)
	}
	if len(want) != 0 {
		t.Fatalf("missing tenants: %v", want)
	}
}
