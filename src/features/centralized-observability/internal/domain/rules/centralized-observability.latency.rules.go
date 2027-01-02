/*
ALGORITHM & ARCHITECTURE BLUEPRINT: LATENCY CHART RULES (V.3 role 09, BR-LAT-01, BR-LAT-02)

 1. Role:
    - The range to step mapping, the bucket grid and the prior window comparison.
 2. Invariants:
    - Gaps stay null; without a prior value there is no delta. Zero inline comments below this header.
*/
package rules

import (
	"math"
	"slices"
	"time"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
)

var rangeDurations = map[string]time.Duration{"1h": time.Hour, "6h": 6 * time.Hour, "24h": 24 * time.Hour, "7d": 7 * 24 * time.Hour, "30d": 30 * 24 * time.Hour}

func RangeDuration(name string) (time.Duration, bool) {
	d, ok := rangeDurations[name]
	return d, ok
}

// LatencyStep keeps the point count of the default lookback at the default step for every range.
func LatencyStep(window, lookback time.Duration, defaultStep, maxStep int) int {
	step := int(int64(window) * int64(defaultStep) / int64(lookback))
	return min(max(step, defaultStep), maxStep)
}

// LatencyGrid places the p50, p95 and p99 series, keyed by unix second, on the buckets of (from, to].
func LatencyGrid(from, to time.Time, step int, series [3]map[int64]float64) []contracts.LatencyPoint {
	out := []contracts.LatencyPoint{}
	for at := from.Unix() + int64(step); at <= to.Unix(); at += int64(step) {
		point := contracts.LatencyPoint{At: time.Unix(at, 0).UTC()}
		for i, dst := range []**float64{&point.P50, &point.P95, &point.P99} {
			if v, ok := series[i][at]; ok && !math.IsNaN(v) && !math.IsInf(v, 0) {
				*dst = &v
			}
		}
		out = append(out, point)
	}
	return out
}

func medianBetween(series map[int64]float64, after, upTo int64) *float64 {
	values := []float64{}
	for at, v := range series {
		if at > after && at <= upTo && !math.IsNaN(v) && !math.IsInf(v, 0) {
			values = append(values, v)
		}
	}
	if len(values) == 0 {
		return nil
	}
	slices.Sort(values)
	mid := (values[(len(values)-1)/2] + values[len(values)/2]) / 2
	return &mid
}

func CompareP95(p95 map[int64]float64, from, to time.Time) (current, previous, deltaPercent *float64) {
	prior := from.Add(-to.Sub(from))
	current, previous = medianBetween(p95, from.Unix(), to.Unix()), medianBetween(p95, prior.Unix(), from.Unix())
	if current != nil && previous != nil && *previous > 0 {
		delta := 100 * (*current - *previous) / *previous
		deltaPercent = &delta
	}
	return current, previous, deltaPercent
}
