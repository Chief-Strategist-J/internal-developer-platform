/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SCAFFOLD INSTANTIATION STATE MACHINE

 1. Role:
    - Enforces ScaffoldRequestStatus transitions across §4.1..§4.6 of overview.md:
    PENDING -> VALIDATED -> RENDERED -> VERIFIED -> REPO_CREATED -> WORKLOAD_SUBMITTED -> SCAFFOLDED -> FIRST_DEPLOY_READY.
    - Supports ABORT before repo creation, idempotent RETRY_MATERIALIZE on CI wiring failure (E-06),
    and PENDING_ARCHIVE when Workload API rejects a created repo (E-05).
 2. Invariants:
    - Never transitions from ABORTED or FIRST_DEPLOY_READY.
    - Pure deterministic logic with zero I/O or comments below package.
*/
package machines

import (
	"fmt"

	"internal-developer-platform/src/features/service-templates/internal/contracts"
)

type ScaffoldEvent string

const (
	EventScaffoldValidate       ScaffoldEvent = "VALIDATE"
	EventScaffoldRender         ScaffoldEvent = "RENDER"
	EventScaffoldVerify         ScaffoldEvent = "VERIFY"
	EventScaffoldCreateRepo     ScaffoldEvent = "CREATE_REPO"
	EventScaffoldRetryMaterial  ScaffoldEvent = "RETRY_MATERIALIZE"
	EventScaffoldSubmitWorkload ScaffoldEvent = "SUBMIT_WORKLOAD"
	EventScaffoldMarkScaffolded ScaffoldEvent = "MARK_SCAFFOLDED"
	EventScaffoldObserveReady   ScaffoldEvent = "OBSERVE_READY"
	EventScaffoldWorkloadReject ScaffoldEvent = "WORKLOAD_REJECTED"
	EventScaffoldAbort          ScaffoldEvent = "ABORT"
)

type scaffoldTransitionKey struct {
	from  contracts.ScaffoldRequestStatus
	event ScaffoldEvent
}

var scaffoldTransitionTable = map[scaffoldTransitionKey]contracts.ScaffoldRequestStatus{
	{contracts.ScaffoldStatusPending, EventScaffoldValidate}:                 contracts.ScaffoldStatusValidated,
	{contracts.ScaffoldStatusValidated, EventScaffoldRender}:                 contracts.ScaffoldStatusRendered,
	{contracts.ScaffoldStatusRendered, EventScaffoldVerify}:                  contracts.ScaffoldStatusVerified,
	{contracts.ScaffoldStatusVerified, EventScaffoldCreateRepo}:              contracts.ScaffoldStatusRepoCreated,
	{contracts.ScaffoldStatusRepoCreated, EventScaffoldRetryMaterial}:        contracts.ScaffoldStatusRepoCreated,
	{contracts.ScaffoldStatusRepoCreated, EventScaffoldSubmitWorkload}:       contracts.ScaffoldStatusWorkloadSubmitted,
	{contracts.ScaffoldStatusRepoCreated, EventScaffoldWorkloadReject}:       contracts.ScaffoldStatusPendingArchive,
	{contracts.ScaffoldStatusWorkloadSubmitted, EventScaffoldMarkScaffolded}: contracts.ScaffoldStatusScaffolded,
	{contracts.ScaffoldStatusScaffolded, EventScaffoldObserveReady}:          contracts.ScaffoldStatusFirstDeployReady,
	{contracts.ScaffoldStatusWorkloadSubmitted, EventScaffoldWorkloadReject}: contracts.ScaffoldStatusPendingArchive,
	{contracts.ScaffoldStatusScaffolded, EventScaffoldWorkloadReject}:        contracts.ScaffoldStatusPendingArchive,
	{contracts.ScaffoldStatusPending, EventScaffoldAbort}:                    contracts.ScaffoldStatusAborted,
	{contracts.ScaffoldStatusValidated, EventScaffoldAbort}:                  contracts.ScaffoldStatusAborted,
	{contracts.ScaffoldStatusRendered, EventScaffoldAbort}:                   contracts.ScaffoldStatusAborted,
	{contracts.ScaffoldStatusVerified, EventScaffoldAbort}:                   contracts.ScaffoldStatusAborted,
}

func TransitionScaffoldState(
	current contracts.ScaffoldRequestStatus,
	event ScaffoldEvent,
) (contracts.ScaffoldRequestStatus, error) {
	if next, ok := scaffoldTransitionTable[scaffoldTransitionKey{from: current, event: event}]; ok {
		return next, nil
	}
	return current, contracts.NewDomainError(
		contracts.DomainErrConflict,
		"ST-INST-FSM-01",
		fmt.Sprintf("illegal scaffold transition from %s via %s", current, event),
	)
}
