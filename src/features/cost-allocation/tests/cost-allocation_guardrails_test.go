/*
ALGORITHM & ARCHITECTURE BLUEPRINT: COST ALLOCATION GUARDRAIL TEST SUITE (V.3 role 14, CA-05, CA-07, CA-09, CA-10, CA-12, CA-14, CA-15)

1. Purpose:
   - One negative and one positive test per guardrail that is not part of the allocation run itself.
2. Invariants:
   - No mocks, no IO. Zero inline comments below this header.
*/

package tests

import (
	"testing"

	"internal-developer-platform/src/features/cost-allocation/internal/contracts"
	"internal-developer-platform/src/features/cost-allocation/internal/domain/rules"
)

func compliantBudget() contracts.Budget {
	return contracts.Budget{ID: "b1", TenantID: "t-orders", Environment: contracts.EnvironmentProduction, Owner: "owner-1",
		ThresholdsBasis: []int64{5000, 9000}, NotificationChannel: "projects/p/topics/budget"}
}

func TestBudget_SpendCapOnProductionPages(t *testing.T) {
	budget := compliantBudget()
	budget.SpendCap = true
	if !hasViolation(rules.EvaluateBudgetPolicy(budget), "SPEND_CAP_ON_PRODUCTION") {
		t.Fatal("expected CA-09 violation")
	}
	budget.Environment = contracts.EnvironmentNonProd
	if got := rules.EvaluateBudgetPolicy(budget); len(got) != 0 {
		t.Fatalf("spend cap on nonprod is allowed, got %+v", got)
	}
}

func TestBudget_IncompleteAndUnapprovedOverrunTicketed(t *testing.T) {
	budget := compliantBudget()
	budget.NotificationChannel = ""
	budget.OverrunMinor = 500
	got := rules.EvaluateBudgetPolicy(budget)
	if !hasViolation(got, "BUDGET_INCOMPLETE") || !hasViolation(got, "OVERRUN_UNAPPROVED") {
		t.Fatalf("expected CA-10 and CA-15, got %+v", got)
	}
	budget.NotificationChannel = "topic"
	budget.OverrunApproval = contracts.Approval{Approver: "budget-role", Reference: "APR-1"}
	if got := rules.EvaluateBudgetPolicy(budget); len(got) != 0 {
		t.Fatalf("approved overrun must pass, got %+v", got)
	}
}

func TestExportDataset_LocationAndRetentionLock(t *testing.T) {
	got := rules.EvaluateExportDataset(contracts.ExportDataset{Location: "us"}, []string{"in-country"})
	if !hasViolation(got, "DATASET_LOCATION_NOT_ALLOWED") || !hasViolation(got, "DATASET_RETENTION_NOT_LOCKED") {
		t.Fatalf("expected both CA-12 violations, got %+v", got)
	}
	if got := rules.EvaluateExportDataset(contracts.ExportDataset{Location: "in-country", RetentionLocked: true}, []string{"in-country"}); len(got) != 0 {
		t.Fatalf("compliant dataset must pass, got %+v", got)
	}
}

func TestOptimiser_NeverDeletesDataBearingResources(t *testing.T) {
	deletion := contracts.OptimiserAction{Kind: contracts.OptimiserActionDelete, ResourceID: "disk-1", DataBearing: true}
	if !hasViolation(rules.EvaluateOptimiserAction(deletion), "OPTIMISER_DELETES_DATA_BEARING") {
		t.Fatal("expected CA-14 violation")
	}
	proposal := contracts.OptimiserAction{Kind: contracts.OptimiserActionOpenPullRequest, ResourceID: "disk-1", DataBearing: true}
	if got := rules.EvaluateOptimiserAction(proposal); len(got) != 0 {
		t.Fatalf("a pull request proposal is allowed, got %+v", got)
	}
}

func TestLabelLimitAndRequestsDeclared(t *testing.T) {
	if !hasViolation(rules.EvaluateLabelLimit(51, 50), "TOO_MANY_POD_LABELS") || len(rules.EvaluateLabelLimit(50, 50)) != 0 {
		t.Fatal("CA-05 boundary wrong")
	}
	requests := []contracts.NamespaceRequests{{Namespace: "a", TenantID: "t", Weight: 0}}
	if !hasViolation(rules.EvaluateRequestsDeclared(requests), "NAMESPACE_WITHOUT_REQUESTS") {
		t.Fatal("expected CA-07 violation")
	}
}
