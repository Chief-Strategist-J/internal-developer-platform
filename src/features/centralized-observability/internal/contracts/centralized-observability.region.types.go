/*
ALGORITHM & ARCHITECTURE BLUEPRINT: PROBE REGION TYPES (V.3 role 07, BR-REG-01..05)

 1. Role:
    - Tenant probe regions, the runner wire format and the region summary.
 2. Invariants:
    - The secret is write only; a silent region is OFFLINE, never healthy. Zero inline comments below this header.
*/
package contracts

import "regexp"

import "time"

const (
	RouteProbeRegions    = "/api/v1/observability/probe-regions"
	RouteProbeRegion     = RouteProbeRegions + "/{id}"
	RouteOverviewRegions = "/api/v1/observability/overview/regions"
	ProbeRunnerPath      = "/probe"

	RegionBaselineWindow = 7 * 24 * time.Hour
	RegionRecentWindow   = time.Hour
	RegionStaleIntervals = 2

	RegionOK       = "OK"
	RegionDegraded = "DEGRADED"
	RegionOffline  = "OFFLINE"
	RegionUnknown  = "UNKNOWN"

	KindProbeRegion      = "probe_region"
	RegionPublicIDPrefix = "opr_"

	MsgProbeSecret   = "the runner secret is missing or wrong"
	MsgProbeRequest  = "a probe needs type http or tcp, a target and a positive timeoutSeconds"
	MsgRegionInvalid = "a region needs a code, label, latitude, longitude, https endpoint URL and secret"
	MsgRegionExists  = "a region with this code exists"
	MsgRegionLimit   = "the region limit is reached; delete a region first"
)

type ProbeRegionSpec struct {
	Code        string  `json:"code"`
	Label       string  `json:"label"`
	Lat         float64 `json:"lat"`
	Lon         float64 `json:"lon"`
	EndpointURL string  `json:"endpointUrl"`
	Secret      string  `json:"secret,omitempty"`
}

type ProbeRegion struct {
	ID string `json:"id"`
	ProbeRegionSpec
	SecretRef  string     `json:"-"`
	LastSeenAt *time.Time `json:"lastSeenAt"`
	Version    int64      `json:"version"`
}

type ProbeRequest struct {
	Type           string `json:"type"`
	Target         string `json:"target"`
	TimeoutSeconds int    `json:"timeoutSeconds"`
}

type ProbeResponse struct {
	Success         bool    `json:"success"`
	DurationSeconds float64 `json:"durationSeconds"`
}

type RegionResult struct {
	RegionID  string
	CheckID   string
	At        time.Time
	KeepAfter time.Time
	ProbeResponse
}

type RegionSample struct {
	ProbeRegion
	HourMedianMs *float64
	WeekMedianMs *float64
	PeriodSecond *int
}

type RegionStatus struct {
	ID           string     `json:"id"`
	Code         string     `json:"code"`
	Label        string     `json:"label"`
	Lat          float64    `json:"lat"`
	Lon          float64    `json:"lon"`
	State        string     `json:"state"`
	MedianMs     *float64   `json:"medianMs"`
	BaselineMs   *float64   `json:"baselineMs"`
	DeltaPercent *float64   `json:"deltaPercent"`
	LastSeenAt   *time.Time `json:"lastSeenAt"`
}

type RegionReport struct {
	AsOf            time.Time      `json:"asOf"`
	DegradedPercent int            `json:"degradedPercent"`
	Regions         []RegionStatus `json:"regions"`
}

var ProbeHTTPTarget = regexp.MustCompile(`^https?://(\[[0-9A-Fa-f:.]+\]|[A-Za-z0-9._-]+)(:[0-9]{1,5})?([/?#][^\s]*)?$`)
