/*
ALGORITHM & ARCHITECTURE BLUEPRINT: TEMPLATE UPGRADE PR STATE MACHINE

 1. Role:
    - Enforces UpgradePRStatus transitions across §5 and ADR-005:
    PENDING -> PR_OPEN | NEEDS_MANUAL_RESOLUTION -> CHECKS_PASSED | CHECKS_BLOCKED -> MERGED | OFF_PATH.
    - Guarantees conflicts never auto-resolve or force-push; checks must pass before merge.
 2. Invariants:
    - MERGED and OFF_PATH are terminal states for a given upgrade PR.
    - Pure deterministic logic with zero I/O or comments below package.
*/
package machines

import (
	"fmt"

	"internal-developer-platform/src/features/service-templates/internal/contracts"
)

type UpgradeEvent string

const (
	EventOpenCleanPR        UpgradeEvent = "OPEN_CLEAN_PR"
	EventOpenConflictPR     UpgradeEvent = "OPEN_CONFLICT_PR"
	EventResolveConflicts   UpgradeEvent = "RESOLVE_CONFLICTS"
	EventPassChecks         UpgradeEvent = "PASS_CHECKS"
	EventBlockChecks        UpgradeEvent = "BLOCK_CHECKS"
	EventMergeUpgradePR     UpgradeEvent = "MERGE"
	EventFlagServiceOffPath UpgradeEvent = "FLAG_OFF_PATH"
)

type upgradeTransitionKey struct {
	from  contracts.UpgradePRStatus
	event UpgradeEvent
}

var upgradeTransitionTable = map[upgradeTransitionKey]contracts.UpgradePRStatus{
	{contracts.UpgradeStatusPending, EventOpenCleanPR}:                      contracts.UpgradeStatusPROpen,
	{contracts.UpgradeStatusPending, EventOpenConflictPR}:                   contracts.UpgradeStatusNeedsManualResolution,
	{contracts.UpgradeStatusNeedsManualResolution, EventResolveConflicts}:   contracts.UpgradeStatusPROpen,
	{contracts.UpgradeStatusNeedsManualResolution, EventFlagServiceOffPath}: contracts.UpgradeStatusOffPath,
	{contracts.UpgradeStatusPROpen, EventPassChecks}:                        contracts.UpgradeStatusChecksPassed,
	{contracts.UpgradeStatusPROpen, EventBlockChecks}:                       contracts.UpgradeStatusChecksBlocked,
	{contracts.UpgradeStatusChecksBlocked, EventPassChecks}:                 contracts.UpgradeStatusChecksPassed,
	{contracts.UpgradeStatusChecksBlocked, EventFlagServiceOffPath}:         contracts.UpgradeStatusOffPath,
	{contracts.UpgradeStatusChecksPassed, EventMergeUpgradePR}:              contracts.UpgradeStatusMerged,
}

func TransitionUpgradeState(
	current contracts.UpgradePRStatus,
	event UpgradeEvent,
) (contracts.UpgradePRStatus, error) {
	if next, ok := upgradeTransitionTable[upgradeTransitionKey{from: current, event: event}]; ok {
		return next, nil
	}
	return current, contracts.NewDomainError(
		contracts.DomainErrConflict,
		"ST-UPG-FSM-01",
		fmt.Sprintf("illegal upgrade PR transition from %s via %s", current, event),
	)
}
