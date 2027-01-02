/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INCIDENT MANAGEMENT HANDOFF RULES (BR-INC-02, BR-INC-03)

 1. Role:
    - Who may act on a handoff and when it may be accepted.
 2. Invariants:
    - Pure. Recipient is checked before version, version before state. Zero inline comments below this header.
*/
package rules

import "internal-developer-platform/src/features/incident-management/internal/contracts"

func CanChangeHandoff(h contracts.Handoff, cmd contracts.HandoffCommand) error {
	switch {
	case h.ToUserID != cmd.Actor:
		return contracts.ErrHandoffNotRecipient
	case h.Version != cmd.ExpectedVersion:
		return contracts.ErrHandoffStale
	case h.State != contracts.HandoffSubmitted:
		return contracts.ErrHandoffClosed
	}
	return nil
}

func CanAcceptHandoff(notes []contracts.HandoffNote) error {
	for _, n := range notes {
		if n.ReadBackAt == nil {
			return contracts.ErrHandoffNotReadBack
		}
	}
	for _, n := range notes {
		if n.NeedsConfirmation && (n.OwnerUserID == "" || n.ConfirmedAt == nil) {
			return contracts.ErrHandoffUnconfirmed
		}
	}
	return nil
}
