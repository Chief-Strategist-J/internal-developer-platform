/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ROLLOUT STATE MACHINE (V.3 role 04, P0-05)

1. Purpose:
   - Governs legal state transitions for progressive rollout executions.
   - Enforces deterministic, idempotent FSM guarantees:
     INITIALIZING -> ROUTING_STEP | ABORTED
     ROUTING_STEP -> ANALYZING | PAUSED | PROMOTING | ABORTING
     ANALYZING    -> ROUTING_STEP | PROMOTING | PAUSED | ABORTING
     PAUSED       -> ANALYZING | ROUTING_STEP | PROMOTING | ABORTING
     PROMOTING    -> COMPLETED | ABORTING
     ABORTING     -> ABORTED
     COMPLETED / ABORTED are terminal.
2. Invariants:
   - Rejects any out-of-order or backward transitions with ErrIllegalTransition.
   - Zero inline comments below this header.
*/

package machines

import (
	"fmt"
	"internal-developer-platform/src/features/deployment-strategies/internal/contracts"
)

type StateMachineError struct {
	FromState contracts.RolloutStatus
	ToState   contracts.RolloutStatus
}

func (e *StateMachineError) Error() string {
	return fmt.Sprintf("illegal rollout state transition from %s to %s", e.FromState, e.ToState)
}

var rolloutTransitions = map[contracts.RolloutStatus][]contracts.RolloutStatus{
	contracts.RolloutStatusInitializing: {contracts.RolloutStatusRoutingStep, contracts.RolloutStatusAborted},
	contracts.RolloutStatusRoutingStep: {
		contracts.RolloutStatusAnalyzing,
		contracts.RolloutStatusPaused,
		contracts.RolloutStatusPromoting,
		contracts.RolloutStatusAborting,
	},
	contracts.RolloutStatusAnalyzing: {
		contracts.RolloutStatusRoutingStep,
		contracts.RolloutStatusPromoting,
		contracts.RolloutStatusPaused,
		contracts.RolloutStatusAborting,
	},
	contracts.RolloutStatusPaused: {
		contracts.RolloutStatusAnalyzing,
		contracts.RolloutStatusRoutingStep,
		contracts.RolloutStatusPromoting,
		contracts.RolloutStatusAborting,
	},
	contracts.RolloutStatusPromoting: {contracts.RolloutStatusCompleted, contracts.RolloutStatusAborting},
	contracts.RolloutStatusAborting:  {contracts.RolloutStatusAborted},
}

func CanTransition(from contracts.RolloutStatus, to contracts.RolloutStatus) bool {
	if from == to {
		return true
	}
	for _, allowed := range rolloutTransitions[from] {
		if allowed == to {
			return true
		}
	}
	return false
}

func ValidateTransition(from contracts.RolloutStatus, to contracts.RolloutStatus) error {
	if !CanTransition(from, to) {
		return &StateMachineError{FromState: from, ToState: to}
	}
	return nil
}
