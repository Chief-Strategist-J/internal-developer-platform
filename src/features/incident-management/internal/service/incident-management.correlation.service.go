/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INCIDENT MANAGEMENT CORRELATION SERVICE (V.3 role 06, P0-01, I-53)

 1. Role:
    - Worker path: turns a stored delivery into incidents and timeline entries.
 2. Invariants:
    - One transaction per delivery covers incidents, timeline and the processed mark.
    - Groups are processed in fingerprint order under an advisory lock, so concurrent workers cannot open twins.
    - An open incident absorbs alerts inside the dedup window, and repeats of alerts it already holds at any age.
    - Zero inline comments below this header.
*/
package service

import (
	"context"
	stderrors "errors"

	"internal-developer-platform/src/features/incident-management/internal/contracts"
	"internal-developer-platform/src/features/incident-management/internal/domain/rules"
	"internal-developer-platform/src/infra/observability/instrument"
)

func (s *IncidentService) ProcessInbox(ctx context.Context) error {
	return s.observe(ctx, "process_inbox", func(ctx context.Context) error {
		var pending []contracts.Delivery
		err := s.repo.RunWorker(ctx, func(ctx context.Context) (err error) {
			pending, err = s.repo.PendingDeliveries(ctx, s.cfg.MaxInboxAttempts, s.cfg.WorkerBatch)
			return err
		})
		if err != nil {
			return err
		}
		var failed []error
		for _, d := range pending {
			failed = append(failed, itemSpan(ctx, contracts.SpanDeliveryItem, func(ctx context.Context) error {
				return s.processOne(ctx, d)
			}))
		}
		return stderrors.Join(failed...)
	})
}

func itemSpan(ctx context.Context, name string, fn func(context.Context) error) error {
	return instrument.Span(ctx, name, func(ctx context.Context) error {
		err := fn(ctx)
		return instrument.Originate(contracts.ErrorType(err), err)
	})
}

func (s *IncidentService) processOne(ctx context.Context, ref contracts.Delivery) error {
	err := s.repo.RunTenant(ctx, ref.TenantID, func(ctx context.Context) error {
		d, err := s.repo.LockDelivery(ctx, ref.TenantID, ref.ID)
		if stderrors.Is(err, contracts.ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		hook, err := s.decodeWebhook(ctx, d.Body)
		if err != nil {
			return err
		}
		if err := s.correlateAll(ctx, d.TenantID, hook.Alerts); err != nil {
			return err
		}
		return s.repo.MarkProcessed(ctx, d.TenantID, d.ID, s.rt.Clock.Now())
	})
	if err == nil {
		return nil
	}
	return stderrors.Join(err, s.repo.RunTenant(ctx, ref.TenantID, func(ctx context.Context) error {
		return s.repo.MarkFailed(ctx, ref.TenantID, ref.ID)
	}))
}

func (s *IncidentService) correlateAll(ctx context.Context, tenantID string, alerts []contracts.Alert) error {
	groups, err := s.groupAlerts(ctx, alerts)
	if err != nil {
		return err
	}
	for _, group := range groups {
		if err := s.correlate(ctx, tenantID, group); err != nil {
			return err
		}
	}
	return nil
}

func (s *IncidentService) groupAlerts(ctx context.Context, alerts []contracts.Alert) (groups []*rules.Group, err error) {
	err = instrument.WrapRole(ctx, role("rules", "group_alerts"), func(context.Context) error {
		groups = rules.GroupAlerts(alerts, s.cfg.Severities)
		return nil
	})
	return groups, err
}

func (s *IncidentService) correlate(ctx context.Context, tenantID string, g *rules.Group) error {
	if err := s.repo.LockFingerprint(ctx, tenantID, g.Fingerprint); err != nil {
		return err
	}
	keys := make([]string, 0, len(g.Alerts))
	for _, a := range g.Alerts {
		keys = append(keys, rules.AlertKey(a))
	}
	since := s.rt.Clock.Now().Add(-s.cfg.DedupWindow)
	inc, err := s.repo.FindOpen(ctx, contracts.OpenQuery{TenantID: tenantID, Fingerprint: g.Fingerprint, Since: since, AlertKeys: keys})
	switch {
	case stderrors.Is(err, contracts.ErrNotFound):
		if !g.Firing {
			return nil
		}
		inc, err = s.open(ctx, tenantID, g)
	case err == nil && g.Firing:
		inc, err = s.absorb(ctx, inc, g)
	}
	if err != nil {
		return err
	}
	return s.attach(ctx, inc, g.Alerts)
}

func (s *IncidentService) open(ctx context.Context, tenantID string, g *rules.Group) (contracts.Incident, error) {
	id, err := s.rt.IDs.NewID()
	if err != nil {
		return contracts.Incident{}, instrument.FromExternal(err)
	}
	now := s.rt.Clock.Now()
	inc := contracts.Incident{
		ID: id, TenantID: tenantID, Fingerprint: g.Fingerprint, Service: g.Service, Cluster: g.Cluster, Environment: g.Environment,
		Title: g.Title, Severity: g.Severity, State: contracts.StateDeclared, Version: 1, OpenedAt: now, LastAlertAt: now,
	}
	if rules.PagingRequired(inc.Severity, s.cfg.Policy) {
		inc.NextEscalationAt = &now
	}
	if err = s.repo.InsertIncident(ctx, inc); err != nil {
		return inc, err
	}
	return inc, s.emitOutbox(ctx, inc.TenantID, "incident", inc.ID, "incident-management.incident.declared.v1")
}

func (s *IncidentService) absorb(ctx context.Context, inc contracts.Incident, g *rules.Group) (contracts.Incident, error) {
	now := s.rt.Clock.Now()
	inc.LastAlertAt = now
	raised := rules.Outranks(g.Severity, inc.Severity)
	if raised {
		inc.Severity, inc.Title, inc.Version = g.Severity, g.Title, inc.Version+1
		if inc.State != contracts.StateAcknowledged && inc.State != contracts.StateMonitoring && rules.PagingRequired(inc.Severity, s.cfg.Policy) {
			inc.Tier, inc.Attempts, inc.NextEscalationAt = 0, 0, &now
		}
	}
	if err := s.repo.UpdateIncident(ctx, inc); err != nil || !raised {
		return inc, err
	}
	return inc, s.record(ctx, inc, contracts.EntrySeverity, map[string]string{"severity": inc.Severity})
}

func (s *IncidentService) attach(ctx context.Context, inc contracts.Incident, alerts []contracts.Alert) error {
	for _, a := range alerts {
		key := rules.AlertKey(a)
		err := s.repo.AppendTimeline(ctx, contracts.TimelineEntry{
			ID: contracts.Hash(inc.ID, key, a.Status), TenantID: inc.TenantID, IncidentID: inc.ID,
			Kind: contracts.EntryAlert, AlertKey: key, OccurredAt: s.rt.Clock.Now(),
			Detail: map[string]string{"alertname": a.Labels[contracts.LabelAlertName], "status": a.Status},
		})
		if err != nil {
			return err
		}
	}
	return nil
}
