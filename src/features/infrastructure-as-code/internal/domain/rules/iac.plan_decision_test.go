package rules

import (
	"testing"

	"internal-developer-platform/src/features/infrastructure-as-code/internal/contracts"
)

func TestPlanDecisionAndApplyRules(t *testing.T) {
	plan := contracts.TerraformPlan{Status: "GENERATED", RequestedBy: "alice", ApprovalRequired: true}
	if CheckPlanDecision(plan, "alice", true) == nil {
		t.Fatal("the requester approved their own plan")
	}
	if err := CheckPlanDecision(plan, "bob", true); err != nil {
		t.Fatalf("second person: %v", err)
	}
	if CheckPlanApplicable(plan) == nil {
		t.Fatal("applied without the required approval")
	}
	plan.Status = "REJECTED"
	if CheckPlanDecision(plan, "bob", true) == nil || CheckPlanApplicable(plan) == nil {
		t.Fatal("a rejected plan was approved or applied")
	}
}
