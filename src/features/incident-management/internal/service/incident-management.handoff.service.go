/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INCIDENT MANAGEMENT HANDOFF SERVICE (BR-INC-01..04)

 1. Role:
    - Creates a handoff from the open incidents plus notes, records read-back and confirmation, accepts it.
 2. Invariants:
    - Each change locks the handoff, raises its version and commits with its event in one unit of work.
    - Zero inline comments below this header.
*/
package service

import (
	"context"
	"slices"
	"strings"

	"internal-developer-platform/src/features/incident-management/internal/contracts"
	"internal-developer-platform/src/features/incident-management/internal/domain/rules"
	"internal-developer-platform/src/infra/observability/instrument"
)

func validID(id string) bool {
	return id != "" && len(id) <= contracts.MaxIDLength
}

func (s *IncidentService) freeNotes(req []contracts.NewHandoffNote) ([]contracts.HandoffNote, error) {
	out := make([]contracts.HandoffNote, 0, len(req))
	for _, n := range req {
		if !s.validText(n.Text, true) || n.NeedsConfirmation != (n.DueAt != nil) {
			return nil, contracts.ErrInvalid
		}
		out = append(out, contracts.HandoffNote{Text: strings.TrimSpace(n.Text), NeedsConfirmation: n.NeedsConfirmation, DueAt: n.DueAt})
	}
	return out, nil
}

func (s *IncidentService) emitHandoff(ctx context.Context, h contracts.Handoff, eventType, actor string) error {
	return s.emit(ctx, contracts.OutboxEvent{
		TenantID: h.TenantID, AggregateType: contracts.AggregateHandoff, AggregateID: h.ID, EventType: eventType,
		Payload: map[string]string{"aggregate_id": h.ID, "actor": actor, "fromUserId": h.FromUserID, "toUserId": h.ToUserID, "state": h.State},
	})
}

func (s *IncidentService) emit(ctx context.Context, ev contracts.OutboxEvent) (err error) {
	if ev.ID, err = s.rt.IDs.NewID(); err != nil {
		return instrument.FromExternal(err)
	}
	ev.OccurredAt = s.rt.Clock.Now()
	return s.repo.AppendOutbox(ctx, ev)
}

func (s *IncidentService) draftHandoff(tenantID, actor string, req contracts.CreateHandoff) (contracts.Handoff, error) {
	to := strings.TrimSpace(req.ToUserID)
	if !validID(actor) || !validID(to) {
		return contracts.Handoff{}, contracts.ErrInvalid
	}
	if to == actor {
		return contracts.Handoff{}, contracts.ErrHandoffSameUser
	}
	notes, err := s.freeNotes(req.Notes)
	if err != nil {
		return contracts.Handoff{}, err
	}
	id, err := s.rt.IDs.NewID()
	if err != nil {
		return contracts.Handoff{}, instrument.FromExternal(err)
	}
	return contracts.Handoff{ID: id, TenantID: tenantID, FromUserID: actor, ToUserID: to,
		State: contracts.HandoffSubmitted, Version: 1, CreatedAt: s.rt.Clock.Now(), Notes: notes}, nil
}

func (s *IncidentService) CreateHandoff(ctx context.Context, tenantID, actor string, req contracts.CreateHandoff) (contracts.Handoff, error) {
	var out contracts.Handoff
	err := s.observe(ctx, "create_handoff", func(ctx context.Context) error {
		draft, err := s.draftHandoff(tenantID, actor, req)
		if err != nil {
			return err
		}
		return s.repo.RunTenant(ctx, tenantID, func(ctx context.Context) error {
			out, err = s.storeHandoff(ctx, draft)
			return err
		})
	})
	return out, err
}

func (s *IncidentService) storeHandoff(ctx context.Context, h contracts.Handoff) (contracts.Handoff, error) {
	open, err := s.repo.SnapshotOpenIncidents(ctx, h.TenantID, h.FromUserID, s.cfg.MaxListLimit+1)
	if err != nil {
		return h, err
	}
	if h.Notes = slices.Concat(open, h.Notes); len(h.Notes) > s.cfg.MaxListLimit {
		return h, contracts.ErrHandoffTooLarge
	}
	for i := range h.Notes {
		h.Notes[i].Position, h.Notes[i].CurrentState = i+1, h.Notes[i].StateAtSnapshot
	}
	if err = s.repo.InsertHandoff(ctx, h); err != nil {
		return h, err
	}
	return h, s.emitHandoff(ctx, h, contracts.EventHandoffCreated, h.FromUserID)
}

