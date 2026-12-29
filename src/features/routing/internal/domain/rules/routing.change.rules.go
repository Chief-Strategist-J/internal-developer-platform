/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Routing CHANGE MACHINE

  - Mirrors routing.network_change_transitions; approval is required where the configured environments say so.
*/
package rules

import (
	"slices"

	"internal-developer-platform/src/features/routing/internal/contracts"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

var transitions = map[string][]string{
	contracts.ChangeStateValidating:       {contracts.ChangeStateInvalid, contracts.ChangeStatePlanned},
	contracts.ChangeStatePlanned:          {contracts.ChangeStateAwaitingApproval, contracts.ChangeStateApproved},
	contracts.ChangeStateAwaitingApproval: {contracts.ChangeStateApproved, contracts.ChangeStateExpired},
	contracts.ChangeStateApproved:         {contracts.ChangeStateCommitting, contracts.ChangeStateExpired},
	contracts.ChangeStateCommitting: {
		contracts.ChangeStateAwaitingSync, contracts.ChangeStateFailed,
		contracts.ChangeStatePendingConfirmation,
	},
	contracts.ChangeStateAwaitingSync: {
		contracts.ChangeStateVerifying, contracts.ChangeStateFailed,
		contracts.ChangeStatePendingConfirmation,
	},
	contracts.ChangeStateVerifying: {
		contracts.ChangeStateSucceeded, contracts.ChangeStateFailed,
		contracts.ChangeStatePendingConfirmation,
	},
	contracts.ChangeStatePendingConfirmation: {contracts.ChangeStateAwaitingSync, contracts.ChangeStateFailed},
	contracts.ChangeStateSucceeded:           {contracts.ChangeStateRolledBack},
	contracts.ChangeStateFailed:              {contracts.ChangeStateRolledBack},
}

func Transition(change *contracts.NetworkChange, to string) error {
	if !slices.Contains(transitions[change.State], to) {
		return sharedErrors.NewConflictError("the change cannot move from " + change.State + " to " + to)
	}
	change.State = to
	return nil
}

func NeedsApproval(approvalEnvironments []string, environments ...string) bool {
	return slices.ContainsFunc(environments, func(env string) bool { return slices.Contains(approvalEnvironments, env) })
}

func Approve(change *contracts.NetworkChange, scope contracts.Scope, planHash string) error {
	if !scope.Platform {
		return sharedErrors.NewForbiddenError("only a PlatformAdmin can approve a network change")
	}
	if change.AuthorID == scope.ActorID {
		return sharedErrors.NewRuleViolationError(contracts.RuleApprover, "the approver must not be the author")
	}
	if err := checkPlan(change, planHash, contracts.ChangeStateAwaitingApproval); err != nil {
		return err
	}
	change.ApproverID = scope.ActorID
	return Transition(change, contracts.ChangeStateApproved)
}

func Apply(change *contracts.NetworkChange, planHash string) error {
	if err := checkPlan(change, planHash, contracts.ChangeStateApproved); err != nil {
		return err
	}
	return Transition(change, contracts.ChangeStateCommitting)
}

func checkPlan(change *contracts.NetworkChange, planHash, state string) error {
	if change.State != state {
		return sharedErrors.NewConflictError("the change is " + change.State + ", expected " + state)
	}
	if change.PlanHash != planHash {
		return sharedErrors.NewConflictError("the plan hash is stale")
	}
	return nil
}
