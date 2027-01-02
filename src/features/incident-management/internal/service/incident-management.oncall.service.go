/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ON-CALL SERVICE (V.3 role 10, BR-ONC-01..03)

 1. Role:
    - Current responders, tenant provider settings and native shifts.
 2. Invariants:
    - An unconfigured tenant reads as not configured; a responder is a real member; no effect without a stored change. Zero inline comments below this header.
*/
package service

import (
	"context"
	"strings"

	"internal-developer-platform/src/features/incident-management/internal/contracts"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
)

func (s *IncidentService) SetOncall(members contracts.MemberLookup, secrets contracts.OncallSecrets, audit contracts.AuditRecorder) {
	s.members, s.secrets, s.audit = members, secrets, audit
}

func (s *IncidentService) requireMember(ctx context.Context, tenantID, subject string) error {
	if s.members == nil {
		return contracts.ErrDirectoryMissing
	}
	found, err := s.members.IsActiveMember(ctx, tenantID, subject)
	if err != nil {
		return err
	}
	if !found {
		return contracts.ErrUnknownMember
	}
	return nil
}

func (s *IncidentService) OncallSettings(ctx context.Context, tenantID string) (out contracts.OncallSettings, err error) {
	err = s.observe(ctx, "oncall_settings", func(ctx context.Context) error {
		return s.repo.RunTenant(ctx, tenantID, func(ctx context.Context) (err error) {
			out, err = s.repo.GetOncallSettings(ctx, tenantID)
			return err
		})
	})
	return out, err
}

func (s *IncidentService) OncallNow(ctx context.Context, tenantID string) (out contracts.OncallNow, err error) {
	settings, err := s.OncallSettings(ctx, tenantID)
	out.AsOf = s.rt.Clock.Now()
	if err != nil || settings.Version == 0 {
		return out, err
	}
	out.Configured, out.Provider, out.TimeZone = true, settings.Provider, settings.TimeZone
	out.QuietStart, out.QuietEnd = settings.QuietStart, settings.QuietEnd
	err = s.observe(ctx, "oncall_now", func(ctx context.Context) error {
		roster, err := s.roster(ctx, settings)
		if err != nil {
			return err
		}
		fillRoster(&out, roster)
		return s.fillPages(ctx, settings, &out)
	})
	return out, err
}

func (s *IncidentService) pagerDutyAccount(ctx context.Context, settings contracts.OncallSettings) (contracts.PagerDutyAccount, error) {
	token, err := s.secrets.Reveal(ctx, settings.TenantID, settings.PagerDutyTokenRef)
	return contracts.PagerDutyAccount{APIURL: settings.PagerDutyAPIURL, Token: token, PolicyID: settings.PagerDutyPolicyID}, err
}

// A PagerDuty failure leaves the counts unknown instead of hiding the roster.
func (s *IncidentService) fillPagerDutyPages(ctx context.Context, settings contracts.OncallSettings, out *contracts.OncallNow) error {
	account, err := s.pagerDutyAccount(ctx, settings)
	if err != nil {
		return err
	}
	pages, err := s.schedule.PageTimes(ctx, account, contracts.PageStatsSince(out.AsOf), s.cfg.MaxListLimit)
	if err != nil {
		instrument.Log(ctx, observability.LogLevelWarn, "pagerduty page counts unavailable", observability.Field{Key: "error.type", Value: contracts.ErrorType(err)})
		return nil
	}
	total := len(pages)
	night, err := contracts.CountNightPages(settings, pages)
	if err != nil {
		return err
	}
	out.PagesLast7Days, out.PagesAtNight = &total, &night
	return nil
}

func fillRoster(out *contracts.OncallNow, r contracts.OncallRoster) {
	out.Covered, out.Primary, out.Secondary, out.EscalationLead = r.Primary != nil, r.Primary, r.Secondary, r.Lead
	out.SecondaryDelayMinutes, out.NextShiftStart = r.SecondaryDelayMinutes, r.NextShiftStart
}

