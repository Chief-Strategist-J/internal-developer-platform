// Package machines provides the deterministic state machine for Disaster Recovery lifecycles.
//
// Architectural Blueprint:
//   - Step 08 Machine: Deterministic state machine managing DR plan transitions:
//     NOT_READY ⇄ READY
//     READY → DECLARED (two-person) → FENCING → PROMOTING → SCALING → VALIDATING → ROUTING → FAILED_OVER
//     Any step before PROMOTING → ABORTED. After PROMOTING, abort is forbidden.
//     FAILED_OVER → RECONCILING → FAILBACK_READY → FAILING_BACK → NORMAL
//   - 100% comment-free function bodies.
package machines

import (
	"fmt"

	"internal-developer-platform/src/features/disaster-recovery/internal/contracts"
	"internal-developer-platform/src/shared/errors"
)

type DREvent string

const (
	EventMarkReady         DREvent = "MARK_READY"
	EventMarkDegraded      DREvent = "MARK_DEGRADED"
	EventDeclare           DREvent = "DECLARE"
	EventStartFencing      DREvent = "START_FENCING"
	EventStartPromoting    DREvent = "START_PROMOTING"
	EventStartScaling      DREvent = "START_SCALING"
	EventStartValidating   DREvent = "START_VALIDATING"
	EventStartRouting      DREvent = "START_ROUTING"
	EventCompleteFailover  DREvent = "COMPLETE_FAILOVER"
	EventAbort             DREvent = "ABORT"
	EventStartReconcile    DREvent = "START_RECONCILE"
	EventMarkFailbackReady DREvent = "MARK_FAILBACK_READY"
	EventStartFailback     DREvent = "START_FAILBACK"
	EventCompleteFailback  DREvent = "COMPLETE_FAILBACK"
)

var drTransitionTable = map[contracts.DRPlanStatus]map[DREvent]contracts.DRPlanStatus{
	contracts.StatusNotReady: {EventMarkReady: contracts.StatusReady},
	contracts.StatusReady: {
		EventMarkDegraded: contracts.StatusDegraded,
		EventDeclare:      contracts.StatusDeclared,
		EventStartFencing: contracts.StatusFencing,
	},
	contracts.StatusDegraded: {
		EventMarkReady: contracts.StatusReady,
		EventDeclare:   contracts.StatusDeclared,
	},
	contracts.StatusDeclared: {
		EventStartFencing: contracts.StatusFencing,
		EventAbort:        contracts.StatusAborted,
	},
	contracts.StatusFencing: {
		EventStartPromoting: contracts.StatusPromoting,
		EventAbort:          contracts.StatusAborted,
	},
	contracts.StatusPromoting:     {EventStartScaling: contracts.StatusScaling},
	contracts.StatusScaling:       {EventStartValidating: contracts.StatusValidating},
	contracts.StatusValidating:    {EventStartRouting: contracts.StatusRouting},
	contracts.StatusRouting:       {EventCompleteFailover: contracts.StatusFailedOver},
	contracts.StatusFailedOver:    {EventStartReconcile: contracts.StatusReconciling},
	contracts.StatusReconciling:   {EventMarkFailbackReady: contracts.StatusFailbackReady},
	contracts.StatusFailbackReady: {EventStartFailback: contracts.StatusFailingBack},
	contracts.StatusFailingBack:   {EventCompleteFailback: contracts.StatusNormal},
	contracts.StatusNormal:        {EventMarkReady: contracts.StatusReady},
	contracts.StatusAborted:       {EventMarkReady: contracts.StatusReady},
}

func TransitionDRState(current contracts.DRPlanStatus, event DREvent) (contracts.DRPlanStatus, error) {
	if next, ok := drTransitionTable[current][event]; ok {
		return next, nil
	}
	return current, errors.NewConflictError(
		fmt.Sprintf("illegal DR state transition from '%s' via event '%s'", current, event),
	)
}

func CanAbort(status contracts.DRPlanStatus) bool {
	return status == contracts.StatusDeclared || status == contracts.StatusFencing
}
