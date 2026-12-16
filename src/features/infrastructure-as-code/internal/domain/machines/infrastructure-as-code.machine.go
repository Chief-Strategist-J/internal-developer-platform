/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INFRASTRUCTURE AS CODE RUN LIFECYCLE MACHINE (V.3 role 08)

1. Purpose:
   - Explicit transition table of a run: REQUESTED, GENERATING, PLANNING, AWAITING_APPROVAL, APPROVED, APPLYING,
     VERIFYING and the terminal SUCCEEDED, PARTIAL, FAILED, BLOCKED, CANCELLED.
2. Invariants:
   - Apply is reachable only from APPROVED (IAC-07); an approved or waiting run can only return to REQUESTED for a fresh plan.
   - A run in APPLYING can never be cancelled; PARTIAL and FAILED never auto-retry (EC-C03).
   - Time arrives as an argument; zero IO, zero inline comments below this header.
*/

package machines

import (
	"fmt"
	"time"

	"internal-developer-platform/src/features/infrastructure-as-code/internal/contracts"
	sharederrors "internal-developer-platform/src/shared/errors"
)

var transitions = map[string][]string{
	contracts.StatusRequested:        {contracts.StatusGenerating, contracts.StatusCancelled, contracts.StatusFailed},
	contracts.StatusGenerating:       {contracts.StatusPlanning, contracts.StatusBlocked, contracts.StatusFailed, contracts.StatusCancelled},
	contracts.StatusPlanning:         {contracts.StatusAwaitingApproval, contracts.StatusBlocked, contracts.StatusFailed, contracts.StatusCancelled},
	contracts.StatusAwaitingApproval: {contracts.StatusApproved, contracts.StatusRequested, contracts.StatusCancelled, contracts.StatusFailed},
	contracts.StatusApproved:         {contracts.StatusApplying, contracts.StatusRequested, contracts.StatusCancelled},
	contracts.StatusApplying:         {contracts.StatusVerifying, contracts.StatusPartial, contracts.StatusFailed},
	contracts.StatusVerifying:        {contracts.StatusSucceeded, contracts.StatusFailed},
}

func CanTransition(from, to string) bool {
	for _, next := range transitions[from] {
		if next == to {
			return true
		}
	}
	return false
}

func IsTerminal(status string) bool {
	_, open := transitions[status]
	return !open
}

func HoldsStackLock(status string) bool {
	return !IsTerminal(status) && status != contracts.StatusRequested
}

func Cancellable(status string) bool {
	return CanTransition(status, contracts.StatusCancelled)
}

func Transition(run contracts.Run, to, reason string, now time.Time) (contracts.Run, error) {
	if !CanTransition(run.Status, to) {
		return run, sharederrors.NewConflictError(fmt.Sprintf("illegal run transition %s to %s", run.Status, to))
	}
	run.Transitions = append(append([]contracts.Transition{}, run.Transitions...), contracts.Transition{From: run.Status, To: to, Reason: reason, At: now})
	run.Status = to
	run.UpdatedAt = now
	return run, nil
}
