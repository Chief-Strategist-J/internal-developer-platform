/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SECRETS MANAGEMENT RULES (V.3 role 07, P0-02)

 1. Role:
    - Pure decisions: may a secret be changed, may a subject read it, does a key belong to the tenant.
 2. Invariants:
    - Deny overrides: revoked beats any binding. No time, IO or randomness.
    - Zero inline comments below this header.
*/
package rules

import "internal-developer-platform/src/features/secrets-management/internal/contracts"

func DecideChange(secret contracts.Secret) error {
	if secret.State != contracts.StateActive {
		return contracts.ErrRevoked
	}
	return nil
}

func DecideRead(secret contracts.Secret, bound bool) error {
	if err := DecideChange(secret); err != nil {
		return err
	}
	if !bound {
		return contracts.ErrNotBound
	}
	return nil
}

func CheckTenantKey(tenantID string, key contracts.TenantKey) error {
	if key.TenantID != tenantID {
		return contracts.ErrKeyBoundary
	}
	if key.State != contracts.StateActive {
		return contracts.ErrNoTenantKey
	}
	return nil
}
