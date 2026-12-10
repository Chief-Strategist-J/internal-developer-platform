/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SLO DEFINITION LIFECYCLE FSM

 1. Role:
    - Enforces deterministic SLOStatus transitions: DRAFT -> ACTIVE <-> FROZEN -> RETIRED.
 2. Invariants:
    - RETIRED is terminal; FROZEN -> ACTIVE requires budget recovery above hysteresis.
    - Pure domain logic: zero I/O, <= 30 non-blank lines, <= 5 params, zero inline comments.
*/
package machines

import (
	"fmt"

	"internal-developer-platform/src/features/slo-management/internal/contracts"
)

type SLOLifecycleEvent string

const (
	EventActivateSLO SLOLifecycleEvent = "ACTIVATE"
	EventFreezeSLO   SLOLifecycleEvent = "FREEZE"
	EventUnfreezeSLO SLOLifecycleEvent = "UNFREEZE"
	EventRetireSLO   SLOLifecycleEvent = "RETIRE"
)

type sloTransitionKey struct {
	from  contracts.SLOStatus
	event SLOLifecycleEvent
}

var sloTransitionTable = map[sloTransitionKey]contracts.SLOStatus{
	{contracts.SLOStatusDraft, EventActivateSLO}:   contracts.SLOStatusActive,
	{contracts.SLOStatusDraft, EventRetireSLO}:     contracts.SLOStatusRetired,
	{contracts.SLOStatusActive, EventFreezeSLO}:    contracts.SLOStatusFrozen,
	{contracts.SLOStatusActive, EventRetireSLO}:    contracts.SLOStatusRetired,
	{contracts.SLOStatusFrozen, EventUnfreezeSLO}:  contracts.SLOStatusActive,
	{contracts.SLOStatusFrozen, EventRetireSLO}:    contracts.SLOStatusRetired,
}

func TransitionSLOStatus(
	current contracts.SLOStatus,
	event SLOLifecycleEvent,
) (contracts.SLOStatus, error) {
	if current == contracts.SLOStatusRetired {
		return current, contracts.NewDomainError(contracts.DomainErrConflict, "SLO-FSM-01", "retired SLO definition is terminal")
	}
	if next, ok := sloTransitionTable[sloTransitionKey{from: current, event: event}]; ok {
		return next, nil
	}
	return current, contracts.NewDomainError(
		contracts.DomainErrConflict,
		"SLO-FSM-02",
		fmt.Sprintf("illegal SLO lifecycle transition from %s via %s", current, event),
	)
}