func (s *IncidentService) fillPages(ctx context.Context, settings contracts.OncallSettings, out *contracts.OncallNow) error {
	if settings.Provider == contracts.OncallPagerDuty {
		return s.fillPagerDutyPages(ctx, settings, out)
	}
	return s.repo.RunTenant(ctx, settings.TenantID, func(ctx context.Context) error {
		stats, err := s.repo.CountPages(ctx, contracts.PageStatsQuery{TenantID: settings.TenantID, Since: contracts.PageStatsSince(out.AsOf),
			QuietStart: settings.QuietStart, QuietEnd: settings.QuietEnd, TimeZone: settings.TimeZone})
		out.PagesLast7Days, out.PagesAtNight = &stats.Total, &stats.Night
		return err
	})
}

func (s *IncidentService) roster(ctx context.Context, settings contracts.OncallSettings) (out contracts.OncallRoster, err error) {
	if settings.Provider == contracts.OncallPagerDuty {
		if s.secrets == nil || s.schedule == nil {
			return out, contracts.ErrSecretsMissing
		}
		account, err := s.pagerDutyAccount(ctx, settings)
		if err != nil {
			return out, err
		}
		return s.schedule.Roster(ctx, account, s.cfg.MaxListLimit)
	}
	shifts, err := s.Shifts(ctx, settings.TenantID)
	if err != nil {
		return out, err
	}
	out = contracts.NativeRoster(shifts, s.rt.Clock.Now())
	if out.Secondary != nil {
		out.SecondaryDelayMinutes = settings.SecondaryDelayMinutes
	}
	return out, nil
}

func (s *IncidentService) SaveOncallSettings(ctx context.Context, cmd contracts.Command, in contracts.SaveOncallSettings) (out contracts.OncallSettings, err error) {
	err = s.observe(ctx, "save_oncall_settings", func(ctx context.Context) error {
		if field := contracts.InvalidOncallField(in); field != "" {
			return &contracts.FieldError{Field: field}
		}
		previous, err := s.OncallSettings(ctx, cmd.TenantID)
		if err != nil {
			return err
		}
		if previous.Version != cmd.ExpectedVersion {
			return contracts.ErrOncallSettingsStale
		}
		out, err = s.storeOncallSettings(ctx, cmd, previous, in)
		return err
	})
	return out, err
}

func oncallSettingsFrom(previous contracts.OncallSettings, in contracts.SaveOncallSettings) contracts.OncallSettings {
	next := contracts.OncallSettings{TenantID: previous.TenantID, Version: previous.Version, Provider: in.Provider,
		QuietStart: in.QuietStart, QuietEnd: in.QuietEnd, TimeZone: in.TimeZone, SecondaryDelayMinutes: in.SecondaryDelayMinutes}
	if in.Provider == contracts.OncallPagerDuty {
		next.PagerDutyPolicyID, next.PagerDutyTokenRef = strings.TrimSpace(in.PagerDutyPolicyID), previous.PagerDutyTokenRef
		next.PagerDutyAPIURL = strings.TrimSpace(in.PagerDutyAPIURL)
		next.SecondaryDelayMinutes = nil
	}
	return next
}

func (s *IncidentService) storeToken(ctx context.Context, tenantID, token string) (string, error) {
	if s.secrets == nil {
		return "", contracts.ErrSecretsMissing
	}
	id, err := s.rt.IDs.NewID()
	if err != nil {
		return "", err
	}
	return s.secrets.Store(ctx, tenantID, "pagerduty-"+id, token)
}

