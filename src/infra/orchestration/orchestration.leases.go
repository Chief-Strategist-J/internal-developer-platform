/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ORCHESTRATION LEASES & IDEMPOTENCY KEYS (H-63, H-81, O-34)

 1. Role:
    - Implements H-81 canonical idempotency key builders (<tenant>:<process>:<instance-id>:<step-id>,
    :compensate, :outcome:<outcome>, :stage:<stage>, :i:<item>, :n:<iter>).
    - Provides the LeaseStore port; PostgresLeaseStore is the only store. Tokens are monotonic per lock key; only
    the latest issued token validates.
 2. Invariants:
    - Zero feature imports; thread-safe state; every function <= 30 non-blank lines, <= 5 params.
    - Zero inline comments below this header.
*/
package orchestration

import (
	"fmt"
	"time"
)

func BuildStepKey(tenant, processID, instanceID, stepID string) string {
	return tenant + ":" + processID + ":" + instanceID + ":" + stepID
}

func BuildCompensationKey(stepKey string) string {
	return stepKey + ":compensate"
}

func BuildOutcomeKey(tenant, processID, instanceID, outcome string) string {
	return tenant + ":" + processID + ":" + instanceID + ":outcome:" + outcome
}

func BuildStageKey(tenant, processID, instanceID, stage string) string {
	return tenant + ":" + processID + ":" + instanceID + ":stage:" + stage
}

func BuildFanoutItemKey(stepKey, itemKey string) string {
	return stepKey + ":i:" + itemKey
}

func BuildLoopIterationKey(stepKey string, iteration int) string {
	return fmt.Sprintf("%s:n:%d", stepKey, iteration)
}

type LeaseStore interface {
	AcquireLease(key, owner string, ttl time.Duration) (int64, bool)
	ReleaseLease(key, owner string)
	ValidateToken(key string, token int64) bool
}

var _ LeaseStore = (*PostgresLeaseStore)(nil)
