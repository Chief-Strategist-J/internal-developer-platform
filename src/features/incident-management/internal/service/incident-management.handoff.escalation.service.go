/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INCIDENT MANAGEMENT HANDOFF ESCALATION SERVICE (BR-INC-05)

 1. Role:
    - Pages the tenant's chosen target once for a handoff still unaccepted after the tenant's grace period, and reads and saves that setting.
 2. Invariants:
    - A tenant without a setting never escalates; no default exists.
    - The provider is called outside database transactions; a crash re-pages with the same dedup key.
    - The mark and its event commit together, without raising the handoff version.
    - Zero inline comments below this header.
*/
package service

import (
	"context"
	stderrors "errors"
	"maps"
	"slices"
	"strconv"
	"strings"

	"internal-developer-platform/src/features/incident-management/internal/contracts"
)

func (s *IncidentService) PagerTargetNames(tenantID string) []string {
	prefix := contracts.TargetKey(tenantID, "")
	names := []string{}
	for _, key := range slices.Sorted(maps.Keys(s.targets)) {
		if name, ok := strings.CutPrefix(key, prefix); ok {
			names = append(names, name)
		}
	}
	return names
}

func (s *IncidentService) HandoffSettings(ctx context.Context, tenantID string) (contracts.HandoffSettings, error) {
	var out contracts.HandoffSettings
	err := s.observe(ctx, "get_handoff_settings", func(ctx context.Context) error {
		return s.repo.RunTenant(ctx, tenantID, func(ctx context.Context) (err error) {
			out, err = s.repo.GetHandoffSettings(ctx, tenantID)
			return err
		})
	})
	return out, err
}

func (s *IncidentService) SaveHandoffSettings(ctx context.Context, actor string, next contracts.HandoffSettings) (contracts.HandoffSettings, error) {
	err := s.observe(ctx, "save_handoff_settings", func(ctx context.Context) error {
		if next.GraceMinutes < 1 || !validID(actor) {
			return contracts.ErrInvalid
		}
		if !slices.Contains(s.PagerTargetNames(next.TenantID), next.NotifyTarget) {
			return contracts.ErrHandoffUnknownTarget
		}
		return s.repo.RunTenant(ctx, next.TenantID, func(ctx context.Context) (err error) {
			if next.Version, err = s.repo.SaveHandoffSettings(ctx, next, actor, s.rt.Clock.Now()); err != nil {
				return err
			}
			return s.emit(ctx, contracts.OutboxEvent{
				TenantID: next.TenantID, AggregateType: contracts.AggregateHandoffSettings, AggregateID: next.TenantID,
				EventType: contracts.EventHandoffSettingsChanged,
				Payload: map[string]string{"aggregate_id": next.TenantID, "actor": actor,
					"graceMinutes": strconv.Itoa(next.GraceMinutes), "notifyTarget": next.NotifyTarget},
			})
		})
	})
	return next, err
}

func (s *IncidentService) EscalateHandoffs(ctx context.Context) error {
	return s.observe(ctx, "escalate_handoffs", func(ctx context.Context) error {
		var due []contracts.DueHandoff
		err := s.repo.RunWorker(ctx, func(ctx context.Context) (err error) {
			due, err = s.repo.DueHandoffs(ctx, s.rt.Clock.Now(), s.cfg.WorkerBatch)
			return err
		})
		if err != nil {
			return err
		}
		var failed []error
		for _, item := range due {
			if ctx.Err() != nil {
				break
			}
			failed = append(failed, itemSpan(ctx, contracts.SpanEscalateHandoff, func(ctx context.Context) error {
				return s.escalateHandoff(ctx, item)
			}))
		}
		return stderrors.Join(failed...)
	})
}

func (s *IncidentService) escalateHandoff(ctx context.Context, due contracts.DueHandoff) error {
	var h contracts.Handoff
	err := s.repo.RunTenant(ctx, due.TenantID, func(ctx context.Context) (err error) {
		h, err = s.repo.GetHandoff(ctx, due.TenantID, due.HandoffID)
		return err
	})
	if err != nil || h.State != contracts.HandoffSubmitted {
		return err
	}
	pageErr := s.pageHandoff(ctx, h, due.NotifyTarget)
	return stderrors.Join(pageErr, s.recordEscalation(ctx, due, pageErr == nil))
}

func (s *IncidentService) pageHandoff(ctx context.Context, h contracts.Handoff, name string) error {
	target, ok := s.targets[contracts.TargetKey(h.TenantID, name)]
	if !ok {
		return typed(contracts.ErrNoTarget)
	}
	severity := contracts.Sev4
	for _, n := range h.Notes {
		if n.Severity != "" && n.Severity < severity {
			severity = n.Severity
		}
	}
	return s.pager.Page(ctx, target, contracts.Page{
		DedupKey: contracts.Hash(h.TenantID, h.ID, name), Severity: severity, Source: contracts.FeatureName,
		Summary: "On-call handoff from " + h.FromUserID + " to " + h.ToUserID + " is not accepted",
	})
}

func (s *IncidentService) recordEscalation(ctx context.Context, due contracts.DueHandoff, paged bool) error {
	return s.repo.RunTenant(ctx, due.TenantID, func(ctx context.Context) error {
		h, err := s.repo.LockHandoff(ctx, due.TenantID, due.HandoffID)
		if err != nil || h.State != contracts.HandoffSubmitted || h.EscalatedAt != nil {
			return err
		}
		now := s.rt.Clock.Now()
		if !paged {
			return s.repo.MarkHandoffEscalation(ctx, h.TenantID, h.ID, nil, now)
		}
		if err = s.repo.MarkHandoffEscalation(ctx, h.TenantID, h.ID, &now, now); err != nil {
			return err
		}
		return s.emit(ctx, contracts.OutboxEvent{
			TenantID: h.TenantID, AggregateType: contracts.AggregateHandoff, AggregateID: h.ID, EventType: contracts.EventHandoffEscalated,
			Payload: map[string]string{"aggregate_id": h.ID, "actor": contracts.FeatureName, "fromUserId": h.FromUserID,
				"toUserId": h.ToUserID, "state": h.State, "notifyTarget": due.NotifyTarget},
		})
	})
}
