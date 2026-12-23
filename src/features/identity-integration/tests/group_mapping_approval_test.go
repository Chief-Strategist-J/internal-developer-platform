package tests

import (
	"context"
	"testing"

	"internal-developer-platform/src/features/identity-integration/internal/contracts"
	"internal-developer-platform/src/features/identity-integration/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/identity-integration/internal/service"
)

func TestPostgresGroupMappingApprovalNeedsASecondPersonOnce(t *testing.T) {
	ctx := context.Background()
	repo := adapters.NewPostgresRepositoryAdapter(openIdentityTestDB(t))
	svc := service.NewIdentityService(repo, nil, nil, nil, contracts.ServiceConfig{})
	tenant := uniqueIdentityTenant("tenant-map")
	create := func(creator string) contracts.GroupRoleMapping {
		mp, err := svc.CreateGroupMapping(ctx, contracts.GroupRoleMapping{
			TenantID: tenant, GroupID: uniqueIdentityTenant("grp"), RoleName: "viewer", Scope: "tenant", CreatedBy: creator,
		})
		if err != nil {
			t.Fatalf("create: %v", err)
		}
		return mp
	}
	mp := create("alice")
	if _, err := svc.ApproveGroupMapping(ctx, tenant, mp.ID, "alice", 0); err == nil {
		t.Fatal("the creator approved their own mapping")
	}
	if _, err := svc.ApproveGroupMapping(ctx, tenant, create("").ID, "bob", 0); err == nil {
		t.Fatal("a mapping with no creator was approved")
	}
	if _, err := svc.ApproveGroupMapping(ctx, tenant, mp.ID, "bob", 0); err != nil {
		t.Fatalf("second person: %v", err)
	}
	if _, err := svc.ApproveGroupMapping(ctx, tenant, mp.ID, "carol", 0); err == nil {
		t.Fatal("an approved mapping was approved again")
	}
}
