/*
ALGORITHM & ARCHITECTURE BLUEPRINT: RELIABILITY OVERVIEW RULES (V.3 role 09, BR-SVC-01, BR-SVC-02, BR-SW-04, BR-SW-07)

 1. Role:
    - Validates saved views and classifies the service rollup.
 2. Invariants:
    - Priority is DOWN, DEGRADED, UNKNOWN, OPERATIONAL. Zero inline comments below this header.
*/
package rules

import (
	"slices"
	"strings"
	"time"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

var viewRanges = []string{"1h", "6h", "24h", "7d", "30d"}

func CheckView(v contracts.SavedViewSpec) error {
	named := v.Name != "" && v.Name == strings.TrimSpace(v.Name)
	scoped := v.Scope == contracts.ViewScopePrivate || v.Scope == contracts.ViewScopeTenant
	if !named || !scoped || !slices.Contains(viewRanges, v.TimeRange) {
		return sharedErrors.NewValidationError(contracts.MsgViewInvalid)
	}
	return nil
}

// CheckViewWrite lets tenant admins write tenant views and owners write their private ones.
func CheckViewWrite(scope, ownerID, actorID string, admin bool) error {
	if scope == contracts.ViewScopeTenant {
		if !admin {
			return sharedErrors.NewForbiddenError(contracts.MsgViewAdminOnly)
		}
		return nil
	}
	if ownerID != actorID {
		return sharedErrors.NewForbiddenError(contracts.MsgViewOwnerOnly)
	}
	return nil
}

var serviceRank = map[string]int{contracts.ServiceDown: 0, contracts.ServiceDegraded: 1, contracts.ServiceUnknown: 2, contracts.ServiceOperational: 3}

func ClassifyService(s contracts.ServiceSample, threshold *int, now time.Time) contracts.ServiceStatus {
	out := contracts.ServiceStatus{Name: s.Name, State: contracts.ServiceOperational, P95Ms: s.P95Ms, ThresholdMs: threshold,
		Samples: s.Samples, FailedSamples: s.FailedSamples, LastCheckedAt: s.LastCheckedAt, CheckIntervalSeconds: s.PeriodSeconds}
	out.Stale = s.LastCheckedAt == nil || now.Sub(*s.LastCheckedAt) > 2*time.Duration(s.PeriodSeconds)*time.Second
	switch {
	case s.Failing:
		out.State = contracts.ServiceDown
	case s.Samples == 0:
		out.State = contracts.ServiceUnknown
	case threshold != nil && s.P95Ms != nil && *s.P95Ms > float64(*threshold):
		out.State = contracts.ServiceDegraded
	}
	return out
}

func SortWorstFirst(services []contracts.ServiceStatus) {
	slices.SortStableFunc(services, func(a, b contracts.ServiceStatus) int {
		if d := serviceRank[a.State] - serviceRank[b.State]; d != 0 {
			return d
		}
		return strings.Compare(a.Name, b.Name)
	})
}
