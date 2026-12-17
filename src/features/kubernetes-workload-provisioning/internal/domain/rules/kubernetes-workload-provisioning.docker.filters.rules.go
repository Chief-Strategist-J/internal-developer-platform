/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DOCKER HOST FILTER AND BOUND RULES (V.3 role 05)

 1. Role:
    - Validates enum query filters and numeric bounds of the Docker host API against the OpenAPI enums and the configured limits.
 2. Invariants:
    - Pure functions; limits are passed in from configuration. Zero inline comments below this header.
*/
package rules

import (
	"time"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
)

var (
	dockerContainerStates = map[string]bool{"CREATED": true, "RUNNING": true, "PAUSED": true, "RESTARTING": true, "EXITED": true, "DEAD": true, "REMOVING": true}
	dockerHostStatuses    = map[string]bool{contracts.DockerHostRegistered: true, contracts.DockerHostConnected: true, contracts.DockerHostUnreachable: true, contracts.DockerHostDisabled: true}
	dockerEventTypes      = map[string]bool{contracts.DockerEventTypeContainer: true, contracts.DockerEventTypeImage: true, contracts.DockerEventTypeNetwork: true, contracts.DockerEventTypeVolume: true, contracts.DockerEventTypeDaemon: true}
)

func DockerValidateContainerState(v string) error {
	if v != "" && !dockerContainerStates[v] {
		return dockerInvalid("state is not a valid container state")
	}
	return nil
}

func DockerValidateHostStatus(v string) error {
	if v != "" && !dockerHostStatuses[v] {
		return dockerInvalid("status is not a valid host status")
	}
	return nil
}

func DockerValidateEventType(v string) error {
	if v != "" && !dockerEventTypes[v] {
		return dockerInvalid("type is not a valid event type")
	}
	return nil
}

func DockerBoundedSeconds(requested *int, def, max int, field string) (int, error) {
	if requested == nil {
		return def, nil
	}
	if *requested < 0 || *requested > max {
		return 0, dockerInvalid("%s must be between 0 and %d", field, max)
	}
	return *requested, nil
}

func DockerEventWindow(since, until *time.Time, now time.Time) (time.Time, time.Time, error) {
	to := now
	if until != nil && until.Before(now) {
		to = *until
	}
	from := time.Unix(0, 0)
	if since != nil {
		from = *since
	}
	if from.After(to) {
		return from, to, dockerInvalid("since must not be after until")
	}
	return from, to, nil
}
