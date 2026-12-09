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
	Name        contracts.StepName
	RuleID      contracts.RuleID
	Compensable bool
}

func BuildExecutionSteps(mode contracts.RollbackMode, quarantinePod bool) []AbortStep {
	if mode == contracts.RollbackModePostPromotion {
		return []AbortStep{
			{Name: contracts.StepOpenSignedRevertPR, RuleID: contracts.RuleIDRB04, Compensable: false},
			{Name: contracts.StepFreezeServiceSHA, RuleID: contracts.RuleIDRB05, Compensable: true},
			{Name: contracts.StepVerifyArgoCDConverge, RuleID: contracts.RuleIDRB04, Compensable: false},
		}
	}
	steps := []AbortStep{
		{Name: contracts.StepSetCanaryWeightZero, RuleID: contracts.RuleIDRB01, Compensable: false},
		{Name: contracts.StepVerifyCanaryRPSZero, RuleID: contracts.RuleIDRB01, Compensable: false},
		{Name: contracts.StepVerifyStableCapacity, RuleID: contracts.RuleIDRB01, Compensable: false},
		{Name: contracts.StepCaptureForensics, RuleID: contracts.RuleIDRB10, Compensable: false},
	}
	if quarantinePod {
		steps = append(steps, AbortStep{Name: contracts.StepIsolateQuarantinePod, RuleID: contracts.RuleIDRB11, Compensable: false})
	}
	steps = append(steps,
		AbortStep{Name: contracts.StepDisableFeatureFlags, RuleID: contracts.RuleIDFlags, Compensable: false},
		AbortStep{Name: contracts.StepScaleDownCanary, RuleID: contracts.RuleIDRB01, Compensable: false},
		AbortStep{Name: contracts.StepOpenSignedRevertPR, RuleID: contracts.RuleIDRB04, Compensable: false},
		AbortStep{Name: contracts.StepFreezeServiceSHA, RuleID: contracts.RuleIDRB05, Compensable: true},
	)
	return steps
}
