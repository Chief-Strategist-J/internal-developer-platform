/*
ALGORITHM & ARCHITECTURE BLUEPRINT: AUTOMATED ROLLBACK LIFECYCLE STATE MACHINE (V.3 role 08, DM-06)

1. Purpose:
   - Governs legal state transitions for RollbackEvent records across Tier 1-4 execution.
   - Total over all (from, to) state pairs; illegal moves return a typed Conflict error.
2. Invariants:
   - Zero IO, clock, or logging inside domain machine (DM-01).
   - Zero inline comments below this header.
*/

package machines

import (
	"fmt"

	"internal-developer-platform/src/features/automated-rollback/internal/contracts"
	sharederrors "internal-developer-platform/src/shared/errors"
)

var allowedTransitions = map[contracts.RollbackStatus][]contracts.RollbackStatus{
	contracts.RollbackStatusDetected: {
		contracts.RollbackStatusAborting,
		contracts.RollbackStatusPausedInconclusive,
		contracts.RollbackStatusFailed,
	},
	contracts.RollbackStatusPausedInconclusive: {
		contracts.RollbackStatusAborting,
		contracts.RollbackStatusDetected,
		contracts.RollbackStatusFailed,
	},
	contracts.RollbackStatusAborting: {
		contracts.RollbackStatusAborted,
		contracts.RollbackStatusFailed,
	},
	contracts.RollbackStatusAborted: {
		contracts.RollbackStatusRevertPROpened,
		contracts.RollbackStatusFailed,
	},
	contracts.RollbackStatusRevertPROpened: {
		contracts.RollbackStatusRolledBack,
		contracts.RollbackStatusFailed,
	},
}

func CanTransition(from, to contracts.RollbackStatus) bool {
	if from == to {
		return !from.IsTerminal()
	}
	for _, candidate := range allowedTransitions[from] {
		if candidate == to {
			return true
		}
	}
	return false
}

func Transition(from, to contracts.RollbackStatus) (contracts.RollbackStatus, error) {
	if !CanTransition(from, to) {
		return from, sharederrors.NewConflictError(fmt.Sprintf("illegal rollback state transition from %s to %s", from, to))
	}
	return to, nil
}
