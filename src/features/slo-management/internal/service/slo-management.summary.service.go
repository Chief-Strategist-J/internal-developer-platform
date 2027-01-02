/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ERROR BUDGET SUMMARY SERVICE (V.3 role 10, BR-SLO-01..05)

 1. Role:
    - Folds definition, evaluations, freeze, scorecard and incident into the budget card.
 2. Invariants:
    - The freeze is the same row the budget gate reads. Zero inline comments below this header.
*/
package service

import (
	"context"
	"errors"
	"time"

	"internal-developer-platform/src/features/slo-management/internal/contracts"
	"internal-developer-platform/src/shared/kernel"
)

const ppm = 1_000_000

func portNotFound(err error) bool {
	var pe *kernel.PortError
	return errors.As(err, &pe) && pe.Kind == kernel.PortErrorNotFound
}

func (s *SLOManagementService) BudgetSummary(ctx context.Context, tenantID, sloID string, incidents contracts.IncidentLookup) (contracts.BudgetSummary, error) {
	slo, err := s.GetSLODefinition(ctx, tenantID, sloID)
	if err != nil {
		return contracts.BudgetSummary{}, err
	}
	now := s.deps.Clock.NowUTC()
	out := contracts.BudgetSummary{AsOf: now, SLOID: slo.ID, ServiceName: slo.ServiceName, Name: slo.Name, TargetPpm: slo.TargetPpm,
		WindowDays: slo.WindowDays, MinTrafficFloor: slo.MinTrafficFloor, PreviousMonth: now.AddDate(0, 0, 1-now.Day()).AddDate(0, -1, 0).Format("2006-01"),
		TotalBudgetMs: int64(slo.WindowDays) * (24 * time.Hour).Milliseconds() * (ppm - slo.TargetPpm) / ppm}
	if err = s.fillEvaluation(ctx, tenantID, &out); err != nil {
		return out, err
	}
	if err = s.fillFreeze(ctx, tenantID, &out); err != nil {
		return out, err
	}
	out.Incident, err = incidents.ServiceIncident(ctx, tenantID, slo.ServiceName)
	return out, err
}

func (s *SLOManagementService) fillEvaluation(ctx context.Context, tenantID string, out *contracts.BudgetSummary) error {
	latest, err := s.deps.Repo.GetLatestEvaluationBySLO(ctx, tenantID, out.SLOID)
	if portNotFound(err) || (err == nil && latest == nil) {
		return nil
	}
	if err != nil {
		return mapPortErr(err)
	}
	remaining := out.TotalBudgetMs * latest.RemainingBudgetPpm / ppm
	banner := string(latest.BurnClassification)
	out.RemainingMs, out.AvailabilityPpm, out.Banner, out.EvaluatedAt = &remaining, &latest.SLIPpm, &banner, &latest.EvaluatedAt
	out.BurnRate1hMilli, out.BurnRate6hMilli = &latest.Long1hBurnMilli, &latest.Long6hBurnMilli
	if err = s.fillBaseline(ctx, tenantID, out); err != nil {
		return err
	}
	base, err := s.deps.Repo.GetEvaluationBefore(ctx, tenantID, out.SLOID, out.AsOf.Truncate(24*time.Hour))
	if err != nil || base == nil {
		return mapPortErr(err)
	}
	atMidnight := out.TotalBudgetMs * base.RemainingBudgetPpm / ppm
	before, today := out.TotalBudgetMs-atMidnight, atMidnight-remaining
	out.UsedBeforeTodayMs, out.UsedTodayMs = &before, &today
	return nil
}

func (s *SLOManagementService) fillBaseline(ctx context.Context, tenantID string, out *contracts.BudgetSummary) error {
	card, err := s.deps.Repo.GetScorecardByMonth(ctx, tenantID, out.PreviousMonth)
	if err != nil || card == nil {
		return mapPortErr(err)
	}
	for _, entry := range card.Entries {
		if entry.SLOID == out.SLOID {
			delta := *out.AvailabilityPpm - entry.AchievedSLIPpm
			out.AvailabilityDeltaPpm = &delta
		}
	}
	return nil
}

func (s *SLOManagementService) fillFreeze(ctx context.Context, tenantID string, out *contracts.BudgetSummary) error {
	freeze, err := s.deps.Repo.GetActiveFreezeBySLO(ctx, tenantID, out.SLOID)
	if portNotFound(err) || (err == nil && freeze == nil) {
		return nil
	}
	if err != nil {
		return mapPortErr(err)
	}
	banner := contracts.BannerFrozen
	out.Banner = &banner
	return nil
}
