/*
ALGORITHM & ARCHITECTURE BLUEPRINT: APP ENVIRONMENT VARIABLES & CONFIG RULES (G-11, BL-03)

 1. Role:
    - Pure domain validation for app/environment IDs, VariableKey format, reserved prefix ban,
    write-only secret input mutual exclusion, If-Match version parsing, and merge-patch rules.
 2. Invariants:
    - Pure Go only; every function <= 28 lines; <= 5 parameters; zero inline comments below header.
*/
package rules

import (
	"regexp"
	"strconv"
	"strings"

	"internal-developer-platform/src/features/environment-management/internal/contracts"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

var (
	envAppIDRe  = regexp.MustCompile(`^app_[0-9a-f]{26}$`)
	envNameRe   = regexp.MustCompile(`^[a-z][a-z0-9-]{1,30}$`)
	envVarKeyRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,127}$`)
)

func ValidateAppAndEnvPath(appID, envName string) error {
	if !envAppIDRe.MatchString(strings.TrimSpace(appID)) {
		return sharedErrors.NewValidationError("appId must match ^app_[0-9a-f]{26}$")
	}
	if !envNameRe.MatchString(strings.TrimSpace(envName)) {
		return sharedErrors.NewValidationError("environment must match ^[a-z][a-z0-9-]{1,30}$")
	}
	return nil
}

func ParseEnvIfMatch(raw string) (int64, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0, sharedErrors.NewPreconditionRequiredError("If-Match header with current revision is required")
	}
	v, err := strconv.ParseInt(strings.Trim(strings.TrimPrefix(trimmed, "W/"), "\""), 10, 64)
	if err != nil || v < 0 {
		return 0, sharedErrors.NewPreconditionFailedError("If-Match must contain a valid non-negative integer ETag revision")
	}
	return v, nil
}

func ValidatePutVariables(req contracts.PutEnvVariablesRequest, p contracts.AppEnvParams) error {
	if p.MaxVariables > 0 && len(req.Variables) > p.MaxVariables {
		return sharedErrors.NewValidationError("variables count exceeds maximum allowed")
	}
	seen := make(map[string]bool, len(req.Variables))
	for _, v := range req.Variables {
		if err := ValidateSingleVarInput(v, p, seen); err != nil {
			return err
		}
		seen[v.Key] = true
	}
	return nil
}

func ValidateSingleVarInput(v contracts.EnvVariableInput, p contracts.AppEnvParams, seen map[string]bool) error {
	if !envVarKeyRe.MatchString(v.Key) {
		return sharedErrors.NewValidationError("variable key must match ^[A-Za-z_][A-Za-z0-9_]{0,127}$")
	}
	if p.ReservedKeyPrefix != "" && strings.HasPrefix(v.Key, p.ReservedKeyPrefix) {
		return sharedErrors.NewRuleViolationError("RESERVED_VAR_KEY", "variable keys starting with "+p.ReservedKeyPrefix+" are platform-reserved")
	}
	if seen[v.Key] {
		return sharedErrors.NewValidationError("duplicate variable key in request: " + v.Key)
	}
	if v.Value != "" && v.SecretRef != "" {
		return sharedErrors.NewValidationError("send either value or secretRef, never both")
	}
	if p.MaxVariableValueBytes > 0 && len(v.Value) > p.MaxVariableValueBytes {
		return sharedErrors.NewValidationError("variable value exceeds maximum length")
	}
	return nil
}

func ApplyEnvConfigPatch(cur contracts.EnvironmentConfig, req contracts.PatchEnvironmentConfigRequest, p contracts.AppEnvParams) (contracts.EnvironmentConfig, error) {
	if req.Runtime == nil && req.RequiresApproval == nil && req.AutoRollbackOnFailure == nil && req.FeatureFlags == nil {
		return cur, sharedErrors.NewValidationError("at least one config field must be provided")
	}
	next := cur
	if req.Runtime != nil {
		next.Runtime = req.Runtime
	}
	if req.RequiresApproval != nil {
		next.RequiresApproval = *req.RequiresApproval
	}
	if req.AutoRollbackOnFailure != nil {
		next.AutoRollbackOnFailure = *req.AutoRollbackOnFailure
	}
	if req.FeatureFlags != nil {
		if p.MaxFeatureFlags > 0 && len(req.FeatureFlags) > p.MaxFeatureFlags {
			return cur, sharedErrors.NewValidationError("featureFlags count exceeds maximum allowed")
		}
		next.FeatureFlags = req.FeatureFlags
	}
	return next, nil
}
