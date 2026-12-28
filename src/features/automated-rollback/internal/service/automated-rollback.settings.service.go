/*
ALGORITHM & ARCHITECTURE BLUEPRINT: AUTOMATED ROLLBACK SETTINGS, OUTCOME & RELAY SERVICE (V.3 role 06, OB v4.0)

1. Purpose:
   - Resolves the effective per-tenant policy (ConfigMap defaults overlaid with the tenant override layer),
     serves/updates settings, records the false_positive outcome, and relays the transactional outbox.
2. Invariants:
   - The merged policy is validated by policyError (the startup validation); invalid or out-of-bound
     overrides fail closed; bounds are platform config.
   - Outbox rows are marked published only after a successful publish; no publisher means nothing is marked.
   - Zero inline comments below this header.
*/

package service

import (
	"context"
	"encoding/json"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/automated-rollback/internal/contracts"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	sharederrors "internal-developer-platform/src/shared/errors"
)

type policyCtxKey struct{}

func (s *AutomatedRollbackService) pol(ctx context.Context) contracts.RollbackPolicyConfig {
	if p, ok := ctx.Value(policyCtxKey{}).(contracts.RollbackPolicyConfig); ok {
		return p
	}
	return s.deps.Policy
}

func (s *AutomatedRollbackService) policyFor(ctx context.Context, tenantID string) (context.Context, error) {
	if s.deps.Settings == nil {
		return ctx, nil
	}
	ts, err := s.deps.Settings.GetSettings(ctx, tenantID)
	if err != nil {
		return ctx, err
	}
	if ts == nil {
		return ctx, nil
	}
	eff := contracts.ApplyOverrides(s.deps.Policy, ts.Overrides)
	if pErr := policyError(eff); pErr != nil {
		return ctx, pErr
	}
	return context.WithValue(ctx, policyCtxKey{}, eff), nil
}

func (s *AutomatedRollbackService) GetEffectiveSettings(ctx context.Context, tenantID string) (contracts.EffectiveSettings, error) {
	var out contracts.EffectiveSettings
	err := wrapService(ctx, "get_settings", func(ctx context.Context) error {
		if s.deps.Settings == nil {
			return instrument.Originate("unavailable", sharederrors.NewDownstreamUnavailableError("automated-rollback settings store is not wired"))
		}
		ts, err := s.deps.Settings.GetSettings(ctx, tenantID)
		out = contracts.DescribeEffective(s.deps.Policy, ts)
		return err
	})
	return out, err
}

func (s *AutomatedRollbackService) UpdateSettings(ctx context.Context, in contracts.UpdateSettingsInput) (contracts.EffectiveSettings, error) {
	var out contracts.EffectiveSettings
	err := wrapService(ctx, "update_settings", func(ctx context.Context) error {
		cur, next, err := s.prepareSettingsUpdate(ctx, in)
		if err != nil {
			return err
		}
		saved, sErr := s.deps.Settings.SaveSettings(ctx, next, cur)
		if sErr != nil {
			return sErr
		}
		instrument.AddEvent(ctx, "settings.updated", attribute.Int64("version", saved.Version))
		out = contracts.DescribeEffective(s.deps.Policy, &saved)
		return nil
	})
	return out, err
}

