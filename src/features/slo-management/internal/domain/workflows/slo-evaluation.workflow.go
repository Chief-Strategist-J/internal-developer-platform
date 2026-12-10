/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SLO EVALUATION PURE WORKFLOW (TIERS 1-3, P0-01, P1-02, CASE 01)

 1. Role:
    - Orchestrates pure SLI/error-budget calculation, Case 01 low-volume guard, P0-01 multi-window
      burn-rate evaluation, and SLO freeze/recovery state transitions without any I/O.
    - Synthesizes deterministic alert dispatch idempotency key ({tenant_id}:{slo_public_id}:{window_bucket}:{severity}).
 2. Invariants:
    - Pure domain workflow: zero I/O, zero time.Now(), <= 30 non-blank lines, <= 5 params, zero inline comments.
*/
package workflows

import (
	"fmt"
	"time"

	"internal-developer-platform/src/features/slo-management/internal/contracts"
	"internal-developer-platform/src/features/slo-management/internal/domain/machines"
	"internal-developer-platform/src/features/slo-management/internal/domain/rules"
)

type EvaluationPlanInput struct {
	SLO          contracts.SLODefinition
	Sample       contracts.SLIMetricSample
	WindowBucket string
	PolicyConfig contracts.SLOPolicyConfig
	Now          time.Time
}

type EvaluationPlan struct {
	Evaluation           contracts.SLOEvaluation
	BurnDecision         rules.BurnDecision
	DispatchIdempKey     string
	ShouldFreeze         bool
	ShouldRecoverFreeze  bool
	NextSLOStatus        contracts.SLOStatus
	SLOStatusChanged     bool
}

func BuildDispatchIdempotencyKey(
	tenantID string,
	sloPublicID string,
	windowBucket string,
	severity contracts.BurnClassification,
) string {
	return fmt.Sprintf("%s:%s:%s:%s", tenantID, sloPublicID, windowBucket, severity)
}

func BuildEvaluationPlan(in EvaluationPlanInput) (EvaluationPlan, error) {
	calc, err := rules.CalculateErrorBudget(in.SLO, in.Sample, in.PolicyConfig)
	if err != nil {
		return EvaluationPlan{}, err
	}
	burn, err := rules.EvaluateBurnRate(in.Sample, calc.LowVolumeDeferred, in.PolicyConfig)
	if err != nil {
		return EvaluationPlan{}, err
	}
	eval := buildEvaluationRecord(in, calc, burn)
	plan := EvaluationPlan{Evaluation: eval, BurnDecision: burn, NextSLOStatus: in.SLO.Status}
	if burn.ShouldDispatch {
		plan.DispatchIdempKey = BuildDispatchIdempotencyKey(in.SLO.TenantID, in.SLO.PublicID, in.WindowBucket, burn.Classification)
	}
	return applyFreezeTransitions(in, calc, plan)
}

func buildEvaluationRecord(
	in EvaluationPlanInput,
	calc rules.BudgetCalculation,
	burn rules.BurnDecision,
) contracts.SLOEvaluation {
	return contracts.SLOEvaluation{
		TenantID: in.SLO.TenantID, SLOID: in.SLO.ID, ServiceName: in.SLO.ServiceName,
		TotalRequests: in.Sample.TotalRequests, ConsumedErrors: in.Sample.ConsumedErrors,
		AllowableErrors: calc.AllowableErrors, SLIPpm: calc.SLIPpm,
		RemainingBudgetPpm: calc.RemainingBudgetPpm, Long1hBurnMilli: in.Sample.Long1hBurnMilli,
		Short5mBurnMilli: in.Sample.Short5mBurnMilli, Long6hBurnMilli: in.Sample.Long6hBurnMilli,
		Short30mBurnMilli: in.Sample.Short30mBurnMilli, SlowLongBurnMilli: in.Sample.SlowLongBurnMilli,
		SlowShortBurnMilli: in.Sample.SlowShortBurnMilli, LowVolumeDeferred: calc.LowVolumeDeferred,
		BudgetState: calc.BudgetState, BurnClassification: burn.Classification,
		EvaluatedAt: in.Sample.EvaluatedAt, CreatedAt: in.Now,
	}
}

func applyFreezeTransitions(
	in EvaluationPlanInput,
	calc rules.BudgetCalculation,
	plan EvaluationPlan,
) (EvaluationPlan, error) {
	if calc.BudgetState == contracts.BudgetStateErrorBudgetDepleted && in.SLO.Status == contracts.SLOStatusActive {
		next, err := machines.TransitionSLOStatus(in.SLO.Status, machines.EventFreezeSLO)
		if err != nil {
			return EvaluationPlan{}, err
		}
		plan.ShouldFreeze, plan.NextSLOStatus, plan.SLOStatusChanged = true, next, true
		return plan, nil
	}
	if in.SLO.Status == contracts.SLOStatusFrozen && !calc.LowVolumeDeferred && calc.RemainingBudgetPpm > *in.PolicyConfig.AutoRecoveryHysteresisPpm {
		next, err := machines.TransitionSLOStatus(in.SLO.Status, machines.EventUnfreezeSLO)
		if err != nil {
			return EvaluationPlan{}, err
		}
		plan.ShouldRecoverFreeze, plan.NextSLOStatus, plan.SLOStatusChanged = true, next, true
	}
	return plan, nil
}
