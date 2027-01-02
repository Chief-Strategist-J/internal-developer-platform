/*
ALGORITHM & ARCHITECTURE BLUEPRINT: RELIABILITY OVERVIEW TYPES (V.3 role 07, BR-VIEW, BR-SVC)

 1. Role:
    - Saved views and the service status rollup of the reliability overview.
 2. Invariants:
    - Unknown values are null, never zero (BR-SW-01). Zero inline comments below this header.
*/
package contracts

import "time"

const (
	RouteOverviewViews         = "/api/v1/observability/views"
	RouteOverviewView          = RouteOverviewViews + "/{id}"
	RouteOverviewServiceStatus = "/api/v1/observability/overview/service-status"

	ViewScopePrivate = "private"
	ViewScopeTenant  = "tenant"
	KindSavedView    = "saved_view"

	ServiceDown        = "DOWN"
	ServiceDegraded    = "DEGRADED"
	ServiceUnknown     = "UNKNOWN"
	ServiceOperational = "OPERATIONAL"

	MsgViewOwnerOnly = "only the owner changes or deletes a private saved view"
	MsgViewAdminOnly = "only a tenant admin creates or changes a tenant saved view"
	MsgViewLimit     = "the saved view limit is reached; delete a view first"
	MsgPinnedLimit   = "too many pinned cards"
	MsgViewNotFound  = "the saved view was not found"
	MsgViewInvalid   = "a view needs a name, scope private or tenant and timeRange 1h, 6h, 24h, 7d or 30d"
)

type SavedViewSpec struct {
	Name        string   `json:"name"`
	Scope       string   `json:"scope"`
	Environment string   `json:"environment"`
	Cluster     string   `json:"cluster"`
	ServiceIDs  []string `json:"serviceIds"`
	TimeRange   string   `json:"timeRange"`
	PinnedCards []string `json:"pinnedCards"`
}

type SavedView struct {
	ID      string `json:"id"`
	OwnerID string `json:"ownerId"`
	SavedViewSpec
	Version   int64     `json:"version"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type ServiceSample struct {
	Name              string
	Samples           int
	FailedSamples     int
	P95Ms             *float64
	LastCheckedAt     *time.Time
	PeriodSeconds     int
	DegradedLatencyMs *int
	Failing           bool
}

type ServiceStatus struct {
	Name                 string     `json:"name"`
	State                string     `json:"state"`
	P95Ms                *float64   `json:"p95Ms"`
	ThresholdMs          *int       `json:"thresholdMs"`
	Samples              int        `json:"samples"`
	FailedSamples        int        `json:"failedSamples"`
	LastCheckedAt        *time.Time `json:"lastCheckedAt"`
	CheckIntervalSeconds int        `json:"checkIntervalSeconds"`
	Stale                bool       `json:"stale"`
}

type ServiceStatusReport struct {
	AsOf                 time.Time       `json:"asOf"`
	WindowSeconds        int             `json:"windowSeconds"`
	CheckIntervalSeconds *int            `json:"checkIntervalSeconds"`
	Total                int             `json:"total"`
	Operational          int             `json:"operational"`
	Services             []ServiceStatus `json:"services"`
}
