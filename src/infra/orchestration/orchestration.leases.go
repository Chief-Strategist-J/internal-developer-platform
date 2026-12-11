/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ORCHESTRATION LEASES & IDEMPOTENCY KEYS (H-63, H-81, O-34)

 1. Role:
    - Implements H-81 canonical idempotency key builders (<tenant>:<process>:<instance-id>:<step-id>,
    :compensate, :outcome:<outcome>, :stage:<stage>, :i:<item>, :n:<iter>).
    - Provides the LeaseStore port and the in-memory LeaseManager (tests / no database);
    PostgresLeaseStore is the authoritative store. Tokens are monotonic per lock key; only
    the latest issued token validates.
 2. Invariants:
    - Zero feature imports; thread-safe state; every function <= 30 non-blank lines, <= 5 params.
    - Zero inline comments below this header.
*/
package orchestration

import (
	"fmt"
	"sync"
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

var (
	_ LeaseStore = (*LeaseManager)(nil)
	_ LeaseStore = (*PostgresLeaseStore)(nil)
)

type leaseEntry struct {
	owner     string
	token     int64
	expiresAt time.Time
}

type LeaseManager struct {
	mu      sync.Mutex
	leases  map[string]leaseEntry
	highest map[string]int64
	nowFn   func() time.Time
}

func NewLeaseManager() *LeaseManager {
	return &LeaseManager{
		leases:  make(map[string]leaseEntry),
		highest: make(map[string]int64),
		nowFn:   func() time.Time { return time.Now().UTC() },
	}
}

func (m *LeaseManager) WithClock(nowFn func() time.Time) *LeaseManager {
	if nowFn != nil {
		m.nowFn = nowFn
	}
	return m
}

func (m *LeaseManager) AcquireLease(key, owner string, ttl time.Duration) (int64, bool) {
	if key == "" || owner == "" || ttl <= 0 {
		return 0, false
	}
	now := m.nowFn()
	m.mu.Lock()
	defer m.mu.Unlock()
	if cur, ok := m.leases[key]; ok && cur.expiresAt.After(now) && cur.owner != owner {
		return 0, false
	}
	nextToken := m.highest[key] + 1
	m.highest[key] = nextToken
	m.leases[key] = leaseEntry{owner: owner, token: nextToken, expiresAt: now.Add(ttl)}
	return nextToken, true
}

func (m *LeaseManager) RenewLease(key, owner string, ttl time.Duration) bool {
	if key == "" || owner == "" || ttl <= 0 {
		return false
	}
	now := m.nowFn()
	m.mu.Lock()
	defer m.mu.Unlock()
	cur, ok := m.leases[key]
	if !ok || cur.owner != owner || !cur.expiresAt.After(now) {
		return false
	}
	cur.expiresAt = now.Add(ttl)
	m.leases[key] = cur
	return true
}

func (m *LeaseManager) ReleaseLease(key, owner string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if cur, ok := m.leases[key]; ok && cur.owner == owner {
		delete(m.leases, key)
	}
}

func (m *LeaseManager) HighestToken(key string) int64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.highest[key]
}

func (m *LeaseManager) ValidateToken(key string, token int64) bool {
	if token <= 0 {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return token == m.highest[key]
}
