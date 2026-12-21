package rules

import (
	"testing"

	rbacContracts "internal-developer-platform/src/features/role-based-access-control/internal/contracts"
)

func TestCheckTokenGrant(t *testing.T) {
	caller := rbacContracts.Subject{ID: "dev-1", TenantID: "a", Roles: []rbacContracts.RoleName{rbacContracts.RoleDeveloper}}
	cases := map[string]struct {
		requested rbacContracts.Subject
		allowed   bool
	}{
		"same access":   {caller, true},
		"other tenant":  {rbacContracts.Subject{ID: "dev-1", TenantID: "b"}, false},
		"other subject": {rbacContracts.Subject{ID: "dev-2", TenantID: "a", Roles: []rbacContracts.RoleName{rbacContracts.RoleDeveloper}}, false},
		"stronger role": {rbacContracts.Subject{ID: "dev-1", TenantID: "a", Roles: []rbacContracts.RoleName{rbacContracts.RolePlatformAdmin}}, false},
		"extra grant":   {rbacContracts.Subject{ID: "dev-1", TenantID: "a", Permissions: []rbacContracts.Permission{{Resource: rbacContracts.ResourceAll, Action: rbacContracts.ActionAll}}}, false},
		"claims mfa":    {rbacContracts.Subject{ID: "dev-1", TenantID: "a", MFAVerified: true}, false},
	}
	for name, tc := range cases {
		if err := CheckTokenGrant(caller, tc.requested); (err == nil) != tc.allowed {
			t.Errorf("%s: allowed=%v, err=%v", name, tc.allowed, err)
		}
	}
}
