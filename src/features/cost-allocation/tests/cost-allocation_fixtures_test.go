/*
ALGORITHM & ARCHITECTURE BLUEPRINT: COST ALLOCATION TEST FIXTURES (V.3 role 14)

1. Purpose:
   - Builders for a fully reconciling October 2026 allocation input; each test mutates a copy.
2. Invariants:
   - Pure builders; no mocks, no IO. Zero inline comments below this header.
*/

package tests

import (
	"internal-developer-platform/src/features/cost-allocation/internal/contracts"
)

func billingLines() []contracts.BillingLine {
	return []contracts.BillingLine{
		{ID: "l1", UsageMonth: "2026-10", InvoiceMonth: "2026-10", ProjectID: "p-shared", CostType: contracts.CostTypeNodeCompute, Namespace: "orders-prod", CostMinor: 10000, Currency: "USD"},
		{ID: "l2", UsageMonth: "2026-10", InvoiceMonth: "2026-10", ProjectID: "p-shared", CostType: contracts.CostTypeNodeCompute, Namespace: "pay-prod", CostMinor: 5000, Currency: "USD"},
		{ID: "l3", UsageMonth: "2026-10", InvoiceMonth: "2026-10", ProjectID: "p-shared", CostType: contracts.CostTypeIdle, CostMinor: 3000, Currency: "USD"},
		{ID: "l4", UsageMonth: "2026-10", InvoiceMonth: "2026-10", ProjectID: "p-shared", CostType: contracts.CostTypeSystemOverhead, CostMinor: 1000, Currency: "USD"},
		{ID: "l5", UsageMonth: "2026-10", InvoiceMonth: "2026-10", ProjectID: "p-orders", CostType: contracts.CostTypeDedicated, CostMinor: 7000, CreditsMinor: -700, Currency: "USD"},
	}
}

func compliantInput() contracts.AllocationInput {
	return contracts.AllocationInput{
		RunID:        "run-2026-10",
		InvoiceMonth: "2026-10",
		Source:       contracts.SourceKindExport,
		Lines:        billingLines(),
		Requests: []contracts.NamespaceRequests{
			{Namespace: "orders-prod", TenantID: "t-orders", ServiceID: "orders", CostCenter: "cc-orders", Weight: 3},
			{Namespace: "pay-prod", TenantID: "t-pay", ServiceID: "pay", CostCenter: "cc-pay", Weight: 1},
		},
		Projects:           []contracts.ProjectOwner{{ProjectID: "p-orders", TenantID: "t-orders", CostCenter: "cc-orders"}},
		RuleSets:           []contracts.RuleSet{{Version: "v1", EffectiveFrom: "2026-01", Basis: contracts.AllocationBasisRequests, IdleSpread: contracts.IdleSpreadByRequestShare}},
		Invoice:            contracts.InvoiceTotal{InvoiceMonth: "2026-10", NetMinor: 25300, Currency: "USD"},
		Catalog:            contracts.CatalogValues{Owners: []string{"t-orders", "t-pay"}, CostCenters: []string{"cc-orders", "cc-pay"}},
		PlatformCostCenter: "cc-platform",
	}
}

func hasViolation(violations []contracts.Violation, code string) bool {
	for _, violation := range violations {
		if violation.Code == code {
			return true
		}
	}
	return false
}

func sumKind(lines []contracts.StatementLine, kind contracts.LineKind) int64 {
	total := int64(0)
	for _, line := range lines {
		if line.Kind == kind {
			total += line.NetMinor
		}
	}
	return total
}
