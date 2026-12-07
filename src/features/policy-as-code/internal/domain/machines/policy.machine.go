/*
ALGORITHM & ARCHITECTURE BLUEPRINT: POLICY LIFECYCLE FINITE STATE MACHINE

1. Architecture Role:
  - Step 03 Domain Machine: Enforces the Policy-as-Code lifecycle state transitions (§5 in business-logic.md).
  - Validates staged ring promotion: DRAFT ──> CI_ONLY ──> AUDIT ──> WARN ──> DENY.
  - Enforces the invariant guard: Transition from WARN to DENY requires active violation count == 0.
  - Any active or staged policy may transition to ROLLED_BACK.
  - Adheres strictly to 06-writing-conditions.md (guard clauses first, parenthesized compound conditions).
  - Zero inline comments inside method bodies; pure deterministic domain logic.
*/
package machines

import (
	"fmt"

	"internal-developer-platform/src/features/policy-as-code/internal/contracts"
	"internal-developer-platform/src/shared/errors"
)

type PolicyLifecycleEvent string

const (
	EventPromoteToCIOnly PolicyLifecycleEvent = "PROMOTE_TO_CI_ONLY"
	EventPromoteToAudit  PolicyLifecycleEvent = "PROMOTE_TO_AUDIT"
	EventPromoteToWarn   PolicyLifecycleEvent = "PROMOTE_TO_WARN"
	EventPromoteToDeny   PolicyLifecycleEvent = "PROMOTE_TO_DENY"
	EventRollback        PolicyLifecycleEvent = "ROLLBACK"
	EventRetire          PolicyLifecycleEvent = "RETIRE"
	EventReopenDraft     PolicyLifecycleEvent = "REOPEN_DRAFT"
)

func TransitionPolicyLifecycle(
	currentState contracts.PolicyLifecycleState,
	event PolicyLifecycleEvent,
	activeViolations int,
) (contracts.PolicyLifecycleState, error) {
	if event == EventRollback {
		return transitionRollback(currentState)
	}
	if event == EventRetire {
		return transitionRetire(currentState)
	}
	return transitionLifecyclePromotion(currentState, event, activeViolations)
}

func transitionRollback(currentState contracts.PolicyLifecycleState) (contracts.PolicyLifecycleState, error) {
	if currentState == contracts.LifecycleRetired {
		return currentState, errors.NewConflictError("retired policies cannot be rolled back")
	}
	if currentState == contracts.LifecycleRolledBack {
		return currentState, errors.NewConflictError("policy is already rolled back")
	}
	return contracts.LifecycleRolledBack, nil
}

func transitionRetire(currentState contracts.PolicyLifecycleState) (contracts.PolicyLifecycleState, error) {
	if (currentState == contracts.LifecycleDeny) || (currentState == contracts.LifecycleRolledBack) {
		return contracts.LifecycleRetired, nil
	}
	return currentState, errors.NewConflictError(
		fmt.Sprintf("cannot retire policy in state %s; retirement requires DENY or ROLLED_BACK", currentState),
	)
}

func transitionLifecyclePromotion(currentState contracts.PolicyLifecycleState, event PolicyLifecycleEvent, activeViolations int) (contracts.PolicyLifecycleState, error) {
	if (currentState == contracts.LifecycleDeny) || (currentState == contracts.LifecycleRetired) {
		return currentState, errors.NewConflictError(fmt.Sprintf("no promotion events permitted from state %s", currentState))
	}
	if (currentState == contracts.LifecycleWarn) && (event == EventPromoteToDeny) {
		return transitionFromWarn(event, activeViolations)
	}
	if next, ok := singleStepPromotions[promotionKey{state: currentState, event: event}]; ok {
		return next, nil
	}
	return currentState, errors.NewValidationError(fmt.Sprintf("illegal policy lifecycle transition from %s via %s", currentState, event))
}

type promotionKey struct {
	state contracts.PolicyLifecycleState
	event PolicyLifecycleEvent
}

var singleStepPromotions = map[promotionKey]contracts.PolicyLifecycleState{
	{contracts.LifecycleDraft, EventPromoteToCIOnly}:  contracts.LifecycleCIOnly,
	{contracts.LifecycleCIOnly, EventPromoteToAudit}:  contracts.LifecycleAudit,
	{contracts.LifecycleAudit, EventPromoteToWarn}:    contracts.LifecycleWarn,
	{contracts.LifecycleRolledBack, EventReopenDraft}: contracts.LifecycleDraft,
}

func transitionFromWarn(_ PolicyLifecycleEvent, activeViolations int) (contracts.PolicyLifecycleState, error) {
	if activeViolations > 0 {
		return contracts.LifecycleWarn, errors.NewConflictError(
			fmt.Sprintf("cannot promote policy to DENY: %d active violations must reach 0 first", activeViolations),
		)
	}
	return contracts.LifecycleDeny, nil
}
