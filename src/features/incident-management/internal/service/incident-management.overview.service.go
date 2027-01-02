/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ACTIVE INCIDENTS OVERVIEW SERVICE (V.3 role 10, BR-INC-01, BR-INC-03, BR-INC-05)

 1. Role:
    - The overview read and the operator update write.
 2. Invariants:
    - A resolved incident takes no operator update; the update and its outbox event commit together.
    - Zero inline comments below this header.
*/
package service

import (
	"context"
	"strings"

	"internal-developer-platform/src/features/incident-management/internal/contracts"
)

func (s *IncidentService) Overview(ctx context.Context, tenantID string, limit int) (contracts.Overview, error) {
	var out contracts.Overview
	err := s.observe(ctx, "overview", func(ctx context.Context) error {
		return s.repo.RunTenant(ctx, tenantID, func(ctx context.Context) (err error) {
			out, err = s.readOverview(ctx, tenantID, limit)
			return err
		})
	})
	return out, err
}

func (s *IncidentService) readOverview(ctx context.Context, tenantID string, limit int) (out contracts.Overview, err error) {
	if out.OpenCount, err = s.repo.CountOpen(ctx, tenantID); err != nil {
		return out, err
	}
	if out.Open, err = s.repo.ListOpen(ctx, tenantID, limit); err != nil {
		return out, err
	}
	midnight := contracts.UTCMidnight(s.rt.Clock.Now())
	out.ResolvedToday, err = s.repo.ListResolvedSince(ctx, tenantID, midnight, limit)
	return out, err
}

func (s *IncidentService) ServiceIncident(ctx context.Context, tenantID, name string, limit int) (id, severity, title string, err error) {
	found, err := s.Overview(ctx, tenantID, limit)
	if err != nil {
		return "", "", "", err
	}
	for _, inc := range append(found.Open, found.ResolvedToday...) {
		if inc.Service == name && (severity == "" || inc.Severity < severity) {
			id, severity, title = inc.ID, inc.Severity, inc.Title
		}
	}
	return id, severity, title, nil
}

func (s *IncidentService) PostUpdate(ctx context.Context, cmd contracts.Command, message string) error {
	return s.observe(ctx, "post_update", func(ctx context.Context) error {
		message = strings.TrimSpace(message)
		if !s.validText(message, true) {
			return contracts.ErrInvalid
		}
		return s.repo.RunTenant(ctx, cmd.TenantID, func(ctx context.Context) error {
			return s.appendUpdate(ctx, cmd, message)
		})
	})
}

func (s *IncidentService) appendUpdate(ctx context.Context, cmd contracts.Command, message string) error {
	inc, err := s.repo.LockIncident(ctx, cmd.TenantID, cmd.IncidentID)
	if err != nil {
		return err
	}
	if inc.State == contracts.StateResolved {
		return contracts.ErrTransition
	}
	if err = s.record(ctx, inc, contracts.EntryOperatorUpdate, map[string]string{"actor": cmd.Actor, "note": message}); err != nil {
		return err
	}
	return s.emitOutbox(ctx, inc.TenantID, "incident", inc.ID, "incident-management.incident."+contracts.EntryOperatorUpdate+".v1")
}
