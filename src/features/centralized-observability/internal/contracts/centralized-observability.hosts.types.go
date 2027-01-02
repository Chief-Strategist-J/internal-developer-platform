/*
ALGORITHM & ARCHITECTURE BLUEPRINT: HOT HOSTS TYPES (V.3 role 07, BR-HOST-01..04)

 1. Role:
    - The ranked hosts of the reliability overview.
 2. Invariants:
    - A host without telemetry is counted, never drawn as 0. Zero inline comments below this header.
*/
package contracts

import "time"

const RouteOverviewHotHosts = "/api/v1/observability/overview/hot-hosts"

type RegisteredHost struct{ ID, Name, Host string }

type HostLoad struct {
	Instance      string   `json:"instance"`
	Name          string   `json:"name"`
	ServerID      *string  `json:"serverId"`
	Zone          *string  `json:"zone"`
	CPUPercent    float64  `json:"cpuPercent"`
	MemoryPercent *float64 `json:"memoryPercent"`
	AboveAlert    bool     `json:"aboveAlert"`
}

type HotHostsReport struct {
	AsOf           time.Time  `json:"asOf"`
	AlertPercent   int        `json:"alertPercent"`
	TotalHosts     int        `json:"totalHosts"`
	AboveCount     int        `json:"aboveCount"`
	WithoutMetrics int        `json:"withoutMetrics"`
	Hosts          []HostLoad `json:"hosts"`
}