func (s *IncidentService) GetHandoff(ctx context.Context, tenantID, id string) (contracts.Handoff, error) {
	var out contracts.Handoff
	err := s.observe(ctx, "get_handoff", func(ctx context.Context) error {
		if !validID(id) {
			return contracts.ErrHandoffNotFound
		}
		return s.repo.RunTenant(ctx, tenantID, func(ctx context.Context) (err error) {
			out, err = s.repo.GetHandoff(ctx, tenantID, id)
			return err
		})
	})
	return out, err
}

func (s *IncidentService) ListHandoffs(ctx context.Context, q contracts.HandoffQuery) ([]contracts.Handoff, error) {
	var out []contracts.Handoff
	err := s.observe(ctx, "list_handoffs", func(ctx context.Context) error {
		return s.repo.RunTenant(ctx, q.TenantID, func(ctx context.Context) (err error) {
			out, err = s.repo.ListHandoffs(ctx, q)
			return err
		})
	})
	return out, err
}

type handoffChange func(context.Context, *contracts.Handoff) error

func (s *IncidentService) changeHandoff(ctx context.Context, op string, cmd contracts.HandoffCommand, apply handoffChange) (contracts.Handoff, error) {
	var out contracts.Handoff
	err := s.observe(ctx, op, func(ctx context.Context) error {
		if !validID(cmd.HandoffID) {
			return contracts.ErrHandoffNotFound
		}
		return s.repo.RunTenant(ctx, cmd.TenantID, func(ctx context.Context) (err error) {
			out, err = s.applyHandoff(ctx, cmd, apply)
			return err
		})
	})
	return out, err
}

func (s *IncidentService) applyHandoff(ctx context.Context, cmd contracts.HandoffCommand, apply handoffChange) (contracts.Handoff, error) {
	h, err := s.repo.LockHandoff(ctx, cmd.TenantID, cmd.HandoffID)
	if err != nil {
		return h, err
	}
	if err = rules.CanChangeHandoff(h, cmd); err != nil {
		return h, err
	}
	h.Version++
	if err = apply(ctx, &h); err != nil {
		return h, err
	}
	return h, s.repo.UpdateHandoff(ctx, h)
}

func noteAt(h *contracts.Handoff, position int) (*contracts.HandoffNote, error) {
	if position < 1 || position > len(h.Notes) {
		return nil, contracts.ErrHandoffNoteNotFound
	}
	return &h.Notes[position-1], nil
}

func (s *IncidentService) ReadBackHandoff(ctx context.Context, cmd contracts.HandoffCommand) (contracts.Handoff, error) {
	return s.changeHandoff(ctx, "read_back_handoff", cmd, func(ctx context.Context, h *contracts.Handoff) error {
		note, err := noteAt(h, cmd.Position)
		if err != nil {
			return err
		}
		if note.ReadBackAt == nil {
			now := s.rt.Clock.Now()
			note.ReadBackAt = &now
		}
		return s.repo.UpdateHandoffNote(ctx, h.TenantID, h.ID, *note)
	})
}

func (s *IncidentService) ConfirmHandoff(ctx context.Context, cmd contracts.HandoffCommand) (contracts.Handoff, error) {
	return s.changeHandoff(ctx, "confirm_handoff", cmd, func(ctx context.Context, h *contracts.Handoff) error {
		note, err := noteAt(h, cmd.Position)
		if err != nil {
			return err
		}
		if !note.NeedsConfirmation {
			return contracts.ErrHandoffNotFlagged
		}
		owner := strings.TrimSpace(cmd.OwnerUserID)
		if !validID(owner) {
			return contracts.ErrInvalid
		}
		now := s.rt.Clock.Now()
		note.OwnerUserID, note.ConfirmedAt = owner, &now
		return s.repo.UpdateHandoffNote(ctx, h.TenantID, h.ID, *note)
	})
}

func (s *IncidentService) AcceptHandoff(ctx context.Context, cmd contracts.HandoffCommand) (contracts.Handoff, error) {
	return s.changeHandoff(ctx, "accept_handoff", cmd, func(ctx context.Context, h *contracts.Handoff) error {
		if err := rules.CanAcceptHandoff(h.Notes); err != nil {
			return err
		}
		now := s.rt.Clock.Now()
		h.State, h.AcceptedAt = contracts.HandoffAccepted, &now
		return s.emitHandoff(ctx, *h, contracts.EventHandoffAccepted, cmd.Actor)
	})
}
