/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INCIDENT MANAGEMENT ESCALATION SERVICE (V.3 role 06, I-05)

 1. Role:
    - Claims due incidents, pages the current tier, then schedules the next step.
 2. Invariants:
    - Providers are called outside database transactions; a claim is a lease, so a crash re-pages with the same dedup key.
    - A step is recorded only if tier, severity and pageable state are unchanged since the claim and the lease value (the fencing token) is still the one this worker wrote.
    - No incident is started unless its worst-case paging time (targets x pager_timeout) still fits in the lease; the rest wait for lease expiry.
    - Zero inline comments below this header.
*/
package service

import (
	"context"
	stderrors "errors"
	"strconv"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/incident-management/internal/contracts"
	"internal-developer-platform/src/features/incident-management/internal/domain/machines"
	"internal-developer-platform/src/features/incident-management/internal/domain/rules"
	"internal-developer-platform/src/infra/observability/instrument"
)

func (s *IncidentService) Escalate(ctx context.Context) error {
	return s.observe(ctx, "escalate", func(ctx context.Context) error {
		var due []contracts.Incident
		now := s.rt.Clock.Now()
		err := s.repo.RunWorker(ctx, func(ctx context.Context) (err error) {
			due, err = s.repo.ClaimDue(ctx, now, now.Add(s.cfg.PageLease), s.cfg.WorkerBatch)
			return err
		})
		if err != nil {
			return err
		}
		var failed []error
		leaseUntil, budget := now.Add(s.cfg.PageLease), s.cfg.ItemBudget()
		for _, inc := range due {
			if ctx.Err() != nil || s.rt.Clock.Now().Add(budget).After(leaseUntil) {
				instrument.AddEvent(ctx, "escalation.deferred_to_lease_expiry")
				break
			}
			failed = append(failed, itemSpan(ctx, contracts.SpanEscalateItem, func(ctx context.Context) error {
				return s.escalateOne(ctx, inc)
			}))
		}
		return stderrors.Join(failed...)
	})
}

func (s *IncidentService) escalateOne(ctx context.Context, claimed contracts.Incident) error {
	tiers := s.cfg.Policy[claimed.Severity]
	if claimed.Tier >= len(tiers) {
		return s.exhaust(ctx, claimed)
	}
	instrument.SetAttrs(ctx, attribute.Int("attempt.number", claimed.Attempts+1))
	pageErr := s.pageTier(ctx, claimed, tiers[claimed.Tier])
	return stderrors.Join(pageErr, s.recordStep(ctx, claimed, pageErr == nil))
}

func (s *IncidentService) pageTier(ctx context.Context, inc contracts.Incident, tier contracts.Tier) error {
	var failed []error
	for _, name := range tier.Targets {
		target, ok := s.targets[contracts.TargetKey(inc.TenantID, name)]
		if !ok {
			failed = append(failed, typed(contracts.ErrNoTarget))
			continue
		}
		failed = append(failed, s.pager.Page(ctx, target, contracts.Page{
			DedupKey:   contracts.Hash(inc.TenantID, inc.ID, strconv.Itoa(inc.Tier), name),
			IncidentID: inc.ID, Severity: inc.Severity, Source: inc.Service,
			Summary: "[" + inc.Severity + "] " + inc.Service + ": " + inc.Title,
		}))
	}
	return stderrors.Join(failed...)
}

func (s *IncidentService) stillDue(ctx context.Context, claimed contracts.Incident) (contracts.Incident, bool, error) {
	inc, err := s.repo.LockIncident(ctx, claimed.TenantID, claimed.ID)
	if err != nil {
		return inc, false, err
	}
	_, stateErr := machines.Transition(inc.State, contracts.CommandPage)
	return inc, stateErr == nil && inc.Tier == claimed.Tier && inc.Severity == claimed.Severity && holdsLease(inc, claimed), nil
}

func holdsLease(current, claimed contracts.Incident) bool {
	return current.NextEscalationAt != nil && claimed.NextEscalationAt != nil && current.NextEscalationAt.Equal(*claimed.NextEscalationAt)
}

func (s *IncidentService) recordStep(ctx context.Context, claimed contracts.Incident, paged bool) error {
	return s.repo.RunTenant(ctx, claimed.TenantID, func(ctx context.Context) error {
		inc, ok, err := s.stillDue(ctx, claimed)
		if err != nil || !ok {
			return err
		}
		step, err := s.afterPage(ctx, inc, paged)
		if err != nil {
			return err
		}
		kind := contracts.EntryPageFailed
		if paged {
			kind = contracts.EntryPage
			if inc.State == contracts.StateDeclared {
				inc.Version++
			}
			inc.State, err = s.nextState(ctx, inc.State, contracts.CommandPage)
		}
		if err != nil {
			return err
		}
		detail := map[string]string{"tier": strconv.Itoa(inc.Tier + 1)}
		return s.applyStep(ctx, inc, step, contracts.TimelineEntry{Kind: kind, Detail: detail})
	})
}

func (s *IncidentService) afterPage(ctx context.Context, inc contracts.Incident, paged bool) (step contracts.Step, err error) {
	err = instrument.WrapRole(ctx, role("rules", "after_page"), func(context.Context) error {
		step = rules.AfterPage(inc, paged, s.cfg)
		return nil
	})
	return step, err
}

func (s *IncidentService) applyStep(ctx context.Context, inc contracts.Incident, step contracts.Step, entry contracts.TimelineEntry) error {
	inc.Tier, inc.Attempts, inc.NextEscalationAt = step.Tier, step.Attempts, nil
	if !step.Done {
		next := s.rt.Clock.Now().Add(step.Delay)
		inc.NextEscalationAt = &next
	}
	if err := s.repo.UpdateIncident(ctx, inc); err != nil {
		return err
	}
	if err := s.record(ctx, inc, entry.Kind, entry.Detail); err != nil || !step.Done {
		return err
	}
	return s.record(ctx, inc, contracts.EntryExhausted, nil)
}

func (s *IncidentService) exhaust(ctx context.Context, claimed contracts.Incident) error {
	return s.repo.RunTenant(ctx, claimed.TenantID, func(ctx context.Context) error {
		inc, ok, err := s.stillDue(ctx, claimed)
		if err != nil || !ok {
			return err
		}
		inc.NextEscalationAt = nil
		if err := s.repo.UpdateIncident(ctx, inc); err != nil {
			return err
		}
		return s.record(ctx, inc, contracts.EntryExhausted, nil)
	})
}
