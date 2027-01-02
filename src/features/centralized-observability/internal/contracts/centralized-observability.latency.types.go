/*
ALGORITHM & ARCHITECTURE BLUEPRINT: LATENCY CHART TYPES (V.3 role 07, BR-LAT-01..05)

 1. Role:
    - Mesh latency quantiles of the reliability overview against the prior equal window.
 2. Invariants:
    - A bucket without samples is null, never zero. Zero inline comments below this header.
*/
package contracts

import "time"

const (
	RouteOverviewLatency = "/api/v1/observability/overview/latency"
	MsgRangeInvalid      = "range must be 1h, 6h, 24h, 7d or 30d"
)

type LatencyPoint struct {
	At  time.Time `json:"at"`
	P50 *float64  `json:"p50Ms"`
	P95 *float64  `json:"p95Ms"`
	P99 *float64  `json:"p99Ms"`
}

type LatencyReport struct {
	AsOf             time.Time      `json:"asOf"`
	Range            string         `json:"range"`
	ServiceName      string         `json:"serviceName"`
	StepSeconds      int            `json:"stepSeconds"`
	Points           []LatencyPoint `json:"points"`
	MedianP95        *float64       `json:"medianP95Ms"`
	PreviousP95      *float64       `json:"previousMedianP95Ms"`
	DeltaPercent     *float64       `json:"deltaPercent"`
	ThresholdMs      *int           `json:"thresholdMs"`
	Changes          []Change       `json:"changes"`
	ChangesAvailable bool           `json:"changesAvailable"`
}
