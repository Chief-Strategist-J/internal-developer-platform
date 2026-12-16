/*
ALGORITHM & ARCHITECTURE BLUEPRINT: AUTOMATED ROLLBACK OUTCOME TYPES (V.3 role 04, RB-14)

1. Purpose:
   - Defines the post-hoc rollback outcome (false_positive) and the events it emits.
2. Invariants:
   - false_positive = a rollback later judged unnecessary by a human within cfg.rb.false_positive_window.
   - Zero inline comments below this header.
*/

package contracts

import "time"

type RollbackOutcome string

const (
	OutcomeNone          RollbackOutcome = ""
	OutcomeFalsePositive RollbackOutcome = "false_positive"
)

const (
	LedgerEventFalsePositive   LedgerEvent = "automated_rollback.false_positive"
	LedgerEventSettingsChanged LedgerEvent = "automated_rollback.settings_changed"
)

type MarkFalsePositiveInput struct {
	TenantID string `json:"-"`
	PublicID string `json:"-"`
	JudgedBy string `json:"-"`
	Reason   string `json:"reason"`
}

type OutboxRecord struct {
	ID          string
	TenantID    string
	AggregateID string
	EventType   string
	Payload     []byte
	OccurredAt  time.Time
	Attempts    int
}
