/*
ALGORITHM & ARCHITECTURE BLUEPRINT: APPLICATION DEPLOYMENT APPROVAL RULES (V.3 role 01)

 1. Role:
    - Only a PlatformAdmin other than the requester decides a deployment that awaits approval.
 2. Invariants:
    - Pure; zero inline comments below this header.
*/
package rules

import (
	"strings"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func DecideAppDeployment(dep contracts.ApplicationDeployment, decision contracts.ApprovalDecision) (contracts.ApplicationDeployment, error) {
	if err := checkApprover(dep, decision); err != nil {
		return dep, err
	}
	if decision.Approve {
		dep.Status = contracts.DeploymentPending
		return dep, nil
	}
	reason := strings.TrimSpace(decision.Reason)
	if reason == "" || len(reason) > contracts.MaxApprovalReasonLen {
		return dep, sharedErrors.NewValidationError("reason is required and must not exceed the maximum length").At("reason")
	}
	failure := DeploymentFailureFor(contracts.FailureApprovalRejected, contracts.PhaseValidate, reason)
	dep.Status, dep.Failure = contracts.DeploymentRejected, &failure
	return dep, nil
}

func checkApprover(dep contracts.ApplicationDeployment, decision contracts.ApprovalDecision) error {
	if !decision.PlatformAdmin {
		return sharedErrors.NewForbiddenError("only a PlatformAdmin can decide a deployment approval")
	}
	if dep.RequestedBy == nil || dep.RequestedBy.ID == decision.ActorID {
		return sharedErrors.NewRuleViolationError(contracts.RuleSelfApproval, "the approver must not be the requester")
	}
	if dep.Status != contracts.DeploymentAwaitingApproval {
		return sharedErrors.NewConflictError("deployment is not awaiting approval")
	}
	return nil
}
