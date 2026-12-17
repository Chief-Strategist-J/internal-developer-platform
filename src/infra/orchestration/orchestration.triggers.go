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
