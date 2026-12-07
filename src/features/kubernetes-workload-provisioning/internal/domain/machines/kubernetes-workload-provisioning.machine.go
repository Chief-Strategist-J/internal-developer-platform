// Package machines provides the deterministic state machine for Workload Lifecycles.
//
// Architectural Blueprint:
// - Step 08 Machine: Deterministic state machine managing workload state transitions.
// - Enforces valid transition paths across PENDING, ADMITTED, ACTIVE, READY, DEGRADED, ROLLED_BACK.
// - 100% comment-free function bodies.
package machines

import (
	"fmt"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	"internal-developer-platform/src/shared/errors"
)

type WorkloadEvent string

const (
	EventValidate             WorkloadEvent = "VALIDATE"
	EventAdmit                WorkloadEvent = "ADMIT"
	EventApply                WorkloadEvent = "APPLY"
	EventActivate             WorkloadEvent = "ACTIVATE"
	EventReplicasReady        WorkloadEvent = "REPLICAS_READY"
	EventDegrade              WorkloadEvent = "DEGRADE"
	EventReject               WorkloadEvent = "REJECT"
	EventDecommission         WorkloadEvent = "DECOMMISSION"
	EventCompleteDecommission WorkloadEvent = "COMPLETE_DECOMMISSION"
)

var workloadTransitions = map[contracts.WorkloadStatus]map[WorkloadEvent]contracts.WorkloadStatus{
	contracts.StatusSubmitted: {
		EventValidate: contracts.StatusValidated,
		EventReject:   contracts.StatusRejected,
	},
	contracts.StatusValidated: {
		EventAdmit:  contracts.StatusAdmitted,
		EventReject: contracts.StatusRejected,
	},
	contracts.StatusAdmitted: {
		EventApply:    contracts.StatusProvisioning,
		EventActivate: contracts.StatusActive,
		EventReject:   contracts.StatusRejected,
	},
	contracts.StatusProvisioning: {
		EventReplicasReady: contracts.StatusObservedReady,
		EventActivate:      contracts.StatusActive,
		EventDegrade:       contracts.StatusDegraded,
		EventReject:        contracts.StatusRejected,
	},
	contracts.StatusActive: {
		EventReplicasReady: contracts.StatusObservedReady,
		EventDegrade:       contracts.StatusDegraded,
		EventDecommission:  contracts.StatusDecommissioning,
		EventReject:        contracts.StatusRejected,
	},
	contracts.StatusObservedReady: {
		EventDegrade:      contracts.StatusDegraded,
		EventDecommission: contracts.StatusDecommissioning,
		EventReject:       contracts.StatusRejected,
	},
	contracts.StatusDegraded: {
		EventReplicasReady: contracts.StatusObservedReady,
		EventDecommission:  contracts.StatusDecommissioning,
		EventReject:        contracts.StatusRejected,
	},
	contracts.StatusDecommissioning: {
		EventCompleteDecommission: contracts.StatusDecommissioned,
		EventReject:               contracts.StatusDegraded,
	},
}

func TransitionWorkloadState(current contracts.WorkloadStatus, event WorkloadEvent) (contracts.WorkloadStatus, error) {
	if next, ok := workloadTransitions[current][event]; ok {
		return next, nil
	}
	return current, errors.NewConflictError(fmt.Sprintf("illegal workload transition from %s via %s", current, event))
}
