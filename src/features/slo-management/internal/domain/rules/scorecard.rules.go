/*
ALGORITHM & ARCHITECTURE BLUEPRINT: MONTHLY RELIABILITY SCORECARD RULES (TIER 4)

 1. Role:
    - Classifies each service SLO as GREEN (AchievedSLIPpm >= TargetPpm) or RED (AchievedSLIPpm < TargetPpm,
      mandating reliability sprint allocation) and validates YYYY-MM period format.
 2. Invariants:
    - Pure domain rules: zero I/O, <= 30 non-blank lines, <= 5 params, zero inline comments.
*/
package rules

import (
	"regexp"

	"internal-developer-platform/src/features/slo-management/internal/contracts"
)

var periodMonthPattern = regexp.MustCompile(`^[0-9]{4}-(0[1-9]|1[0-2])$`)

func ValidatePeriodMonth(periodMonth string) error {
	if !periodMonthPattern.MatchString(periodMonth) {
		return contracts.NewDomainError(contracts.DomainErrValidation, "SLO-SC-01", "periodMonth must match YYYY-MM")
	}
	return nil
}

func ClassifyScorecardEntry(
	slo contracts.SLODefinition,
	achievedSLIPpm int64,
	remainingBudgetPpm int64,
) contracts.ScorecardEntry {
	met := achievedSLIPpm >= slo.TargetPpm
	rating := contracts.ScorecardRatingRed
	if met {
		rating = contracts.ScorecardRatingGreen
	}
	return contracts.ScorecardEntry{
		SLOID:                     slo.ID,
		ServiceName:               slo.ServiceName,
		SLOName:                   slo.Name,
		TargetPpm:                 slo.TargetPpm,
		AchievedSLIPpm:            achievedSLIPpm,
		RemainingBudgetPpm:        remainingBudgetPpm,
		Rating:                    rating,
		ReliabilitySprintRequired: !met,
	}
}
