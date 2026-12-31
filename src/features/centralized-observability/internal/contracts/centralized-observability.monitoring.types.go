/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY MONITORING TYPES (V.3 role 04)

 1. Role:
    - Route patterns, request and response types of /api/v1/monitoring.
 2. Invariants:
    - SourceRequest carries only a catalog operation and allow-listed values; no caller text becomes an upstream path unescaped.
    - Zero inline comments below this header.
*/
package contracts

import (
	"encoding/json"
	"net/url"
	"time"
)

const (
	AlertAuditTarget              = "monitoring_alert"
	RouteMonitoring               = "/api/v1/monitoring"
	RouteMonitoringCatalog        = RouteMonitoring + "/catalog"
	RouteMonitoringSource         = RouteMonitoring + "/sources/{source}/{operation}"
	RouteMonitoringOverview       = RouteMonitoring + "/overview"
	RouteMonitoringIntegrations   = RouteMonitoring + "/integrations"
	RouteMonitoringHealth         = RouteMonitoring + "/integrations/{id}/health"
	RouteMonitoringAlerts         = RouteMonitoring + "/alerts"
	RouteMonitoringAlert          = RouteMonitoring + "/alerts/{id}"
	RouteMonitoringSilence        = RouteMonitoring + "/alerts/{id}/silence"
	RouteMonitoringQuery          = RouteMonitoring + "/query"
	RouteMonitoringAcknowledge    = RouteMonitoring + "/alerts/{id}/acknowledge"
	RouteMonitoringDashboards     = RouteMonitoring + "/dashboards"
	RouteMonitoringTargets        = RouteMonitoring + "/targets"
	RouteMonitoringHostMetrics    = RouteMonitoring + "/hosts/{id}/metrics"
	RouteMonitoringNetworks       = RouteMonitoring + "/networks"
	RouteMonitoringNetworkMetrics = RouteMonitoring + "/networks/{id}/metrics"

	RuleSourceNotConfigured = "SOURCE_NOT_CONFIGURED"
	RuleSourceRejected      = "SOURCE_REJECTED_REQUEST"

	HealthHealthy   = "HEALTHY"
	HealthUnhealthy = "UNHEALTHY"
	HealthUnknown   = "UNKNOWN"

	MsgUnknownOperation = "monitoring operation not found"
	MsgUnknownSource    = "monitoring source not found"
	MsgAlertNotFound    = "alert not found"
	MsgSourceRejected   = "the source rejected the request"
	MsgSourceNotFound   = "the source has no such object"
	MsgSourceUnreadable = "the source response is not readable"
)

type MonitoringParam struct {
	Name     string `json:"name"`
	Required bool   `json:"required"`
}

type MonitoringOperation struct {
	ID         string            `json:"id"`
	Source     string            `json:"source"`
	Group      string            `json:"group"`
	Title      string            `json:"title"`
	Method     string            `json:"method"`
	Path       string            `json:"path"`
	Params     []MonitoringParam `json:"params"`
	Configured bool              `json:"configured"`
	Upstream   string            `json:"-"`
}

type SourceRequest struct {
	Method string
	Path   string
	Query  url.Values
	Body   []byte

	Headers map[string]string
}

type SourceResponse struct {
	ContentType string          `json:"contentType"`
	Body        json.RawMessage `json:"body"`
}

type SourceStatus struct {
	Source     string `json:"source"`
	Configured bool   `json:"configured"`
}

type SourceHealth struct {
	Source     string `json:"source"`
	Configured bool   `json:"configured"`
	Status     string `json:"status"`
}

type MonitoringOverview struct {
	Integrations []SourceStatus `json:"integrations"`
	ActiveAlerts *int           `json:"activeAlerts"`
	TargetsUp    *int           `json:"targetsUp"`
	TargetsDown  *int           `json:"targetsDown"`
}

type MonitoringAlert struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Severity    string            `json:"severity"`
	State       string            `json:"state"`
	StartsAt    time.Time         `json:"startsAt"`
	Labels      map[string]string `json:"labels"`
	Annotations map[string]string `json:"annotations"`

	Acknowledgement *AlertAcknowledgement `json:"acknowledgement,omitempty"`
}

type AlertAcknowledgement struct {
	AlertID        string    `json:"-"`
	StartsAt       time.Time `json:"-"`
	AcknowledgedBy string    `json:"acknowledgedBy"`
	Comment        string    `json:"comment"`
	AcknowledgedAt time.Time `json:"acknowledgedAt"`
}

type AcknowledgeRequest struct {
	Comment string `json:"comment"`
}

type MonitoringDashboard struct {
	UID    string   `json:"uid"`
	Title  string   `json:"title"`
	URL    string   `json:"url"`
	Folder string   `json:"folderTitle"`
	Tags   []string `json:"tags"`
}

type MonitoringTarget struct {
	Job        string    `json:"job"`
	Instance   string    `json:"instance"`
	Health     string    `json:"health"`
	LastScrape time.Time `json:"lastScrape"`
}

type MonitoringNetwork struct {
	ID        string   `json:"id"`
	Instances []string `json:"instances"`
}

type NetworkMetrics struct {
	NetworkID string         `json:"networkId"`
	Window    MetricWindow   `json:"window"`
	Series    []MetricSeries `json:"series"`
}

type SilenceRequest struct {
	EndsAt  time.Time `json:"endsAt"`
	Comment string    `json:"comment"`
}

type SilenceResult struct {
	SilenceID string `json:"silenceId"`
}

type MetricNameQuery struct {
	Metric      string     `json:"metric"`
	From        *time.Time `json:"from"`
	To          *time.Time `json:"to"`
	StepSeconds int        `json:"stepSeconds"`
}
