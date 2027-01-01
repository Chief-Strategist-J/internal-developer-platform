/*
ALGORITHM & ARCHITECTURE BLUEPRINT: PLATFORM AUDIT TRAIL SUMMARY, RETENTION AND EXPORT SERVICE (V.3 role 06)

 1. Role:
    - Server-side counts of a tenant's ledger and the tenant's own retention setting.
 2. Invariants:
    - A retention change and its audit event commit in one transaction, with the old and new value.
    - An export is recorded as a sensitive event before any row leaves; if that fails the export fails.
    - Zero inline comments below this header.
*/
package service

import (
	"context"
	"database/sql"

	"internal-developer-platform/src/features/platform-audit-trail/internal/contracts"
	"internal-developer-platform/src/features/platform-audit-trail/internal/infrastructure/ports"
)

func (s *AuditService) WithRetention(settings ports.RetentionPort) *AuditService {
	s.settings = settings
	return s
}

func (s *AuditService) Summarize(ctx context.Context, tenantID string, hideSensitive bool) (out contracts.Summary, err error) {
	err = s.observe(ctx, contracts.OpSummary, func(ctx context.Context) (inner error) {
		out, inner = s.store.Summarize(ctx, tenantID, hideSensitive)
		return portErr(inner)
	})
	return out, err
}

func (s *AuditService) Retention(ctx context.Context, tenantID string) (contracts.RetentionSetting, error) {
	if s.settings == nil {
		return contracts.RetentionSetting{}, portErr(contracts.ErrStoreDisabled)
	}
	out, err := s.settings.GetRetention(ctx, tenantID)
	return out, portErr(err)
}

func (s *AuditService) SetRetention(ctx context.Context, actorID string, previous, next contracts.RetentionSetting) error {
	return s.observe(ctx, contracts.OpSetRetention, func(ctx context.Context) error {
		if s.settings == nil {
			return portErr(contracts.ErrStoreDisabled)
		}
		ev, err := s.retentionEvent(actorID, previous, next)
		if err != nil {
			return portErr(err)
		}
		return portErr(s.settings.RunTenant(ctx, next.TenantID, func(tx *sql.Tx) error {
			if err := s.settings.SaveRetention(ctx, tx, next); err != nil {
				return err
			}
			return s.Record(ctx, tx, ev)
		}))
	})
}

func (s *AuditService) retentionEvent(actorID string, previous, next contracts.RetentionSetting) (contracts.AuditEvent, error) {
	id, err := s.rt.IDs.NewID()
	data := contracts.EventData{
		Actor:    contracts.Actor{SubjectID: actorID, TenantID: next.TenantID},
		Action:   contracts.Action{Verb: contracts.VerbRetentionChanged, Service: contracts.FeatureName},
		Target:   contracts.TargetResource{Type: contracts.TargetRetention, ResourceID: next.TenantID, TenantID: next.TenantID},
		Outcome:  contracts.Outcome{Status: contracts.OutcomeSuccess},
		Category: contracts.CategoryWorkspace, Sensitive: true,
		After: map[string]any{contracts.FieldRetentionDays: next.Days},
	}
	if previous.Version > 0 {
		data.Before = map[string]any{contracts.FieldRetentionDays: previous.Days}
	}
	return contracts.AuditEvent{
		ID: id, Source: contracts.FeatureName, Type: contracts.FeatureName + ".audit." + contracts.VerbRetentionChanged + ".v1",
		Time: s.rt.Clock.Now(), TenantID: next.TenantID, Data: data,
	}, err
}

func (s *AuditService) recordOwnTx(ctx context.Context, ev contracts.AuditEvent) error {
	if s.settings == nil {
		return contracts.ErrStoreDisabled
	}
	return s.settings.RunTenant(ctx, ev.TenantID, func(tx *sql.Tx) error { return s.Record(ctx, tx, ev) })
}

func (s *AuditService) Export(ctx context.Context, actorID string, q contracts.ListQuery, format string) (out []contracts.AuditEvent, err error) {
	err = s.observe(ctx, contracts.OpExport, func(ctx context.Context) error {
		if out, err = s.store.List(ctx, q); err != nil {
			return portErr(err)
		}
		id, err := s.rt.IDs.NewID()
		if err != nil {
			return portErr(err)
		}
		rows := len(out)
		if rows == q.Limit {
			rows--
		}
		ev := contracts.AuditEvent{
			ID: id, Source: contracts.FeatureName, Type: contracts.FeatureName + ".audit." + contracts.VerbExported + ".v1",
			Time: s.rt.Clock.Now(), TenantID: q.TenantID,
			Data: contracts.EventData{
				Actor:    contracts.Actor{SubjectID: actorID, TenantID: q.TenantID},
				Action:   contracts.Action{Verb: contracts.VerbExported, Service: contracts.FeatureName},
				Target:   contracts.TargetResource{Type: contracts.TargetExport, ResourceID: q.TenantID, TenantID: q.TenantID},
				Outcome:  contracts.Outcome{Status: contracts.OutcomeSuccess},
				Category: contracts.CategorySecurity, Sensitive: true,
				After: map[string]any{contracts.QueryParamFormat: format, "rows": rows,
					contracts.QueryParamCategory: q.Category, contracts.QueryParamSensitive: q.SensitiveOnly},
			},
		}
		return portErr(s.recordOwnTx(ctx, ev))
	})
	return out, err
}
