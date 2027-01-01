package tests

import (
	"context"
	"testing"

	rbacContracts "internal-developer-platform/src/features/role-based-access-control/internal/contracts"
	rbacAdapters "internal-developer-platform/src/features/role-based-access-control/internal/infrastructure/adapters"
	rbacService "internal-developer-platform/src/features/role-based-access-control/internal/service"
)

func TestRoleBasedAccessControl_CustomRoleLifecycleOnPostgres(t *testing.T) {
	ctx := context.Background()
	repo := rbacAdapters.NewPostgresRBACAdapter(openDatabase(t))
	svc := rbacService.NewRBACServiceWithDeps(rbacService.RBACServiceDeps{BindingRepo: repo, UnitOfWork: repo, RoleDefRepo: repo, CustomRoles: repo})
	owner := rbacContracts.Subject{ID: uniqueID("usr-owner"), TenantID: uniqueID("tenant-roles"), Roles: []rbacContracts.RoleName{rbacContracts.RoleDeveloper}}
	stranger := rbacContracts.Subject{ID: uniqueID("usr-other"), TenantID: uniqueID("tenant-other"), Roles: owner.Roles}
	read := rbacContracts.Permission{Resource: rbacContracts.ResourceServiceCatalog, Action: rbacContracts.ActionRead}
	input := rbacContracts.SaveRoleRequest{DisplayName: "Finance reviewer", Permissions: []rbacContracts.Permission{read}}

	role, err := svc.SaveRole(ctx, owner, "", 0, input)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	escalation := input
	escalation.Permissions = []rbacContracts.Permission{{Resource: rbacContracts.ResourceAuth, Action: rbacContracts.ActionWrite}}
	if _, err := svc.SaveRole(ctx, owner, role.Name, role.Version, escalation); err == nil {
		t.Fatal("granting a permission the actor lacks must fail")
	}
	if err := svc.DeleteRole(ctx, stranger, role.Name, role.Version); err == nil {
		t.Fatal("another tenant must not reach the role")
	}
	if _, err := svc.SaveRole(ctx, owner, rbacContracts.RoleViewer, 1, input); err == nil {
		t.Fatal("built-in roles must be fixed")
	}
	if _, err := svc.SaveRole(ctx, owner, role.Name, role.Version+1, input); err == nil {
		t.Fatal("a stale version must fail")
	}

	member := uniqueID("usr-member")
	binding := rbacContracts.UserBindingRecord{SubjectID: member, TenantID: owner.TenantID, RoleName: role.Name}
	if err := svc.BindUserRole(ctx, binding); err != nil {
		t.Fatalf("bind: %v", err)
	}
	perms, err := repo.BoundCustomPermissions(ctx, owner.TenantID, member)
	if err != nil || len(perms) != 1 || perms[0] != read {
		t.Fatalf("bound permissions = %v, %v", perms, err)
	}
	if err := svc.DeleteRole(ctx, owner, role.Name, role.Version); err == nil {
		t.Fatal("a role with holders must not be deleted")
	}
	if err := svc.UnbindUserRole(ctx, owner.TenantID, member, role.Name); err != nil {
		t.Fatalf("unbind: %v", err)
	}
	if err := svc.DeleteRole(ctx, owner, role.Name, role.Version); err != nil {
		t.Fatalf("delete: %v", err)
	}
}
