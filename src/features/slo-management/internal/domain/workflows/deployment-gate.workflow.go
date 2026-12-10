/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT BUDGET GATE WORKFLOW (TIER 3, P1-02)

 1. Role:
    - Computes deployment gate decisions for CI/CD pipelines and deployment-orchestrator bridges.
    - Plans atomic single-use override consumption when Enforce is true and a valid override matches.
    - Returns DomainErrForbidden (HTTP 403) when Enforce is true and deployment is blocked.
 2. Invariants:
    - Pure domain workflow: zero I/O, zero time.Now(), <= 30 non-blank lines, <= 5 params, zero inline comments.
*/
package workflows

import (
	"time"

	"internal-developer-platform/src/features/slo-management/internal/contracts"
	"internal-developer-platform/src/features/slo-management/internal/domain/machines"
	"internal-developer-platform/src/features/slo-management/internal/domain/rules"
)

type GatePlanInput struct {
	SLO                contracts.SLODefinition
	RemainingBudgetPpm int64
	FreezeActive       bool
	Cmd                contracts.BudgetGateCheckCommand
	Override           *contracts.BudgetOverride
	Now                time.Time
}

type GatePlan struct {
	Decision        contracts.BudgetGateDecision
	ConsumeOverride bool
	UpdatedOverride contracts.BudgetOverride
}

func PlanDeploymentGate(in GatePlanInput) (GatePlan, error) {
	dec := rules.EvaluateBudgetGate(rules.BudgetGateInput{
		SLO: in.SLO, RemainingBudgetPpm: in.RemainingBudgetPpm,
		FreezeActive: in.FreezeActive, Cmd: in.Cmd, Override: in.Override, Now: in.Now,
	})
	if in.Cmd.Enforce && !dec.Allowed {
		return GatePlan{Decision: dec}, contracts.NewDomainError(contracts.DomainErrForbidden, "SLO-FREEZE-01", dec.Reason)
	}
	plan := GatePlan{Decision: dec}
	if in.Cmd.Enforce && dec.OverrideConsumed && in.Override != nil {
		nextStatus, err := machines.TransitionOverrideStatus(in.Override.Status, machines.EventConsumeOverride)
		if err != nil {
			return GatePlan{}, err
		}
		updated := *in.Override
		updated.Status = nextStatus
		updated.DeploymentID = in.Cmd.DeploymentID
		consumedAt := in.Now
		updated.ConsumedAt = &consumedAt
		plan.ConsumeOverride = true
		plan.UpdatedOverride = updated
	}
	return plan, nil
}
