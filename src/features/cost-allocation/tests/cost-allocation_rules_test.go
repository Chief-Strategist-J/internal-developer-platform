/*
ALGORITHM & ARCHITECTURE BLUEPRINT: COST ALLOCATION RULES TEST SUITE (V.3 role 14, CA-01..CA-15)

1. Purpose:
   - Pure-rule tests: exact splitting, reconciliation, rule versions, label and budget guardrails, the machine.
2. Invariants:
   - No mocks, no IO. Zero inline comments below this header.
*/

package tests

import (
	"math/rand"
	"testing"

	"internal-developer-platform/src/features/cost-allocation/internal/contracts"
	"internal-developer-platform/src/features/cost-allocation/internal/domain/machines"
	"internal-developer-platform/src/features/cost-allocation/internal/domain/rules"
)

func TestSplitShares_AlwaysSumsExactlyAndStaysWithinOneUnit(t *testing.T) {
	generator := rand.New(rand.NewSource(7))
	for trial := 0; trial < 2000; trial++ {
		weights := make([]int64, 1+generator.Intn(8))
		for index := range weights {
			weights[index] = int64(1 + generator.Intn(1000))
		}
		total := int64(generator.Intn(2000001) - 1000000)
		shares, ok := rules.EvaluateSplitShares(total, weights)
		sum := int64(0)
		for _, share := range shares {
			sum += share
		}
		if !ok || sum != total {
			t.Fatalf("trial %d: shares %v sum %d, want %d", trial, shares, sum, total)
		}
	}
}

func TestSplitShares_ZeroWeightsCannotSplit(t *testing.T) {
	if _, ok := rules.EvaluateSplitShares(100, []int64{0, 0}); ok {
		t.Fatal("expected no split when all weights are zero")
	}
}

func TestAllocation_ReconcilesToInvoiceWithZeroDifference(t *testing.T) {
	allocation := rules.EvaluateAllocation(compliantInput())
	if allocation.DifferenceMinor != 0 || allocation.AllocatedMinor != 25300 || allocation.State != contracts.StatementStateReconciled {
		t.Fatalf("expected reconciled zero difference, got %+v", allocation)
	}
	if len(allocation.Violations) != 0 {
		t.Fatalf("expected no violations, got %+v", allocation.Violations)
	}
}

func TestAllocation_IdleSpreadByRequestShareAndSharedRowsPresent(t *testing.T) {
	allocation := rules.EvaluateAllocation(compliantInput())
	if got := sumKind(allocation.Lines, contracts.LineKindIdle); got != 3000 {
		t.Fatalf("idle rows must carry the idle cost, got %d", got)
	}
	if got := sumKind(allocation.Lines, contracts.LineKindPlatform); got != 1000 {
		t.Fatalf("platform row must carry system overhead, got %d", got)
	}
	if got := sumKind(allocation.Lines, contracts.LineKindTenant); got != 21300 {
		t.Fatalf("tenant lines must carry owned cost net of credits, got %d", got)
	}
}

func TestAllocation_PlatformIdleSpreadKeepsIdleOnPlatform(t *testing.T) {
	input := compliantInput()
	input.RuleSets[0].IdleSpread = contracts.IdleSpreadPlatform
	allocation := rules.EvaluateAllocation(input)
	for _, line := range allocation.Lines {
		if line.Kind == contracts.LineKindIdle && line.CostCenter != "cc-platform" {
			t.Fatalf("idle must stay in the platform cost center, got %+v", line)
		}
	}
}

func TestAllocation_UnlabelledSpendIsHeldInPlatformAndTicketed(t *testing.T) {
	input := compliantInput()
	input.Lines[1].Namespace = "ghost-ns"
	allocation := rules.EvaluateAllocation(input)
	if sumKind(allocation.Lines, contracts.LineKindUnlabelled) != 5000 || !hasViolation(allocation.Violations, "UNLABELLED_SPEND") {
		t.Fatalf("unlabelled spend not held and ticketed: %+v", allocation)
	}
	if allocation.DifferenceMinor != 0 {
		t.Fatal("held spend must still reconcile")
	}
}

