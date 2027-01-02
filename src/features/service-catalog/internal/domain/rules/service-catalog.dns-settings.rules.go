package rules

import (
	"regexp"
	"slices"

	contracts "internal-developer-platform/src/features/service-catalog/internal/contracts"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

var signingRegionPattern = regexp.MustCompile(`^[a-z]{2}(-[a-z]+)+-[0-9]$`)

func ValidateDNSSettings(s contracts.DNSSettings) error {
	if s.RequestsPerSecond < 1 || s.ReconcileAfterSeconds < 1 || s.ReconcileBatchSize < 1 {
		return sharedErrors.NewValidationError("requestsPerSecond, reconcileAfterSeconds and reconcileBatchSize must be positive").At("requestsPerSecond", "reconcileAfterSeconds", "reconcileBatchSize")
	}
	if !signingRegionPattern.MatchString(s.Route53SigningRegion) {
		return sharedErrors.NewValidationError("route53SigningRegion must be an AWS region name").At("route53SigningRegion")
	}
	return nil
}

func RequireSettingsAdmin(roles []string) error {
	if !slices.Contains(roles, contracts.RolePlatformAdmin) {
		return sharedErrors.NewForbiddenError("a platform administrator is required")
	}
	return nil
}
