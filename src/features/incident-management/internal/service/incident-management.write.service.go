/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INCIDENT MANAGEMENT WRITE SERVICE (V.3 role 06)

 1. Role:
    - Creates an incident by hand and edits title, severity, status and notes.
 2. Invariants:
    - A manual incident is marked by its source; texts are bounded by the configured label length.
    - An edit needs the current version; a resolved incident is not editable. Zero inline comments below this header.
*/
package service

import (
	"context"
	"strings"

	"internal-developer-platform/src/features/incident-management/internal/contracts"
	"internal-developer-platform/src/features/incident-management/internal/domain/rules"
	"internal-developer-platform/src/infra/observability/instrument"
)

func (s *IncidentService) validText(value string, required bool) bool {
	return len(value) <= s.cfg.MaxLabelLength && (!required || strings.TrimSpace(value) != "")
}

func validSeverity(value string) bool {
	switch value {
	case contracts.Sev1, contracts.Sev2, contracts.Sev3, contracts.Sev4:
		return true
	}
	return false
}

func (s *IncidentService) Create(ctx context.Context, tenantID, actor string, req contracts.CreateIncident) (contracts.Incident, error) {
	var out contracts.Incident
	err := s.observe(ctx, "create", func(ctx context.Context) error {
		if !validSeverity(req.Severity) || !s.validText(req.Title, true) || !s.validText(req.Service, true) ||
			!s.validText(req.Cluster, false) || !s.validText(req.Environment, false) || !s.validText(req.Note, false) {
			return contracts.ErrInvalid
		}
		id, err := s.rt.IDs.NewID()
		if err != nil {
			return instrument.FromExternal(err)
		}
		out = s.manualIncident(tenantID, id, req)
		return s.repo.RunTenant(ctx, tenantID, func(ctx context.Context) error {
			if err := s.repo.InsertIncident(ctx, out); err != nil {
				return err
			}
			if err := s.recordDeclared(ctx, out, actor, req.Note); err != nil {
				return err
			}
			return s.emitOutbox(ctx, tenantID, "incident", out.ID, "incident-management.incident.declared.v1")
		})
	})
	return out, err
}

func (s *IncidentService) Patch(ctx context.Context, cmd contracts.Command, req contracts.PatchIncident) (contracts.Incident, error) {
	var out contracts.Incident
	err := s.observe(ctx, "patch", func(ctx context.Context) error {
		cmd, err := s.normalizeCommand(ctx, cmd)
		if err != nil {
			return err
		}
		if (req.Title != nil && !s.validText(*req.Title, true)) || (req.Note != nil && !s.validText(*req.Note, true)) ||
			(req.Severity != nil && !validSeverity(*req.Severity)) || (req.Title == nil && req.Severity == nil && req.Status == nil && req.Note == nil && req.CommanderUserID == nil) ||
			(req.CommanderUserID != nil && !s.validText(*req.CommanderUserID, false)) {
			return contracts.ErrInvalid
		}
		if req.CommanderUserID != nil && *req.CommanderUserID != "" {
			if err = s.requireMember(ctx, cmd.TenantID, *req.CommanderUserID); err != nil {
				return err
			}
		}
		return s.repo.RunTenant(ctx, cmd.TenantID, func(ctx context.Context) error {
			out, err = s.applyPatch(ctx, cmd, req)
			return err
		})
	})
	return out, err
}

func (s *IncidentService) applyPatch(ctx context.Context, cmd contracts.Command, req contracts.PatchIncident) (contracts.Incident, error) {
	inc, err := s.repo.LockIncident(ctx, cmd.TenantID, cmd.IncidentID)
	if err != nil {
		return inc, err
	}
	if inc.Version != cmd.ExpectedVersion {
		return inc, contracts.ErrVersionConflict
	}
	if inc.State == contracts.StateResolved {
		return inc, contracts.ErrTransition
	}
	inc.Version++
	detail, err := s.mergePatch(ctx, &inc, cmd.Actor, req)
	if err != nil {
		return inc, err
	}
	if err = s.repo.UpdateIncident(ctx, inc); err != nil {
		return inc, err
	}
	if err = s.recordPatch(ctx, inc, cmd.Actor, req.Note, detail); err != nil {
		return inc, err
	}
	return inc, s.emitOutbox(ctx, inc.TenantID, "incident", inc.ID, "incident-management.incident."+contracts.EntryUpdated+".v1")
}

