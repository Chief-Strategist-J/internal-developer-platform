/*
ALGORITHM & ARCHITECTURE BLUEPRINT: COST ALLOCATION STATEMENT MACHINE (V.3 role 08, CA-01, CA-08, CA-11, CF-04)

1. Purpose:
   - Statement lifecycle as an explicit state machine; allowed transitions are data, not scattered conditions.
       DRAFT       -> RECONCILED | PROVISIONAL | BLOCKED
       PROVISIONAL -> RECONCILED | BLOCKED          (after the invoice is available and reconciles)
       BLOCKED     -> DRAFT                          (re-run after the cause is fixed)
       RECONCILED  -> PUBLISHED
       PUBLISHED   is terminal: a closed statement never changes after publication (CF-04)
2. Invariants:
   - Pure deterministic functions; zero IO, clocks or shared state.
   - Zero inline comments below this header.
*/

package machines

import (
	"errors"
	"fmt"

	"internal-developer-platform/src/features/cost-allocation/internal/contracts"
)

var ErrIllegalTransition = errors.New("illegal statement transition")

func mapToAllowedTransitions(from contracts.StatementState) []contracts.StatementState {
	switch from {
	case contracts.StatementStateDraft:
		return []contracts.StatementState{contracts.StatementStateReconciled, contracts.StatementStateProvisional, contracts.StatementStateBlocked}
	case contracts.StatementStateProvisional:
		return []contracts.StatementState{contracts.StatementStateReconciled, contracts.StatementStateBlocked}
	case contracts.StatementStateBlocked:
		return []contracts.StatementState{contracts.StatementStateDraft}
	case contracts.StatementStateReconciled:
		return []contracts.StatementState{contracts.StatementStatePublished}
	}
	return nil
}

func EvaluateTransition(from, to contracts.StatementState) error {
	for _, allowed := range mapToAllowedTransitions(from) {
		if allowed == to {
			return nil
		}
	}
	return fmt.Errorf("%w: %s -> %s", ErrIllegalTransition, from, to)
}

func CanPublish(state contracts.StatementState, violations []contracts.Violation) bool {
	if state != contracts.StatementStateReconciled {
		return false
	}
	for _, violation := range violations {
		if violation.Severity == contracts.ViolationSeverityBlockPublication {
			return false
		}
	}
	return true
}
