/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOY-WORKLOAD ROUTING RULES (V.3 role 07, O-51, H-24)

 1. Role:
    - Pure deterministic routing decision tables over process state and engine time only.
    - Declares the O-62 policy profile for deployment-orchestrator.deploy-workload.
 2. Invariants:
    - Zero IO, zero host clock calls, zero Temporal SDK imports, zero feature imports.
    - Every function <= 30 non-blank lines, <= 5 parameters; zero inline comments below header.
*/
package rules

import (
	"time"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/shared/kernel/orchestration"
)

const ProcessIDDeployWorkload = "deployment-orchestrator.deploy-workload"

type RoutingState struct {
	HasIdentityGate    bool
	HasPostDeploy      bool
	PreDeployBlocked   bool
	PivotReached       bool
	ProvisionSucceeded bool
	Cancelled          bool
	Environment        string
	Replicas           int
	Strategy           string
}

var identityGateTable = orchestration.RuleTable[RoutingState, bool]{
	Rows: []orchestration.RuleRow[RoutingState, bool]{
		{
			ID:       "identity-gate-enabled",
			Priority: 100,
			Match:    func(s RoutingState, _ time.Time) bool { return s.HasIdentityGate },
			Result:   true,
		},
		{
			ID:       "identity-gate-disabled",
			Priority: 10,
			Match:    func(s RoutingState, _ time.Time) bool { return !s.HasIdentityGate },
			Result:   false,
		},
	},
}

var postDeployTable = orchestration.RuleTable[RoutingState, bool]{
	Rows: []orchestration.RuleRow[RoutingState, bool]{
		{
			ID:       "postdeploy-when-provisioned",
			Priority: 100,
			Match:    func(s RoutingState, _ time.Time) bool { return s.HasPostDeploy && s.ProvisionSucceeded && !s.Cancelled },
			Result:   true,
		},
		{
			ID:       "postdeploy-skipped",
			Priority: 10,
			Match: func(s RoutingState, _ time.Time) bool {
				return !s.HasPostDeploy || !s.ProvisionSucceeded || s.Cancelled
			},
			Result: false,
		},
	},
}

var compensationTable = orchestration.RuleTable[RoutingState, bool]{
	Rows: []orchestration.RuleRow[RoutingState, bool]{
		{
			ID:       "compensate-pre-pivot-failure",
			Priority: 100,
			Match: func(s RoutingState, _ time.Time) bool {
				return !s.PivotReached && (s.Cancelled || !s.ProvisionSucceeded)
			},
			Result: true,
		},
		{
			ID:       "no-compensate-post-pivot",
			Priority: 10,
			Match:    func(s RoutingState, _ time.Time) bool { return s.PivotReached },
			Result:   false,
		},
	},
}

func EvaluateStartPrecondition(raw contracts.DeployRequest) (bool, string) {
	if _, err := NormalizeAndValidate(raw); err != nil {
		return false, err.Error()
	}
	return true, ""
}

func EvaluateIdentityGateBranch(state RoutingState, engineNow time.Time) bool {
	res, _, ok := identityGateTable.Evaluate(state, engineNow)
	return ok && res
}

func EvaluatePostDeployBranch(state RoutingState, engineNow time.Time) bool {
	res, _, ok := postDeployTable.Evaluate(state, engineNow)
	return ok && res
}

func EvaluateCompensationBranch(state RoutingState, engineNow time.Time) bool {
	res, _, ok := compensationTable.Evaluate(state, engineNow)
	return ok && res
}

func DeployWorkloadPolicyProfile() orchestration.PolicyProfile {
	return orchestration.PolicyProfile{
		Name:    "platform-default",
		Version: "v1",
		Policies: orchestration.FailurePolicy{
			Rules: map[orchestration.FailureClass]orchestration.PolicyAction{
				orchestration.ClassRejected:   orchestration.ActionCompensate,
				orchestration.ClassInvalid:    orchestration.ActionFail,
				orchestration.ClassCredential: orchestration.ActionPause,
				orchestration.ClassTransient:  orchestration.ActionRetry,
				orchestration.ClassThrottled:  orchestration.ActionWaitAndRetry,
				orchestration.ClassConflict:   orchestration.ActionRetry,
				orchestration.ClassUnknown:    orchestration.ActionResolve,
				orchestration.ClassNotFound:   orchestration.ActionEscalate,
				orchestration.ClassDeadline:   orchestration.ActionCompensate,
				orchestration.ClassLost:       orchestration.ActionRetry,
				orchestration.ClassCancelled:  orchestration.ActionCompensate,
			},
		},
	}
}
