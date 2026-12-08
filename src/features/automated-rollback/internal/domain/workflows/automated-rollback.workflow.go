/*
ALGORITHM & ARCHITECTURE BLUEPRINT: AUTOMATED ROLLBACK SAGA WORKFLOW PLAN (V.3 role 09, DM-01)

1. Purpose:
   - Defines the pure, deterministic ordered step sequence for Tier 3 Abort Execution (RB-01)
     and Tier 4 Git Reconciliation (RB-04).
2. Invariants:
   - Traffic weight 0 and drain verification strictly precede canary scale-down (RB-01).
   - Zero inline comments below this header.
*/

package workflows

import "internal-developer-platform/src/features/automated-rollback/internal/contracts"

type AbortStep struct {
	Name        string
	RuleID      string
	Compensable bool
}

func BuildExecutionSteps(mode contracts.RollbackMode, quarantinePod bool) []AbortStep {
	if mode == contracts.RollbackModePostPromotion {
		return []AbortStep{
			{Name: "open_signed_revert_pr", RuleID: "RB-04", Compensable: false},
			{Name: "freeze_service_sha", RuleID: "RB-05", Compensable: true},
			{Name: "verify_argocd_convergence", RuleID: "RB-04", Compensable: false},
		}
	}
	steps := []AbortStep{
		{Name: "set_canary_weight_zero", RuleID: "RB-01", Compensable: false},
		{Name: "verify_canary_rps_zero", RuleID: "RB-01", Compensable: false},
		{Name: "verify_stable_capacity", RuleID: "RB-01", Compensable: false},
		{Name: "capture_forensics", RuleID: "RB-10", Compensable: false},
	}
	if quarantinePod {
		steps = append(steps, AbortStep{Name: "isolate_quarantined_pod", RuleID: "RB-11", Compensable: true})
	}
	steps = append(steps,
		AbortStep{Name: "scale_down_canary", RuleID: "RB-01", Compensable: false},
		AbortStep{Name: "open_signed_revert_pr", RuleID: "RB-04", Compensable: false},
		AbortStep{Name: "freeze_service_sha", RuleID: "RB-05", Compensable: true},
	)
	return steps
}
