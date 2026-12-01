/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR MACHINE (V.3 role 06)

 1. Role:
    - Enforces valid lifecycle transitions for deployment orchestration runs.
 2. Invariants:
    - Pure deterministic transition table; zero inline comments below this header.
*/
package machines

import (
	"fmt"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

var allowedTransitions = map[contracts.RunStatus][]contracts.RunStatus{
	contracts.RunStatusPending:       {contracts.RunStatusCheckingGates, contracts.RunStatusFailed},
	contracts.RunStatusCheckingGates: {contracts.RunStatusProvisioning, contracts.RunStatusBlocked, contracts.RunStatusFailed},
	contracts.RunStatusProvisioning:  {contracts.RunStatusDeploying, contracts.RunStatusFailed},
	contracts.RunStatusDeploying:     {contracts.RunStatusReady, contracts.RunStatusFailed},
}

func CanTransition(from contracts.RunStatus, to contracts.RunStatus) bool {
	nextStates, exists := allowedTransitions[from]
	if !exists {
		return false
	}
	for _, candidate := range nextStates {
		if candidate == to {
			return true
		}
	}
	return false
}

func Transition(run *contracts.DeploymentRun, to contracts.RunStatus) error {
	if !CanTransition(run.Status, to) {
		return sharedErrors.NewConflictError(fmt.Sprintf("invalid orchestration transition from %s to %s", run.Status, to))
	}
	run.Status = to
	return nil
}
