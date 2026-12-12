/*
ALGORITHM & ARCHITECTURE BLUEPRINT: LEASE MACHINE (V.3 role 08)

 1. Role:
    - issuing -> active -> revoking -> revoked | orphaned; an orphaned lease may be queued again; revoked is terminal.
 2. Invariants:
    - Mirrors trigger leases_guard_update.
    - Zero inline comments below this header.
*/
package machines

import (
	"slices"

	"internal-developer-platform/src/features/secrets-management/internal/contracts"
)

var leaseTransitions = map[string][]string{
	contracts.LeaseIssuing:  {contracts.LeaseActive, contracts.LeaseRevoking},
	contracts.LeaseActive:   {contracts.LeaseRevoking},
	contracts.LeaseRevoking: {contracts.LeaseRevoked, contracts.LeaseOrphaned},
	contracts.LeaseOrphaned: {contracts.LeaseRevoking},
}

func TransitionLease(from, to string) (string, error) {
	if !slices.Contains(leaseTransitions[from], to) {
		return from, contracts.ErrLeaseNotActive
	}
	return to, nil
}
