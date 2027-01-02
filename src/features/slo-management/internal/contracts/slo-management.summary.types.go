/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ERROR BUDGET SUMMARY TYPES (V.3 role 07, BR-SLO-01..05)

 1. Role:
    - The error budget card of the reliability overview.
 2. Invariants:
    - Integer milliseconds and parts per million only; unknown is null. Zero inline comments below this header.
*/
package contracts

import (
	"context"
	"time"
)

const (
	SuffixBudgetSummary = "/budget-summary"
	BannerFrozen        = "FROZEN"
)

type IncidentRef struct {
	IncidentID string `json:"incidentId"`
	Severity   string `json:"severity"`
	Title      string `json:"title"`
}

type IncidentLookup interface {
	ServiceIncident(ctx context.Context, tenantID, serviceName string) (*IncidentRef, error)
}

type BudgetSummary struct {
	AsOf                 time.Time    `json:"asOf"`
	SLOID                string       `json:"sloId"`
	ServiceName          string       `json:"serviceName"`
	Name                 string       `json:"name"`
	TargetPpm            int64        `json:"targetPpm"`
	WindowDays           int          `json:"windowDays"`
	TotalBudgetMs        int64        `json:"totalBudgetMs"`
	RemainingMs          *int64       `json:"remainingMs"`
	UsedBeforeTodayMs    *int64       `json:"usedBeforeTodayMs"`
	UsedTodayMs          *int64       `json:"usedTodayMs"`
	AvailabilityPpm      *int64       `json:"availabilityPpm"`
	PreviousMonth        string       `json:"previousMonth"`
	AvailabilityDeltaPpm *int64       `json:"availabilityDeltaPpm"`
	BurnRate1hMilli      *int64       `json:"burnRate1hMilli"`
	BurnRate6hMilli      *int64       `json:"burnRate6hMilli"`
	Banner               *string      `json:"banner"`
	MinTrafficFloor      int64        `json:"minTrafficFloor"`
	EvaluatedAt          *time.Time   `json:"evaluatedAt"`
	Incident             *IncidentRef `json:"incident"`
}
