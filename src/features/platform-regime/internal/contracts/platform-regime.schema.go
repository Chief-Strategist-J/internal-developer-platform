/*
ALGORITHM & ARCHITECTURE BLUEPRINT: PLATFORM REGIME SCHEMA VALIDATOR

1. Closed Schema Ingress Gate:
  - Validates all fields against domain constraints before hitting services.
  - Enforces RFC-1123 formats, minimum floor retention >= 30, and positive RTO budgets.
  - Zero inline comments inside function bodies.
*/
package contracts

import (
	"regexp"
	"strings"

	"internal-developer-platform/src/shared/errors"
)

var (
	rxAlphanumericID = regexp.MustCompile(`^[a-zA-Z0-9_\-\.]{1,128}$`)
	rxRegionName     = regexp.MustCompile(`^[a-z0-9\-]{2,32}$`)
)

func ValidateCreateRegimePolicyCommand(cmd CreateRegimePolicyCommand) error {
	if err := validateRegimeCommandIdentity(cmd); err != nil {
		return err
	}
	if err := validateRegimeCommandRetentionAndResidency(cmd); err != nil {
		return err
	}
	if err := validateRegimeCommandKMSAndRecovery(cmd); err != nil {
		return err
	}
	return validateRegimeCommandTopology(cmd)
}

func validateRegimeCommandIdentity(cmd CreateRegimePolicyCommand) error {
	if strings.TrimSpace(cmd.TenantID) == "" || !rxAlphanumericID.MatchString(cmd.TenantID) {
		return errors.NewValidationError("tenantId must match alphanumeric identifier format")
	}
	if strings.TrimSpace(cmd.ExternalID) == "" || !rxAlphanumericID.MatchString(cmd.ExternalID) {
		return errors.NewValidationError("externalId must match alphanumeric identifier format").At("externalId")
	}
	if strings.TrimSpace(cmd.Jurisdiction) == "" {
		return errors.NewValidationError("jurisdiction must not be empty").At("jurisdiction")
	}
	return nil
}

func validateRegimeCommandRetentionAndResidency(cmd CreateRegimePolicyCommand) error {
	if cmd.AuditRetentionDays < 30 {
		return errors.NewValidationError("auditRetentionDays cannot be less than the platform floor of 30 days").At("auditRetentionDays")
	}
	if len(cmd.DataResidencyRegions) == 0 {
		return errors.NewValidationError("dataResidencyRegions must contain at least one approved region").At("dataResidencyRegions")
	}
	for _, reg := range cmd.DataResidencyRegions {
		if !rxRegionName.MatchString(reg) {
			return errors.NewValidationError("invalid region format in dataResidencyRegions").At("dataResidencyRegions")
		}
	}
	return nil
}

func validateRegimeCommandKMSAndRecovery(cmd CreateRegimePolicyCommand) error {
	switch cmd.KMSKeyCustodyMode {
	case KMSCustodyCMEK, KMSCustodyEKM, KMSCustodyDODKMS:
	default:
		return errors.NewValidationError("invalid kmsKeyCustodyMode; must be CMEK, EKM, or DOD_KMS").At("kmsKeyCustodyMode")
	}
	if cmd.RTOMinutesTier0 <= 0 || cmd.RTOMinutesTier1 <= 0 {
		return errors.NewValidationError("rtoMinutes must be strictly positive").At("rtoMinutesTier0", "rtoMinutesTier1")
	}
	if cmd.RPOMinutesTier0 < 0 || cmd.RPOMinutesTier1 < 0 {
		return errors.NewValidationError("rpoMinutes cannot be negative").At("rpoMinutesTier0", "rpoMinutesTier1")
	}
	return nil
}

func validateRegimeCommandTopology(cmd CreateRegimePolicyCommand) error {
	switch cmd.ClusterMode {
	case ClusterModeGKEStandard, ClusterModeGKEAutopilot:
	default:
		return errors.NewValidationError("invalid clusterMode; must be GKE_STANDARD or GKE_AUTOPILOT").At("clusterMode")
	}
	if cmd.PrimaryRegionCount < 1 {
		return errors.NewValidationError("primary and standby region count must be at least 1").At("primaryRegionCount")
	}
	if cmd.StandbyRegionCount < 1 {
		return errors.NewValidationError("primary and standby region count must be at least 1").At("standbyRegionCount")
	}
	switch cmd.TenantIsolationMode {
	case TenancyModeInternalOnly, TenancyModeSharedExternal:
	default:
		return errors.NewValidationError("invalid tenantIsolationMode; must be INTERNAL_ONLY or SHARED_EXTERNAL").At("tenantIsolationMode")
	}
	return nil
}
