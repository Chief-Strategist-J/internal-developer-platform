package servicecatalog

import (
	"strings"
	"time"

	"internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel"
)

const TimeLayout = time.RFC3339

type systemClock struct{}

func (systemClock) Now() time.Time { return time.Now().UTC() }

func DefaultClock() kernel.Clock { return systemClock{} }

func ValidateRegisterServiceInput(input RegisterServiceInput) error {
	if strings.TrimSpace(input.ID) == "" {
		return errors.NewValidationError("id is required")
	}
	if input.TenantID == "" {
		return errors.NewValidationError("tenantId is required")
	}
	if strings.TrimSpace(input.Name) == "" {
		return errors.NewValidationError("name is required").At("name")
	}
	if strings.TrimSpace(input.Owner) == "" {
		return errors.NewValidationError("owner is required").At("owner")
	}
	return nil
}
