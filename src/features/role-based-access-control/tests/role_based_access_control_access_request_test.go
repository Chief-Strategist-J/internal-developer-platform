package tests

import (
	"context"
	"testing"

	rbacContracts "internal-developer-platform/src/features/role-based-access-control/internal/contracts"
	rbacAdapters "internal-developer-platform/src/features/role-based-access-control/internal/infrastructure/adapters"
	rbacService "internal-developer-platform/src/features/role-based-access-control/internal/service"
)

func TestRoleBasedAccessControl_PlatformAdminNeedsTwoPeopleOnPostgres(t *testing.T) {
	ctx := context.Background()
	repo := rbacAdapters.NewPostgresRBACAdapter(openDatabase(t))
	svc := rbacService.NewRBACServiceWithDeps(rbacService.RBACServiceDeps{
		BindingRepo: repo, GrantRepo: repo, UnitOfWork: repo, RoleDefRepo: repo, CustomRoles: repo, AccessRequests: repo,
	})
	tenant := uniqueID("tenant-req")
	admins := []rbacContracts.RoleName{rbacContracts.RolePlatformAdmin}
	requester := rbacContracts.Subject{ID: uniqueID("usr-req"), TenantID: tenant, Roles: admins}
	approver := rbacContracts.Subject{ID: uniqueID("usr-appr"), TenantID: tenant, Roles: admins}

	direct := rbacContracts.UserBindingRecord{SubjectID: requester.ID, TenantID: tenant, RoleName: rbacContracts.RolePlatformAdmin}
	if err := svc.BindUserRole(ctx, direct); err == nil {
		t.Fatal("one person must not grant PlatformAdmin")
	}
	filed, err := svc.FileAccessRequest(ctx, requester, rbacContracts.FileAccessRequest{RoleName: rbacContracts.RolePlatformAdmin, Reason: "own the on-call rota"})
	if err != nil {
		t.Fatalf("file: %v", err)
	}
	if _, err := svc.DecideAccessRequest(ctx, requester, filed.ID, rbacContracts.RequestApproved, "", filed.Version); err == nil {
		t.Fatal("self-approval must fail")
	}
	if _, err := svc.DecideAccessRequest(ctx, approver, filed.ID, rbacContracts.RequestApproved, "", filed.Version); err != nil {
		t.Fatalf("approve: %v", err)
	}
	roles, err := svc.GetUserRoles(ctx, tenant, requester.ID)
	if err != nil || len(roles) != 1 || roles[0] != rbacContracts.RolePlatformAdmin {
		t.Fatalf("roles = %v, %v", roles, err)
	}
	if _, err := svc.DecideAccessRequest(ctx, approver, filed.ID, rbacContracts.RequestDeclined, "", filed.Version); err == nil {
		t.Fatal("a decided request is final")
	}
}
