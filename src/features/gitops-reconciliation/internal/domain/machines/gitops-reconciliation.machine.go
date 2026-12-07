package machines

import (
	"fmt"

	"internal-developer-platform/src/features/gitops-reconciliation/internal/contracts"
	"internal-developer-platform/src/shared/errors"
)

type TransitionEvent string

const (
	EventStartSync        TransitionEvent = "START_SYNC"
	EventCompleteSync     TransitionEvent = "COMPLETE_SYNC"
	EventFailSync         TransitionEvent = "FAIL_SYNC"
	EventDetectDrift      TransitionEvent = "DETECT_DRIFT"
	EventMarkDegraded     TransitionEvent = "MARK_DEGRADED"
	EventTriggerRollback  TransitionEvent = "TRIGGER_ROLLBACK"
	EventCompleteRollback TransitionEvent = "COMPLETE_ROLLBACK"
	EventFailRollback     TransitionEvent = "FAIL_ROLLBACK"
)

var syncTransitionTable = map[contracts.SyncPhase]map[TransitionEvent]contracts.SyncPhase{
	contracts.SyncPhasePending: {
		EventStartSync: contracts.SyncPhaseSyncing,
		EventFailSync:  contracts.SyncPhaseFailed,
	},
	contracts.SyncPhaseSyncing: {
		EventCompleteSync:    contracts.SyncPhaseSynced,
		EventFailSync:        contracts.SyncPhaseFailed,
		EventTriggerRollback: contracts.SyncPhaseRollingBack,
	},
	contracts.SyncPhaseSynced: {
		EventStartSync:       contracts.SyncPhaseSyncing,
		EventDetectDrift:     contracts.SyncPhaseDriftDetected,
		EventTriggerRollback: contracts.SyncPhaseRollingBack,
	},
	contracts.SyncPhaseDriftDetected: {
		EventStartSync:       contracts.SyncPhaseSyncing,
		EventFailSync:        contracts.SyncPhaseFailed,
		EventTriggerRollback: contracts.SyncPhaseRollingBack,
	},
	contracts.SyncPhaseRollingBack: {
		EventCompleteRollback: contracts.SyncPhaseSynced,
		EventFailRollback:     contracts.SyncPhaseFailed,
	},
	contracts.SyncPhaseFailed: {
		EventStartSync:       contracts.SyncPhaseSyncing,
		EventTriggerRollback: contracts.SyncPhaseRollingBack,
	},
}

func TransitionSyncState(current contracts.SyncPhase, event TransitionEvent) (contracts.SyncPhase, error) {
	if next, ok := syncTransitionTable[current][event]; ok {
		return next, nil
	}
	return current, errors.NewConflictError(fmt.Sprintf("illegal transition from %s via %s", current, event))
}
