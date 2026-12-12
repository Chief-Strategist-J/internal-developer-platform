/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SECRETS MANAGEMENT RULES (V.3 role 07, P0-02)

 1. Role:
    - Pure decisions: may a secret be changed, may a subject read it, does a key belong to the tenant.
 2. Invariants:
    - Deny overrides: revoked beats any binding. No time, IO or randomness.
    - Zero inline comments below this header.
*/
package rules

import (
	"slices"
	"strconv"
	"strings"

	"internal-developer-platform/src/features/secrets-management/internal/contracts"
)

const (
	jitterHexDigits           = 8
	jitterSpan                = 1 << 32
	percentScale              = 100
	backoffGranularitySeconds = 1
)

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

func DecideTTL(requested int, role contracts.DatabaseRole, minimum int) (int, error) {
	if requested == 0 {
		return role.DefaultTTLSeconds, nil
	}
	if requested < minimum || requested > role.MaxTTLSeconds {
		return 0, contracts.ErrInvalid
	}
	return requested, nil
}

func CheckTargetHost(host string, allowed []string) error {
	found := slices.ContainsFunc(allowed, func(a string) bool { return strings.EqualFold(strings.TrimSpace(a), host) })
	if host == "" || !found {
		return contracts.ErrTargetRejected
	}
	return nil
}

func RenewedExpiry(lease contracts.Lease, now contracts.Instant, ttlSeconds int) (contracts.Instant, error) {
	if lease.State != contracts.LeaseActive || !now.Before(lease.ExpiresAt) {
		return lease.ExpiresAt, contracts.ErrLeaseNotActive
	}
	if ttlSeconds == 0 {
		ttlSeconds = lease.TTLSeconds
	}
	next := now.Add(contracts.Seconds(ttlSeconds))
	if next.After(lease.MaxExpiresAt) {
		next = lease.MaxExpiresAt
	}
	if !next.After(lease.ExpiresAt) {
		return lease.ExpiresAt, contracts.ErrLeaseAtMax
	}
	return next, nil
}

func RevokeBackoffCeiling(attempts int, cfg contracts.Config) int {
	delay := cfg.RevokeBackoffSeconds
	for i := 1; i < attempts && delay < cfg.MaxRevokeBackoffSeconds; i++ {
		delay *= 2
	}
	return min(delay, cfg.MaxRevokeBackoffSeconds)
}

func JitterUnit(id string) float64 {
	if len(id) < jitterHexDigits {
		return 1 - 1/float64(jitterSpan)
	}
	n, err := strconv.ParseUint(id[:jitterHexDigits], 16, 32)
	if err != nil {
		return 1 - 1/float64(jitterSpan)
	}
	return float64(n) / float64(jitterSpan)
}

func RevokeBackoffSeconds(attempts int, cfg contracts.Config, unit float64) int {
	ceiling := RevokeBackoffCeiling(attempts, cfg)
	floor := ceiling * (percentScale - cfg.RevokeJitterPercent) / percentScale
	return max(backoffGranularitySeconds, floor+int(unit*float64(ceiling-floor)))
}
