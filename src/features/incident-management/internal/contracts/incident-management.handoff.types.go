/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INCIDENT MANAGEMENT ON-CALL HANDOFF TYPES (BR-INC-01..05)

 1. Role:
    - On-call handoff records, the commands on them and their domain errors.
 2. Invariants:
    - Note content is a snapshot and never changes; only read-back, owner and confirmation are added.
    - Zero inline comments below this header.
*/
package contracts

import (
	"time"

	"internal-developer-platform/src/shared/kernel"
)

const (
	HandoffSubmitted     = "submitted"
	HandoffAccepted      = "accepted"
	AggregateHandoff     = "oncall_handoff"
	EventHandoffCreated  = "incident-management.handoff.created.v1"
	EventHandoffAccepted = "incident-management.handoff.accepted.v1"

	EventHandoffEscalated       = "incident-management.handoff.escalated.v1"
	EventHandoffSettingsChanged = "incident-management.handoff_settings.changed.v1"
	AggregateHandoffSettings    = "oncall_handoff_settings"
	SpanEscalateHandoff         = SpanServicePrefix + "escalate_handoff"
)

type Handoff struct {
	ID          string
	TenantID    string
	FromUserID  string
	ToUserID    string
	State       string
	Version     int
	CreatedAt   time.Time
	AcceptedAt  *time.Time
	EscalatedAt *time.Time
	Notes       []HandoffNote
}

type HandoffNote struct {
	Position          int
	IncidentID        string
	Text              string
	Severity          string
	StateAtSnapshot   string
	CurrentState      string
	NeedsConfirmation bool
	DueAt             *time.Time
	ReadBackAt        *time.Time
	OwnerUserID       string
	ConfirmedAt       *time.Time
}

type NewHandoffNote struct {
	Text              string     `json:"text"`
	NeedsConfirmation bool       `json:"needsConfirmation"`
	DueAt             *time.Time `json:"dueAt"`
}

type CreateHandoff struct {
	ToUserID string           `json:"toUserId"`
	Notes    []NewHandoffNote `json:"notes"`
}

type HandoffCommand struct {
	TenantID        string
	Actor           string
	HandoffID       string
	ExpectedVersion int
	Position        int
	OwnerUserID     string
}

type HandoffSettings struct {
	TenantID     string
	GraceMinutes int
	NotifyTarget string
	Version      int
}

type DueHandoff struct {
	TenantID     string
	HandoffID    string
	NotifyTarget string
}

type HandoffQuery struct {
	TenantID string
	BeforeAt *time.Time
	BeforeID string
	Limit    int
}

var (
	ErrHandoffNotFound      = domainError("HANDOFF_NOT_FOUND", kernel.PortErrorNotFound, "handoff not found")
	ErrHandoffNoteNotFound  = domainError("HANDOFF_NOTE_NOT_FOUND", kernel.PortErrorNotFound, "handoff note not found")
	ErrHandoffNotRecipient  = domainError("HANDOFF_NOT_RECIPIENT", kernel.PortErrorRejected, "only the named recipient can do this")
	ErrHandoffStale         = domainError("HANDOFF_STALE", kernel.PortErrorConflict, "handoff changed since it was read")
	ErrHandoffClosed        = domainError("HANDOFF_ACCEPTED", kernel.PortErrorConflict, "handoff is already accepted")
	ErrHandoffSameUser      = domainError("HANDOFF_SAME_USER", kernel.PortErrorInvalid, "sender and recipient must be different people")
	ErrHandoffTooLarge      = domainError("HANDOFF_TOO_LARGE", kernel.PortErrorInvalid, "handoff has more notes than one handoff can hold")
	ErrHandoffNotReadBack   = domainError("HANDOFF_NOT_READ_BACK", kernel.PortErrorRejected, "every note must be read back first")
	ErrHandoffUnconfirmed   = domainError("HANDOFF_UNCONFIRMED", kernel.PortErrorRejected, "every flagged note needs an owner and a confirmation first")
	ErrHandoffSettingsStale = domainError("HANDOFF_SETTINGS_STALE", kernel.PortErrorConflict, "handoff settings changed since they were read")
	ErrHandoffUnknownTarget = domainError("HANDOFF_UNKNOWN_TARGET", kernel.PortErrorInvalid, "notify target is not a configured pager target")
	ErrHandoffNotFlagged    = domainError("HANDOFF_NOTE_NOT_FLAGGED", kernel.PortErrorRejected, "this note does not ask for confirmation")
)