func (s *IncidentService) applyStatus(ctx context.Context, inc *contracts.Incident, status, actor string) (err error) {
	command := map[string]string{contracts.StateAcknowledged: contracts.CommandAcknowledge, contracts.StateResolved: contracts.CommandResolve,
		contracts.StateMonitoring: contracts.CommandMonitor}[status]
	if command == "" {
		return contracts.ErrInvalid
	}
	if inc.State, err = s.nextState(ctx, inc.State, command); err != nil {
		return err
	}
	now := s.rt.Clock.Now()
	inc.NextEscalationAt = nil
	if status == contracts.StateMonitoring {
		return nil
	}
	if status == contracts.StateAcknowledged {
		if inc.AcknowledgedAt == nil {
			inc.AcknowledgedAt, inc.AcknowledgedBy = &now, actor
		}
		return nil
	}
	inc.ResolvedAt, inc.ResolvedBy = &now, actor
	if rules.RequiresPostMortem(inc.Severity) {
		review, actions := now.Add(s.cfg.PostMortemReview), now.Add(s.cfg.PostMortemActions)
		inc.PostMortemReviewDueAt, inc.PostMortemActionsDueAt = &review, &actions
	}
	return nil
}

func (s *IncidentService) manualIncident(tenantID, id string, req contracts.CreateIncident) contracts.Incident {
	now := s.rt.Clock.Now()
	out := contracts.Incident{
		ID: id, TenantID: tenantID, Fingerprint: contracts.Hash(contracts.SourceManual, id), Source: contracts.SourceManual,
		Title: strings.TrimSpace(req.Title), Service: strings.TrimSpace(req.Service), Cluster: req.Cluster, Environment: req.Environment,
		Severity: req.Severity, State: contracts.StateDeclared, Version: 1, OpenedAt: now, LastAlertAt: now,
	}
	if rules.PagingRequired(out.Severity, s.cfg.Policy) {
		out.NextEscalationAt = &now
	}
	return out
}

func (s *IncidentService) recordDeclared(ctx context.Context, inc contracts.Incident, actor, note string) error {
	if err := s.record(ctx, inc, contracts.EntryCreated, map[string]string{"actor": actor, "source": contracts.SourceManual}); err != nil {
		return err
	}
	if note == "" {
		return nil
	}
	return s.record(ctx, inc, contracts.EntryNote, map[string]string{"actor": actor, "note": note})
}

func (s *IncidentService) mergePatch(ctx context.Context, inc *contracts.Incident, actor string, req contracts.PatchIncident) (map[string]string, error) {
	detail := map[string]string{"actor": actor}
	if req.Title != nil {
		inc.Title, detail["title"] = strings.TrimSpace(*req.Title), strings.TrimSpace(*req.Title)
	}
	if req.Severity != nil {
		inc.Severity, detail["severity"] = *req.Severity, *req.Severity
	}
	if req.CommanderUserID != nil {
		inc.CommanderUserID, detail["commanderUserId"] = nil, *req.CommanderUserID
		if *req.CommanderUserID != "" {
			inc.CommanderUserID = req.CommanderUserID
		}
	}
	if req.Status != nil && *req.Status != inc.State {
		if err := s.applyStatus(ctx, inc, *req.Status, actor); err != nil {
			return nil, err
		}
		detail["status"] = inc.State
	}
	return detail, nil
}

func (s *IncidentService) recordPatch(ctx context.Context, inc contracts.Incident, actor string, note *string, detail map[string]string) error {
	if len(detail) > 1 {
		if err := s.record(ctx, inc, contracts.EntryUpdated, detail); err != nil {
			return err
		}
	}
	if note == nil {
		return nil
	}
	return s.record(ctx, inc, contracts.EntryNote, map[string]string{"actor": actor, "note": *note})
}
