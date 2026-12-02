/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IDENTITY STATE MACHINES (V.3 role 05)

 1. Role:
    - Enforces valid lifecycle transitions for human users and sessions.
 2. Invariants:
    - Suspended users cannot directly re-activate without admin re-onboarding;
      revoked sessions are terminal (ID-06); zero inline comments below header.
*/
package machines

import (
	"internal-developer-platform/src/features/identity-integration/internal/contracts"
	"internal-developer-platform/src/shared/errors"
)

func TransitionUserState(from, to contracts.UserStatus) error {
	switch from {
	case contracts.UserStatusPendingApproval:
		if to == contracts.UserStatusActive || to == contracts.UserStatusSuspended {
			return nil
		}
	case contracts.UserStatusActive:
		if to == contracts.UserStatusSuspended || to == contracts.UserStatusActive {
			return nil
		}
	case contracts.UserStatusSuspended:
		if to == contracts.UserStatusSuspended {
			return nil
		}
	}
	return errors.NewConflictError("illegal identity user transition from " + string(from) + " to " + string(to))
}
