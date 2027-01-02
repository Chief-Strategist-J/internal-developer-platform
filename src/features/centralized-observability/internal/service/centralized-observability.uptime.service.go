/*
ALGORITHM & ARCHITECTURE BLUEPRINT: OVERVIEW SETTINGS AND UPTIME SERVICE (V.3 role 10, BR-UPT-01..05)

 1. Role:
    - Effective tenant settings, the uptime bars and the worker rollup.
 2. Invariants:
    - The first rollup of a process backfills every raw result; later ones redo yesterday and today.
    - Rollups are never deleted. Zero inline comments below this header.
*/
package service

import (
	"context"
	"slices"
	"time"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/features/centralized-observability/internal/domain/rules"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func midnight(t time.Time) time.Time { return t.UTC().Truncate(24 * time.Hour) }

func (s *OperationsService) Maintain(ctx context.Context) error {
	if err := s.AdoptApplicationChecks(ctx); err != nil {
		return err
	}
	if err := s.AdoptServerChecks(ctx); err != nil {
		return err
	}
	return s.RollupUptime(ctx)
}

func (s *OperationsService) RollupUptime(ctx context.Context) error {
	since := time.Time{}
	if s.backfilled.Load() {
		since = midnight(time.Now()).AddDate(0, 0, -1)
	}
	services, err := s.d.Store.CheckedServices(ctx, since)
	if err != nil {
		return err
	}
	for i := range services {
		if services[i].Ms, err = s.d.Thresholds.LatencyThresholdMs(ctx, services[i].TenantID, services[i].Service); err != nil {
			return err
		}
	}
	slo := slices.DeleteFunc(services, func(t contracts.SLOThreshold) bool { return t.Ms <= 0 })
	if err := s.d.Store.RollupUptime(ctx, since, slo); err != nil {
		return err
	}
	s.backfilled.Store(true)
	return nil
}

func (s *OperationsService) OverviewSettings(ctx context.Context, tenantID string) (contracts.OverviewSettings, error) {
	out, err := s.d.Store.Settings(ctx, tenantID)
	if err != nil {
		return out, err
	}
	defaults := s.d.Settings.Overview
	if out.HostAlertPercent == nil {
		out.HostAlertPercent = &defaults.HostAlertPercent
	}
	if out.HostTopN == nil {
		out.HostTopN = &defaults.HostTopN
	}
	if out.RegionDegradedPercent == nil {
		out.RegionDegradedPercent = &defaults.RegionDegradedPercent
	}
	return out, nil
}

func outOfRange(v *int, high int) bool { return v != nil && (*v < 1 || (high > 0 && *v > high)) }

func (s *OperationsService) SaveOverviewSettings(ctx context.Context, who Actor, in contracts.OverviewSettings) (contracts.OverviewSettings, error) {
	if outOfRange(in.HostAlertPercent, 100) || outOfRange(in.HostTopN, 0) || outOfRange(in.SlowRatioPercent, 100) || outOfRange(in.RegionDegradedPercent, 0) {
		return in, sharedErrors.NewValidationError(contracts.MsgSettingsInvalid)
	}
	if err := s.audit(ctx, who, "overview_settings_update_requested", "overview_settings", who.TenantID); err != nil {
		return in, err
	}
	if err := s.d.Store.SaveSettings(ctx, who.TenantID, in); err != nil {
		return in, err
	}
	return s.OverviewSettings(ctx, who.TenantID)
}

func (s *OperationsService) Uptime(ctx context.Context, tenantID string, days int) (contracts.UptimeReport, error) {
	defaults, now := s.d.Settings.Overview, time.Now().UTC()
	report := contracts.UptimeReport{AsOf: now, Days: days}
	if days < 1 || days > defaults.UptimeDays {
		return report, sharedErrors.NewValidationError(contracts.MsgDaysInvalid)
	}
	settings, err := s.d.Store.Settings(ctx, tenantID)
	if err != nil {
		return report, err
	}
	window := rules.UptimeWindow{From: midnight(now).AddDate(0, 0, 1-days), Days: days,
		DownSeconds: defaults.UptimeDownSeconds, SlowPercent: settings.SlowRatioPercent}
	rows, err := s.d.Store.Uptime(ctx, tenantID, window.From)
	if err != nil {
		return report, err
	}
	report.Services, report.DownDays = rules.Uptime(rows, window)
	return report, nil
}
