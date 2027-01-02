package tests

import (
	"context"
	"slices"
	"testing"

	"github.com/google/uuid"

	rbacContracts "internal-developer-platform/src/features/role-based-access-control/internal/contracts"
	rbacAdapters "internal-developer-platform/src/features/role-based-access-control/internal/infrastructure/adapters"
	rbacService "internal-developer-platform/src/features/role-based-access-control/internal/service"
)

func TestRoleBasedAccessControl_PlatformAdminNeedsTwoPeopleOnPostgres(t *testing.T) {
	ctx := context.Background()
	repo := rbacAdapters.NewPostgresRBACAdapter(openDatabase(t))
	svc := rbacService.NewRBACServiceWithDeps(rbacService.RBACServiceDeps{
		BindingRepo: repo, GrantRepo: repo, UnitOfWork: repo, RoleDefRepo: repo, CustomRoles: repo, AccessRequests: repo,
		TokenVerifier: rbacAdapters.NewJWTTokenVerifierAdapter(uuid.NewString(), ""),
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

	// Bound roles apply to a token that does not carry them, and stop as soon as the binding is removed.
	token, err := svc.IssueToken(rbacContracts.Subject{ID: requester.ID, TenantID: tenant, Roles: []rbacContracts.RoleName{"none"}})
	if err != nil {
		t.Fatalf("token: %v", err)
	}
	holdsAdmin := func() bool {
		got, err := svc.AuthenticateToken(ctx, token)
		if err != nil {
			t.Fatalf("authenticate: %v", err)
		}
		return slices.Contains(got.Roles, rbacContracts.RolePlatformAdmin)
	}
	if !holdsAdmin() {
		t.Fatal("an approved binding must apply")
	}
	if err := repo.UnbindUserRole(ctx, tenant, requester.ID, rbacContracts.RolePlatformAdmin); err != nil || holdsAdmin() {
		t.Fatalf("a removed binding must not apply: %v", err)
	}
}