func (s *AutomatedRollbackService) prepareSettingsUpdate(ctx context.Context, in contracts.UpdateSettingsInput) (int64, contracts.TenantSettings, error) {
	var zero contracts.TenantSettings
	if s.deps.Settings == nil {
		return 0, zero, instrument.Originate("unavailable", sharederrors.NewDownstreamUnavailableError("automated-rollback settings store is not wired"))
	}
	if err := s.deps.SettingsBounds.Configured(); err != nil {
		return 0, zero, instrument.Originate("unavailable", err)
	}
	set, drop := splitNulls(in.Settings)
	if err := wrapRoleStep(ctx, "schema", "setting_keys", func(context.Context) error {
		return instrument.Originate("validation", contracts.ValidateSettingKeys(set))
	}); err != nil {
		return 0, zero, err
	}
	cur, err := s.deps.Settings.GetSettings(ctx, in.TenantID)
	if err != nil {
		return 0, zero, err
	}
	var version int64
	if cur != nil {
		version = cur.Version
	}
	if in.IfVersion != version {
		return 0, zero, instrument.Originate("conflict", sharederrors.NewPreconditionFailedError("If-Match does not match the current settings version"))
	}
	merged := mergeOverrides(cur, set, drop, in.Replace)
	if vErr := wrapRoleStep(ctx, "rules", "validate_merged_settings", func(context.Context) error {
		return instrument.Originate("validation", s.validateMerged(merged))
	}); vErr != nil {
		return 0, zero, vErr
	}
	return version, contracts.TenantSettings{TenantID: in.TenantID, Overrides: merged, UpdatedBy: in.ActorID, UpdatedAt: s.deps.NowFunc()}, nil
}

func (s *AutomatedRollbackService) validateMerged(overrides map[string]any) error {
	eff := contracts.ApplyOverrides(s.deps.Policy, overrides)
	if err := policyError(eff); err != nil {
		return sharederrors.NewValidationError("effective rollback policy is invalid", sharederrors.ProblemFieldError{Pointer: "#/settings", Detail: "overrides produce an invalid policy", Rule: "RB-13"})
	}
	return s.deps.SettingsBounds.Check(eff, overrides)
}

func splitNulls(in map[string]any) (map[string]any, []string) {
	set := map[string]any{}
	var drop []string
	for k, v := range in {
		if v == nil {
			drop = append(drop, k)
			continue
		}
		set[k] = v
	}
	return set, drop
}

func mergeOverrides(cur *contracts.TenantSettings, set map[string]any, drop []string, replace bool) map[string]any {
	out := map[string]any{}
	if cur != nil && !replace {
		for k, v := range cur.Overrides {
			out[k] = v
		}
	}
	for k, v := range set {
		out[k] = v
	}
	for _, k := range drop {
		delete(out, k)
	}
	return out
}

func (s *AutomatedRollbackService) MarkFalsePositive(ctx context.Context, in contracts.MarkFalsePositiveInput) (contracts.RollbackEvent, error) {
	var out contracts.RollbackEvent
	err := wrapService(ctx, "mark_false_positive", func(ctx context.Context) error {
		window := s.deps.FalsePositiveWindow
		if window <= 0 {
			return instrument.Originate("unavailable", sharederrors.NewDownstreamUnavailableError("automated-rollback policy not configured: false_positive_window_seconds"))
		}
		ev, err := s.GetRollback(ctx, in.TenantID, in.PublicID)
		if err != nil {
			return err
		}
		if vErr := wrapRoleStep(ctx, "rules", "check_false_positive", func(context.Context) error {
			return instrument.Originate("rejected", s.checkFalsePositive(ev, in, window))
		}); vErr != nil {
			return vErr
		}
		return s.commitFalsePositive(ctx, ev, &out)
	})
	return out, err
}

func (s *AutomatedRollbackService) checkFalsePositive(ev *contracts.RollbackEvent, in contracts.MarkFalsePositiveInput, window time.Duration) error {
	if in.Reason == "" || in.JudgedBy == "" {
		return sharederrors.NewValidationError("reason is required", sharederrors.ProblemFieldError{Pointer: "#/reason", Detail: "must not be empty", Rule: "RB-12"})
	}
	if ev.Outcome != contracts.OutcomeNone {
		return sharederrors.NewConflictError("rollback outcome is already recorded")
	}
	if ev.StableAt == nil || s.deps.NowFunc().Sub(*ev.StableAt) > window {
		return sharederrors.NewRuleViolationError(string(contracts.RuleIDRB12), "rollback can be judged unnecessary only after the abort completed and within the false-positive window")
	}
	return nil
}

