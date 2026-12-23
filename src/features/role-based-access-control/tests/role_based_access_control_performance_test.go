package tests

import (
	"testing"
	"time"

	rbacContracts "internal-developer-platform/src/features/role-based-access-control/internal/contracts"
	"internal-developer-platform/src/features/role-based-access-control/internal/domain/rules"
)

func BenchmarkRBAC_EvaluateAuthorization(b *testing.B) {
	now := time.Now()
	req := rbacContracts.EvaluationRequest{
		Subject: rbacContracts.Subject{
			ID:        "bench-user-1",
			TenantID:  "bench-tenant",
			Roles:     []rbacContracts.RoleName{rbacContracts.RoleDeveloper},
			ExpiresAt: now.Add(1 * time.Hour),
		},
		TargetTenantID: "bench-tenant",
		Resource:       rbacContracts.ResourceServiceCatalog,
		Action:         rbacContracts.ActionRead,
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		res := rules.EvaluateAuthorization(req, now)
		if !res.Granted {
			b.Fatal("expected authorization to be granted")
		}
	}
}

func BenchmarkRBAC_ValidateRoleHierarchyDAG(b *testing.B) {
	edges := map[string][]string{
		"platform-admin": {"operator"},
		"operator":       {"developer"},
		"developer":      {"viewer"},
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := rules.ValidateRoleHierarchyDAG(edges); err != nil {
			b.Fatalf("ValidateRoleHierarchyDAG failed: %v", err)
		}
	}
}