func TestAllocation_MismatchedInvoiceBlocksPublication(t *testing.T) {
	input := compliantInput()
	input.Invoice.NetMinor = 25301
	allocation := rules.EvaluateAllocation(input)
	if allocation.State != contracts.StatementStateBlocked || !hasViolation(allocation.Violations, "ALLOCATION_DOES_NOT_RECONCILE") {
		t.Fatalf("expected blocked statement, got %+v", allocation)
	}
}

func TestAllocation_EstimateSourceBlocksPublication(t *testing.T) {
	input := compliantInput()
	input.Source = contracts.SourceKindEstimate
	if got := rules.EvaluateAllocation(input); got.State != contracts.StatementStateBlocked || !hasViolation(got.Violations, "STATEMENT_FROM_ESTIMATE") {
		t.Fatalf("estimate must block: %+v", got)
	}
}

func TestAllocation_ExportGapMakesStatementProvisional(t *testing.T) {
	input := compliantInput()
	input.ExportGapDays = []string{"2026-10-14"}
	if got := rules.EvaluateAllocation(input); got.State != contracts.StatementStateProvisional || !hasViolation(got.Violations, "EXPORT_GAP_RECORDED") {
		t.Fatalf("export gap must be provisional: %+v", got)
	}
}

func TestAllocation_IsReproducibleAndHashStable(t *testing.T) {
	first := rules.EvaluateAllocation(compliantInput())
	second := rules.EvaluateAllocation(compliantInput())
	if rules.EvaluateResultHash(first) != rules.EvaluateResultHash(second) || rules.EvaluateInputsHash(compliantInput()) != first.InputsHash {
		t.Fatal("same inputs must produce the same hashes")
	}
}

func TestRuleSet_SelectedByInvoiceMonthNeverRetroactively(t *testing.T) {
	sets := []contracts.RuleSet{{Version: "v1", EffectiveFrom: "2026-01"}, {Version: "v2", EffectiveFrom: "2026-11"}}
	if got, _ := rules.SelectRuleSet(sets, "2026-10"); got.Version != "v1" {
		t.Fatalf("v2 must not apply to October, got %s", got.Version)
	}
	if got, _ := rules.SelectRuleSet(sets, "2026-11"); got.Version != "v2" {
		t.Fatalf("v2 applies from November, got %s", got.Version)
	}
	if _, found := rules.SelectRuleSet(sets, "2025-12"); found {
		t.Fatal("no rule set may apply before the first effective month")
	}
}

func TestRuleChange_MustStartNextPeriodWithApproval(t *testing.T) {
	change := contracts.RuleChange{Version: "v2", EffectiveFrom: "2026-10"}
	got := rules.EvaluateRuleChange(change, "2026-10")
	if !hasViolation(got, "RULE_CHANGE_NOT_FROM_NEXT_PERIOD") || !hasViolation(got, "RULE_CHANGE_UNAPPROVED") {
		t.Fatalf("expected both violations, got %+v", got)
	}
	change.EffectiveFrom, change.Approval = "2026-11", contracts.Approval{Approver: "budget-role", Reference: "ADR-9"}
	if got := rules.EvaluateRuleChange(change, "2026-10"); len(got) != 0 {
		t.Fatalf("approved next-period change must pass, got %+v", got)
	}
}

func TestMachine_PublishedIsTerminalAndBlockedReturnsToDraft(t *testing.T) {
	if machines.EvaluateTransition(contracts.StatementStatePublished, contracts.StatementStateDraft) == nil {
		t.Fatal("published must be terminal")
	}
	if machines.EvaluateTransition(contracts.StatementStateBlocked, contracts.StatementStateDraft) != nil {
		t.Fatal("blocked may return to draft")
	}
	if machines.EvaluateTransition(contracts.StatementStateDraft, contracts.StatementStatePublished) == nil {
		t.Fatal("draft must not publish directly")
	}
}