func (s *AutomatedRollbackService) commitFalsePositive(ctx context.Context, ev *contracts.RollbackEvent, out *contracts.RollbackEvent) error {
	now := s.deps.NowFunc()
	ev.Outcome, ev.OutcomeAt, ev.UpdatedAt = contracts.OutcomeFalsePositive, &now, now
	if err := s.deps.Repo.UpdateRollbackStatus(ctx, *ev, string(contracts.LedgerEventFalsePositive)); err != nil {
		return err
	}
	ev.Version++
	observability.RecordRollbackOutcome(string(ev.Mode), string(contracts.OutcomeFalsePositive))
	*out = *ev
	return nil
}

func (s *AutomatedRollbackService) RelayOutbox(ctx context.Context, batch int) (int, error) {
	if s.deps.Publisher == nil || s.deps.Outbox == nil {
		return 0, nil
	}
	var relayed int
	err := wrapService(ctx, "relay_outbox", func(ctx context.Context) error {
		var rErr error
		relayed, rErr = s.relayBatch(ctx, batch)
		return rErr
	})
	return relayed, err
}

func (s *AutomatedRollbackService) relayBatch(ctx context.Context, batch int) (int, error) {
	recs, err := s.deps.Outbox.FetchUnpublishedOutbox(ctx, batch)
	if err != nil {
		return 0, err
	}
	relayed := 0
	for _, rec := range recs {
		ok, rErr := s.relayOne(ctx, rec)
		if rErr != nil || !ok {
			return relayed, rErr
		}
		relayed++
	}
	return relayed, nil
}

func (s *AutomatedRollbackService) relayOne(ctx context.Context, rec contracts.OutboxRecord) (bool, error) {
	if pErr := s.publishTraced(ctx, rec); pErr != nil {
		parked, fErr := s.deps.Outbox.RecordOutboxFailure(ctx, rec, s.deps.OutboxMaxAttempts, "publish_failed")
		recovered(ctx, pErr, "outbox_retry_or_park")
		instrument.Log(ctx, observability.LogLevelWarn, "outbox publish failed", observability.String("event_id", rec.ID), observability.String("event_type", rec.EventType), observability.String("error", pErr.Error()))
		return parked, fErr
	}
	return true, s.deps.Outbox.MarkOutboxPublished(ctx, rec)
}

func (s *AutomatedRollbackService) publishTraced(ctx context.Context, rec contracts.OutboxRecord) error {
	origin := envelopeCarrier(rec.Payload)
	if origin == nil {
		instrument.AddEvent(ctx, contracts.EventEnvelopeUnread, attribute.String(contracts.AttrEventID, rec.ID))
	}
	instrument.AddLink(ctx, origin)
	return instrument.ProducerSpan(instrument.ExtractMap(ctx, origin), contracts.SpanOutboxPublish, func(pctx context.Context) error {
		return instrument.FromExternal(s.deps.Publisher.Publish(pctx, rec))
	}, attribute.String(contracts.AttrEventType, rec.EventType), attribute.String(contracts.AttrEventID, rec.ID))
}

func envelopeCarrier(payload []byte) map[string]string {
	var envelope map[string]any
	if err := json.Unmarshal(payload, &envelope); err != nil {
		return nil
	}
	parent, _ := envelope[contracts.OutboxEnvelopeTraceKey].(string)
	state, _ := envelope[contracts.OutboxEnvelopeStateKey].(string)
	return map[string]string{contracts.OutboxEnvelopeTraceKey: parent, contracts.OutboxEnvelopeStateKey: state}
}

func (s *AutomatedRollbackService) waitScaleDownDelay(ctx context.Context) error {
	p := s.pol(ctx)
	if remaining := p.ScaleDownDelay - p.DrainDuration; remaining > 0 {
		return s.deps.Wait(ctx, remaining)
	}
	return nil
}

func approverRoleFromPrincipal(roles []string, required string) string {
	for _, r := range roles {
		if required != "" && r == required {
			return r
		}
	}
	return ""
}
