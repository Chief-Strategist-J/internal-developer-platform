/*
ALGORITHM & ARCHITECTURE BLUEPRINT: PROJECT ONBOARDING STATE MACHINE (V.3 role 06)

 1. Role:
    - Pure deterministic transition table for tenant project onboarding lifecycle.
 2. Invariants:
    - ACTIVE is terminal; FAILED may retry via PROVISIONING.
    - Zero inline comments below this header.
*/
package machines

import (
	"fmt"

	"internal-developer-platform/src/features/environment-management/internal/contracts"
	"internal-developer-platform/src/shared/errors"
)

func TransitionOnboardingState(from, to contracts.OnboardingStatus) (contracts.OnboardingStatus, error) {
	switch from {
	case contracts.OnboardingStatusPending:
		if to == contracts.OnboardingStatusProvisioning || to == contracts.OnboardingStatusFailed {
			return to, nil
		}
	case contracts.OnboardingStatusProvisioning:
		if to == contracts.OnboardingStatusActive || to == contracts.OnboardingStatusFailed {
			return to, nil
		}
	case contracts.OnboardingStatusFailed:
		if to == contracts.OnboardingStatusProvisioning {
			return to, nil
		}
	}
	return "", errors.NewConflictError(fmt.Sprintf("invalid onboarding state transition: %s -> %s", from, to))
}
