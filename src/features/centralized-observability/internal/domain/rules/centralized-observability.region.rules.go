/*
ALGORITHM & ARCHITECTURE BLUEPRINT: PROBE REGION RULES (V.3 role 09, BR-REG-01, BR-REG-03, BR-REG-04)

 1. Role:
    - Validates a region and classifies its latency against its own baseline.
 2. Invariants:
    - Silent for more than two probe intervals is OFFLINE; without samples UNKNOWN. Zero inline comments below this header.
*/
package rules

import (
	"net/url"
	"strings"
	"time"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func CheckRegion(spec contracts.ProbeRegionSpec) error {
	endpoint, err := url.Parse(spec.EndpointURL)
	valid := err == nil && endpoint.Scheme == "https" && endpoint.Host != "" && endpoint.User == nil
	named := strings.TrimSpace(spec.Code) != "" && strings.TrimSpace(spec.Label) != "" && spec.Secret != ""
	placed := spec.Lat >= -90 && spec.Lat <= 90 && spec.Lon >= -180 && spec.Lon <= 180
	if !valid || !named || !placed {
		return sharedErrors.NewValidationError(contracts.MsgRegionInvalid)
	}
	return nil
}

func ClassifyRegion(s contracts.RegionSample, degradedPercent int, now time.Time) contracts.RegionStatus {
	out := contracts.RegionStatus{ID: s.ID, Code: s.Code, Label: s.Label, Lat: s.Lat, Lon: s.Lon, State: contracts.RegionUnknown,
		MedianMs: s.HourMedianMs, BaselineMs: s.WeekMedianMs, LastSeenAt: s.LastSeenAt}
	silent := s.LastSeenAt == nil || s.PeriodSecond == nil || now.Sub(*s.LastSeenAt) > contracts.RegionStaleIntervals*time.Duration(*s.PeriodSecond)*time.Second
	if silent {
		out.State = contracts.RegionOffline
		return out
	}
	if s.HourMedianMs == nil || s.WeekMedianMs == nil || *s.WeekMedianMs <= 0 {
		return out
	}
	delta := 100 * (*s.HourMedianMs - *s.WeekMedianMs) / *s.WeekMedianMs
	out.DeltaPercent, out.State = &delta, contracts.RegionOK
	if delta > float64(degradedPercent) {
		out.State = contracts.RegionDegraded
	}
	return out
}
