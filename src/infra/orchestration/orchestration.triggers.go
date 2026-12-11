/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ORCHESTRATION TRIGGER DEDUPLICATION (H-101)

 1. Role:
    - Defines trigger deduplication metadata records and TriggerInbox for command,
    event, schedule, and child-process triggers.
 2. Invariants:
    - Zero feature imports; deduplicates by (kind, tenant, process, key/event_id).
    - Every function <= 30 non-blank lines, <= 5 parameters; zero inline comments below header.
*/
package orchestration

import (
	"sync"
	"time"
)

type TriggerKind string

const (
	TriggerCommand  TriggerKind = "command"
	TriggerEvent    TriggerKind = "event"
	TriggerSchedule TriggerKind = "schedule"
	TriggerChild    TriggerKind = "child"
)

type TriggerRecord struct {
	TriggerID   string
	Kind        TriggerKind
	EventID     string
	ProcessID   string
	BusinessKey string
	TenantID    string
	ScheduledAt time.Time
	ReceivedAt  time.Time
}

type TriggerInbox struct {
	mu      sync.Mutex
	records map[string]TriggerRecord
}

func NewTriggerInbox() *TriggerInbox {
	return &TriggerInbox{records: make(map[string]TriggerRecord)}
}

func (in *TriggerInbox) RecordOrDedupe(rec TriggerRecord) bool {
	dedupeKey := buildTriggerDedupeKey(rec)
	if dedupeKey == "" {
		return false
	}
	in.mu.Lock()
	defer in.mu.Unlock()
	if _, exists := in.records[dedupeKey]; exists {
		return false
	}
	if rec.ReceivedAt.IsZero() {
		rec.ReceivedAt = time.Now().UTC()
	}
	in.records[dedupeKey] = rec
	return true
}

func (in *TriggerInbox) Has(kind TriggerKind, tenantID, processID, keyOrEvent string) bool {
	in.mu.Lock()
	defer in.mu.Unlock()
	_, exists := in.records[string(kind)+"|"+tenantID+"|"+processID+"|"+keyOrEvent]
	return exists
}

func buildTriggerDedupeKey(rec TriggerRecord) string {
	token := rec.EventID
	if token == "" {
		token = rec.BusinessKey
	}
	if rec.TenantID == "" || rec.ProcessID == "" || token == "" {
		return ""
	}
	return string(rec.Kind) + "|" + rec.TenantID + "|" + rec.ProcessID + "|" + token
}
