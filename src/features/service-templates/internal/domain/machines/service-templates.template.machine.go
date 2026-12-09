/*
ALGORITHM & ARCHITECTURE BLUEPRINT: TEMPLATE VERSION LIFECYCLE FSM

 1. Role:
    - Enforces TemplateVersionStatus state transitions per ADR-004 and business-logic.md §3 & §5.
    - Lifecycle: DRAFT -> ACTIVE -> DEPRECATED -> YANKED (with emergency ACTIVE -> YANKED).
 2. Invariants:
    - Transition DRAFT -> ACTIVE requires publishGatesPassed == true.
    - YANKED is terminal; yanked versions reject new instantiations and force fleet upgrades.
    - Pure deterministic domain logic with zero I/O or comments below package.
*/
package machines

import (
	"fmt"

	"internal-developer-platform/src/features/service-templates/internal/contracts"
)

type TemplateLifecycleEvent string

const (
	EventPublishTemplate   TemplateLifecycleEvent = "PUBLISH"
	EventDeprecateTemplate TemplateLifecycleEvent = "DEPRECATE"
	EventYankTemplate      TemplateLifecycleEvent = "YANK"
)

type templateTransitionKey struct {
	from  contracts.TemplateVersionStatus
	event TemplateLifecycleEvent
}

var templateTransitionTable = map[templateTransitionKey]contracts.TemplateVersionStatus{
	{contracts.TemplateStatusDraft, EventPublishTemplate}:        contracts.TemplateStatusActive,
	{contracts.TemplateStatusActive, EventDeprecateTemplate}:     contracts.TemplateStatusDeprecated,
	{contracts.TemplateStatusActive, EventYankTemplate}:          contracts.TemplateStatusYanked,
	{contracts.TemplateStatusDeprecated, EventYankTemplate}:      contracts.TemplateStatusYanked,
}

func TransitionTemplateVersion(
	current contracts.TemplateVersionStatus,
	event TemplateLifecycleEvent,
	publishGatesPassed bool,
) (contracts.TemplateVersionStatus, error) {
	if current == contracts.TemplateStatusYanked {
		return current, contracts.NewDomainError(contracts.DomainErrConflict, "ST-FSM-01", "yanked template version is terminal")
	}
	if event == EventPublishTemplate && !publishGatesPassed {
		return current, contracts.NewDomainError(contracts.DomainErrRuleViolated, "ST-FSM-02", "cannot publish template until all publishing gates pass")
	}
	if next, ok := templateTransitionTable[templateTransitionKey{from: current, event: event}]; ok {
		return next, nil
	}
	return current, contracts.NewDomainError(
		contracts.DomainErrConflict,
		"ST-FSM-03",
		fmt.Sprintf("illegal template lifecycle transition from %s via %s", current, event),
	)
}