func (s *IncidentService) storeOncallSettings(ctx context.Context, cmd contracts.Command, previous contracts.OncallSettings, in contracts.SaveOncallSettings) (out contracts.OncallSettings, err error) {
	next, fresh := oncallSettingsFrom(previous, in), ""
	if token := strings.TrimSpace(in.PagerDutyToken); token != "" && next.Provider == contracts.OncallPagerDuty {
		if fresh, err = s.storeToken(ctx, cmd.TenantID, token); err != nil {
			return out, err
		}
		next.PagerDutyTokenRef = fresh
	}
	if next.Provider == contracts.OncallPagerDuty && next.PagerDutyTokenRef == "" {
		return out, &contracts.FieldError{Field: "pagerDutyToken"}
	}
	err = s.repo.RunTenant(ctx, cmd.TenantID, func(ctx context.Context) error {
		if next.Version, err = s.repo.SaveOncallSettings(ctx, next, cmd.Actor, s.rt.Clock.Now()); err != nil {
			return err
		}
		return s.emitOutbox(ctx, cmd.TenantID, contracts.AggregateOncallSettings, cmd.TenantID, contracts.EventOncallSettingsChanged)
	})
	stale := previous.PagerDutyTokenRef
	if err != nil {
		stale = fresh
	} else if stale == next.PagerDutyTokenRef {
		stale = ""
	}
	s.dropToken(ctx, cmd.TenantID, stale)
	return next, err
}

func (s *IncidentService) dropToken(ctx context.Context, tenantID, ref string) {
	if ref == "" || s.secrets == nil {
		return
	}
	if err := s.secrets.Revoke(ctx, tenantID, ref); err != nil {
		s.warnOrphanSecret(ctx, err)
	}
}

func (s *IncidentService) warnOrphanSecret(ctx context.Context, err error) {
	instrument.Log(ctx, observability.LogLevelWarn, "replaced on-call token was not revoked", observability.Field{Key: "error.type", Value: contracts.ErrorType(err)})
}

func (s *IncidentService) Shifts(ctx context.Context, tenantID string) ([]contracts.OncallShift, error) {
	return s.ShiftPage(ctx, tenantID, "", s.cfg.MaxListLimit)
}

func (s *IncidentService) ShiftPage(ctx context.Context, tenantID, afterID string, limit int) (out []contracts.OncallShift, err error) {
	err = s.observe(ctx, "oncall_shifts", func(ctx context.Context) error {
		return s.repo.RunTenant(ctx, tenantID, func(ctx context.Context) (err error) {
			out, err = s.repo.ListShifts(ctx, tenantID, s.rt.Clock.Now(), afterID, limit)
			return err
		})
	})
	return out, err
}

func (s *IncidentService) AddShift(ctx context.Context, cmd contracts.Command, in contracts.NewOncallShift) (out contracts.OncallShift, err error) {
	err = s.observe(ctx, "add_shift", func(ctx context.Context) error {
		if field := contracts.InvalidShiftField(in); field != "" {
			return &contracts.FieldError{Field: field}
		}
		if err := s.requireMember(ctx, cmd.TenantID, in.UserID); err != nil {
			return err
		}
		id, err := s.rt.IDs.NewID()
		if err != nil {
			return err
		}
		out = contracts.OncallShift{ID: id, TenantID: cmd.TenantID, UserID: in.UserID, Role: in.Role, StartsAt: in.StartsAt.UTC(), EndsAt: in.EndsAt.UTC()}
		return s.repo.RunTenant(ctx, cmd.TenantID, func(ctx context.Context) error {
			if err := s.repo.InsertShift(ctx, out, cmd.Actor, s.rt.Clock.Now()); err != nil {
				return err
			}
			return s.emitOutbox(ctx, cmd.TenantID, contracts.AggregateOncallShift, out.ID, contracts.EventOncallShiftChanged)
		})
	})
	return out, err
}

// The audit write runs inside the delete's unit of work, so a failed audit keeps the shift.
func (s *IncidentService) RemoveShift(ctx context.Context, cmd contracts.Command, id string) error {
	return s.observe(ctx, "remove_shift", func(ctx context.Context) error {
		if s.audit == nil {
			return contracts.ErrAuditMissing
		}
		return s.repo.RunTenant(ctx, cmd.TenantID, func(ctx context.Context) error {
			if err := s.repo.DeleteShift(ctx, cmd.TenantID, id); err != nil {
				return err
			}
			if err := s.emitOutbox(ctx, cmd.TenantID, contracts.AggregateOncallShift, id, contracts.EventOncallShiftChanged); err != nil {
				return err
			}
			return s.audit.Record(ctx, cmd.TenantID, cmd.Actor, contracts.VerbOncallShiftRemoved, contracts.ShiftAuditTarget, id)
		})
	})
}
