/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ORCHESTRATION LEASE STORE WITHOUT DATABASE (FAIL CLOSED)

 1. Role:
    - LeaseStore answered when no database is configured; no lease is ever granted and no token ever validates.
 2. Invariants:
    - Steps guarded by a lease never run without the authoritative PostgresLeaseStore.
    - Zero inline comments below this header.
*/
package orchestration

import "time"

var _ LeaseStore = (*UnconfiguredLeaseStore)(nil)

type UnconfiguredLeaseStore struct{}

func NewUnconfiguredLeaseStore() *UnconfiguredLeaseStore {
	return &UnconfiguredLeaseStore{}
}

func (*UnconfiguredLeaseStore) AcquireLease(string, string, time.Duration) (int64, bool) {
	return 0, false
}

func (*UnconfiguredLeaseStore) ReleaseLease(string, string) {}

func (*UnconfiguredLeaseStore) ValidateToken(string, int64) bool {
	return false
}
