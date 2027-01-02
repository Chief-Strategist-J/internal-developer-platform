/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY APPS VALIDATION RULES (G-11, BL-03)

 1. Role:
    - Validates appId, hostId, environment filters, metric time windows, stepSeconds, and alert status enums.
 2. Invariants:
    - Pure Go only; every function <= 28 lines; <= 5 parameters; zero inline comments below header.
*/
package rules

import (
	"regexp"
	"strings"
	"time"

	sharedErrors "internal-developer-platform/src/shared/errors"
)

var (
	obsAppIDRe  = regexp.MustCompile(`^app_[0-9a-f]{26}$`)
	obsHostIDRe = regexp.MustCompile(`^host_[0-9a-f]{26}$`)
	obsEnvRe    = regexp.MustCompile(`^[a-z][a-z0-9-]{1,30}$`)
)

func ValidateObsAppID(appID string) error {
	if !obsAppIDRe.MatchString(strings.TrimSpace(appID)) {
		return sharedErrors.NewValidationError("appId must match ^app_[0-9a-f]{26}$").At("appId")
	}
	return nil
}

func ValidateObsHostID(hostID string) error {
	if !obsHostIDRe.MatchString(strings.TrimSpace(hostID)) {
		return sharedErrors.NewValidationError("hostId must match ^host_[0-9a-f]{26}$").At("hostId")
	}
	return nil
}

func ValidateObsEnvOptional(env string) error {
	if strings.TrimSpace(env) != "" && !obsEnvRe.MatchString(strings.TrimSpace(env)) {
		return sharedErrors.NewValidationError("environment must match ^[a-z][a-z0-9-]{1,30}$").At("environment")
	}
	return nil
}

func ValidateMetricWindow(from, to time.Time, stepSeconds, maxStepSeconds int) error {
	if stepSeconds < 1 || (maxStepSeconds > 0 && stepSeconds > maxStepSeconds) {
		return sharedErrors.NewValidationError("stepSeconds is outside the allowed range").At("stepSeconds")
	}
	if !to.After(from) {
		return sharedErrors.NewValidationError("to must be strictly after from").AtQuery("to")
	}
	return nil
}

func ValidateAlertStatus(status string) error {
	switch strings.TrimSpace(status) {
	case "", "FIRING", "RESOLVED", "SILENCED":
		return nil
	default:
		return sharedErrors.NewValidationError("status must be FIRING, RESOLVED, or SILENCED").AtQuery("status")
	}
}
