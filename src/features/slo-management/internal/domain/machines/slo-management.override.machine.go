/*
ALGORITHM & ARCHITECTURE BLUEPRINT: BUDGET OVERRIDE LIFECYCLE FSM

 1. Role:
    - Enforces single-use VP/Director emergency override token transitions:
      ACTIVE -> CONSUMED | EXPIRED | REVOKED.
 2. Invariants:
    - CONSUMED, EXPIRED, and REVOKED are strictly terminal (single-use enforcement).
    - Pure domain logic: zero I/O, <= 30 non-blank lines, <= 5 params, zero inline comments.
*/
package machines

import (
	"fmt"

	"internal-developer-platform/src/features/slo-management/internal/contracts"
)

type OverrideEvent string

const (
	EventConsumeOverride OverrideEvent = "CONSUME"
	EventExpireOverride  OverrideEvent = "EXPIRE"
	EventRevokeOverride  OverrideEvent = "REVOKE"
)

type overrideTransitionKey struct {
	from  contracts.OverrideStatus
	event OverrideEvent
}

var overrideTransitionTable = map[overrideTransitionKey]contracts.OverrideStatus{
	{contracts.OverrideStatusActive, EventConsumeOverride}: contracts.OverrideStatusConsumed,
	{contracts.OverrideStatusActive, EventExpireOverride}:  contracts.OverrideStatusExpired,
	{contracts.OverrideStatusActive, EventRevokeOverride}:  contracts.OverrideStatusRevoked,
}

func TransitionOverrideStatus(
	current contracts.OverrideStatus,
	event OverrideEvent,
) (contracts.OverrideStatus, error) {
	if current != contracts.OverrideStatusActive {
		return current, contracts.NewDomainError(contracts.DomainErrConflict, "SLO-OVR-FSM-01", "override token is no longer ACTIVE")
	}
	if next, ok := overrideTransitionTable[overrideTransitionKey{from: current, event: event}]; ok {
		return next, nil
	}
	return current, contracts.NewDomainError(
		contracts.DomainErrConflict,
		"SLO-OVR-FSM-02",
		fmt.Sprintf("illegal override transition from %s via %s", current, event),
	)
}
