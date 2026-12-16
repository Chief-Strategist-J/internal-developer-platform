/*
ALGORITHM & ARCHITECTURE BLUEPRINT: MONTHLY EXECUTIVE SCORECARD WORKFLOW (TIER 4)

 1. Role:
    - Aggregates latest SLI evaluations across all tenant services for a YYYY-MM period,
      classifying GREEN (met) vs RED (breached, reliability sprint mandated).
 2. Invariants:
    - Pure domain workflow: zero I/O, zero time.Now(), <= 30 non-blank lines, <= 5 params, zero inline comments.
*/
package workflows

import (
	"time"

	"internal-developer-platform/src/features/slo-management/internal/contracts"
	"internal-developer-platform/src/features/slo-management/internal/domain/rules"
)

type ServiceScorecardInput struct {
	SLO                contracts.SLODefinition
	AchievedSLIPpm     int64
	RemainingBudgetPpm int64
}

type ScorecardPlanInput struct {
	TenantID    string
	PeriodMonth string
	Items       []ServiceScorecardInput
	Now         time.Time
}

func BuildMonthlyScorecardPlan(in ScorecardPlanInput) (contracts.MonthlyScorecard, error) {
	if err := rules.ValidatePeriodMonth(in.PeriodMonth); err != nil {
		return contracts.MonthlyScorecard{}, err
	}
	entries := make([]contracts.ScorecardEntry, 0, len(in.Items))
	metCount, breachedCount := 0, 0
	for _, item := range in.Items {
		entry := rules.ClassifyScorecardEntry(item.SLO, item.AchievedSLIPpm, item.RemainingBudgetPpm)
		entries = append(entries, entry)
		if entry.Rating == contracts.ScorecardRatingGreen {
			metCount++
		} else {
			breachedCount++
		}
	}
	return contracts.MonthlyScorecard{
		TenantID:      in.TenantID,
		PeriodMonth:   in.PeriodMonth,
		ServiceCount:  len(entries),
		MetCount:      metCount,
		BreachedCount: breachedCount,
		Entries:       entries,
		GeneratedAt:   in.Now,
		CreatedAt:     in.Now,
	}, nil
}
