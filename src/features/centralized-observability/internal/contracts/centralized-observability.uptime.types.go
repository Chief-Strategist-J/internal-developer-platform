/*
ALGORITHM & ARCHITECTURE BLUEPRINT: OVERVIEW SETTINGS AND UPTIME TYPES (V.3 role 07, BR-UPT-01..05)

 1. Role:
    - Tenant overview settings and the daily uptime bars.
 2. Invariants:
    - A day without checks is NO_DATA and leaves the uptime denominator. Zero inline comments below this header.
*/
package contracts

import "time"

const (
	RouteOverviewSettings = "/api/v1/observability/overview/settings"
	RouteOverviewUptime   = "/api/v1/observability/overview/uptime"

	DayDown   = "DOWN"
	DaySlow   = "SLOW"
	DayUp     = "UP"
	DayNoData = "NO_DATA"

	MsgSettingsInvalid = "settings are out of range"
	MsgDaysInvalid     = "days must be between 1 and the configured window"
)

type OverviewSettings struct {
	HostAlertPercent      *int `json:"hostAlertPercent"`
	HostTopN              *int `json:"hostTopN"`
	SlowRatioPercent      *int `json:"slowRatioPercent"`
	RegionDegradedPercent *int `json:"regionDegradedPercent"`
}

type OverviewDefaults struct {
	HostAlertPercent      int
	HostTopN              int
	RegionDegradedPercent int
	UptimeDays            int
	UptimeDownSeconds     int
}

func (d OverviewDefaults) Complete() bool {
	return d.HostAlertPercent > 0 && d.HostTopN > 0 && d.RegionDegradedPercent > 0 && d.UptimeDays > 0 && d.UptimeDownSeconds > 0
}

type SLOThreshold struct {
	TenantID string `json:"tenant_id"`
	Service  string `json:"service"`
	Ms       int    `json:"ms"`
}

type UptimeRow struct {
	Service         string
	Day             time.Time
	TotalChecks     int
	FailedChecks    int
	SlowChecks      int
	DowntimeSeconds int
	P95Ms           *float64
}

type UptimeDay struct {
	Date            string   `json:"date"`
	Status          string   `json:"status"`
	TotalChecks     int      `json:"totalChecks"`
	FailedChecks    int      `json:"failedChecks"`
	DowntimeSeconds int      `json:"downtimeSeconds"`
	P95Ms           *float64 `json:"p95Ms"`
}

type UptimeService struct {
	Name          string      `json:"name"`
	UptimePercent *float64    `json:"uptimePercent"`
	ObservedDays  int         `json:"observedDays"`
	Days          []UptimeDay `json:"days"`
}

type UptimeReport struct {
	AsOf     time.Time       `json:"asOf"`
	Days     int             `json:"days"`
	DownDays int             `json:"downDays"`
	Services []UptimeService `json:"services"`
}
