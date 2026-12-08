/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ENVIRONMENT MANAGEMENT STATE MACHINES (V.3 role 08)

 1. Role:
    - Deterministic transition tables for OnboardingStatus, EnvironmentState, EphemeralPreview,
      CrossEnvFlow, and Promotion lifecycles.
 2. Invariants:
    - Pure functions, zero I/O, zero inline comments below this header, <= 30 lines per function.
*/
package machines

import (
	"fmt"

	"internal-developer-platform/src/features/environment-management/internal/contracts"
	"internal-developer-platform/src/shared/errors"
)

var envTransitions = map[contracts.EnvironmentState][]contracts.EnvironmentState{
	contracts.EnvironmentStateRequested:        {contracts.EnvironmentStatePendingApproval, contracts.EnvironmentStateAdopting, contracts.EnvironmentStateProvisioning},
	contracts.EnvironmentStatePendingApproval:  {contracts.EnvironmentStateAdopting, contracts.EnvironmentStateProvisioning, contracts.EnvironmentStateRetired},
	contracts.EnvironmentStateAdopting:         {contracts.EnvironmentStateAdoptionBlocked, contracts.EnvironmentStateProvisioning, contracts.EnvironmentStateFailedNeedsHuman},
	contracts.EnvironmentStateAdoptionBlocked:  {contracts.EnvironmentStateAdopting, contracts.EnvironmentStateRetiring},
	contracts.EnvironmentStateProvisioning:     {contracts.EnvironmentStateReady, contracts.EnvironmentStateFailedNeedsHuman},
	contracts.EnvironmentStateFailedNeedsHuman: {contracts.EnvironmentStateProvisioning, contracts.EnvironmentStateTearingDown, contracts.EnvironmentStateRetiring},
	contracts.EnvironmentStateReady:            {contracts.EnvironmentStateTearingDown, contracts.EnvironmentStateRetiring, contracts.EnvironmentStateRetired},
	contracts.EnvironmentStateTearingDown:      {contracts.EnvironmentStateRetired},
	contracts.EnvironmentStateRetiring:         {contracts.EnvironmentStateRetired},
}

var flowTransitions = map[contracts.FlowState][]contracts.FlowState{
	contracts.FlowStatePendingApproval: {contracts.FlowStateDryRunSoak, contracts.FlowStateActive, contracts.FlowStateRevoked},
	contracts.FlowStateDryRunSoak:      {contracts.FlowStateActive, contracts.FlowStateRevoked},
	contracts.FlowStateActive:          {contracts.FlowStateExpiringWarned, contracts.FlowStateExpired, contracts.FlowStateRevoked},
	contracts.FlowStateExpiringWarned:  {contracts.FlowStateExpired, contracts.FlowStateRevoked},
}

var promoTransitions = map[contracts.PromotionState][]contracts.PromotionState{
	contracts.PromotionStatePendingApproval: {contracts.PromotionStateApproved, contracts.PromotionStateRejected},
	contracts.PromotionStateApproved:        {contracts.PromotionStateRollingOut, contracts.PromotionStateCompleted, contracts.PromotionStateRejected},
	contracts.PromotionStateRollingOut:      {contracts.PromotionStateCompleted, contracts.PromotionStateRejected},
}

func TransitionOnboardingState(from, to contracts.OnboardingStatus) (contracts.OnboardingStatus, error) {
	switch from {
	case contracts.OnboardingStatusPending:
		if to == contracts.OnboardingStatusProvisioning || to == contracts.OnboardingStatusFailed {
			return to, nil
		}
	case contracts.OnboardingStatusProvisioning:
		if to == contracts.OnboardingStatusActive || to == contracts.OnboardingStatusFailed {
			return to, nil
		}
	case contracts.OnboardingStatusFailed:
		if to == contracts.OnboardingStatusProvisioning {
			return to, nil
		}
	}
	return "", errors.NewConflictError(fmt.Sprintf("invalid onboarding state transition: %s -> %s", from, to))
}

func TransitionEnvironmentState(from, to contracts.EnvironmentState) (contracts.EnvironmentState, error) {
	allowed := envTransitions[from]
	for _, next := range allowed {
		if next == to {
			return to, nil
		}
	}
	return "", errors.NewConflictError(fmt.Sprintf("invalid environment state transition: %s -> %s", from, to))
}

func TransitionFlowState(from, to contracts.FlowState) (contracts.FlowState, error) {
	allowed := flowTransitions[from]
	for _, next := range allowed {
		if next == to {
			return to, nil
		}
	}
	return "", errors.NewConflictError(fmt.Sprintf("invalid flow state transition: %s -> %s", from, to))
}

func TransitionPromotionState(from, to contracts.PromotionState) (contracts.PromotionState, error) {
	allowed := promoTransitions[from]
	for _, next := range allowed {
		if next == to {
			return to, nil
		}
	}
	return "", errors.NewConflictError(fmt.Sprintf("invalid promotion state transition: %s -> %s", from, to))
}
