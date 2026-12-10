/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ALERT DISPATCH STATE MACHINE (I-43)

 1. Role:
    - Enforces deterministic DispatchStatus transitions for PagerDuty/Jira burn-rate notifications:
      PENDING -> DISPATCHED | PENDING_CONFIRMATION | FAILED_TERMINAL; PENDING_CONFIRMATION -> DISPATCHED | FAILED_TERMINAL;
      DISPATCHED -> RESOLVED.
 2. Invariants:
    - RESOLVED and FAILED_TERMINAL are terminal.
    - Pure domain logic: zero I/O, <= 30 non-blank lines, <= 5 params, zero inline comments.
*/
package machines

import (
	"fmt"

	"internal-developer-platform/src/features/slo-management/internal/contracts"
)

type DispatchEvent string

const (
	EventDispatchSucceeded DispatchEvent = "DISPATCH_SUCCEEDED"
	EventDispatchAmbiguous DispatchEvent = "DISPATCH_AMBIGUOUS"
	EventDispatchFailed    DispatchEvent = "DISPATCH_FAILED"
	EventDispatchResolved  DispatchEvent = "DISPATCH_RESOLVED"
)

type dispatchTransitionKey struct {
	from  contracts.DispatchStatus
	event DispatchEvent
}

var dispatchTransitionTable = map[dispatchTransitionKey]contracts.DispatchStatus{
	{contracts.DispatchStatusPending, EventDispatchSucceeded}:             contracts.DispatchStatusDispatched,
	{contracts.DispatchStatusPending, EventDispatchAmbiguous}:             contracts.DispatchStatusPendingConfirmation,
	{contracts.DispatchStatusPending, EventDispatchFailed}:                contracts.DispatchStatusFailedTerminal,
	{contracts.DispatchStatusPendingConfirmation, EventDispatchSucceeded}: contracts.DispatchStatusDispatched,
	{contracts.DispatchStatusPendingConfirmation, EventDispatchFailed}:    contracts.DispatchStatusFailedTerminal,
	{contracts.DispatchStatusDispatched, EventDispatchResolved}:           contracts.DispatchStatusResolved,
}

func TransitionAlertDispatch(
	current contracts.DispatchStatus,
	event DispatchEvent,
) (contracts.DispatchStatus, error) {
	if current == contracts.DispatchStatusResolved || current == contracts.DispatchStatusFailedTerminal {
		return current, contracts.NewDomainError(contracts.DomainErrConflict, "SLO-DISP-FSM-01", "dispatch record is in terminal state")
	}
	if next, ok := dispatchTransitionTable[dispatchTransitionKey{from: current, event: event}]; ok {
		return next, nil
	}
	return current, contracts.NewDomainError(
		contracts.DomainErrConflict,
		"SLO-DISP-FSM-02",
		fmt.Sprintf("illegal alert dispatch transition from %s via %s", current, event),
	)
}
