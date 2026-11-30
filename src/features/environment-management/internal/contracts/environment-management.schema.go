/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ENVIRONMENT MANAGEMENT SCHEMA VALIDATION (V.3 role 04)

 1. Role:
    - Validates InitializeProjectCommand inputs for CREATE_NEW and ATTACH_EXISTING modes.
 2. Invariants:
    - Zero inline comments below this header.
*/
package contracts

import (
	"strings"

	"internal-developer-platform/src/shared/errors"
)

func ValidateInitializeProjectCommand(cmd InitializeProjectCommand) error {
	if strings.TrimSpace(cmd.TenantID) == "" {
		return errors.NewValidationError("tenantId is required")
	}
	if strings.TrimSpace(cmd.GCPProjectID) == "" {
		return errors.NewValidationError("gcpProjectId is required")
	}
	switch cmd.Mode {
	case OnboardingModeCreateNew:
		if strings.TrimSpace(cmd.ParentResource) == "" {
			return errors.NewValidationError("parentResource (folders/<id> or organizations/<id>) is required for CREATE_NEW")
		}
		if strings.TrimSpace(cmd.BillingAccountID) == "" {
			return errors.NewValidationError("billingAccountId is required for CREATE_NEW")
		}
	case OnboardingModeAttachExisting:
	default:
		return errors.NewValidationError("mode must be CREATE_NEW or ATTACH_EXISTING")
	}
	return nil
}
