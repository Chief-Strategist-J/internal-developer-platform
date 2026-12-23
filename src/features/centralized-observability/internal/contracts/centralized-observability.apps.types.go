/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY APPS & DOCKER TYPES (V.3 role 04, AP-72)

 1. Role:
    - Domain & response types for /api/v1/apps/{appId}/{health,metrics,logs,alerts}
    and /api/v1/docker/hosts/{hostId}/metrics.
 2. Invariants:
    - Every function <= 28 lines; <= 5 parameters; zero inline comments below header.
*/
package contracts

import "time"

type AppHealthCheckResult struct {
	Name          string    `json:"name"`
	Status        string    `json:"status"`
	Message       string    `json:"message,omitempty"`
	LastCheckedAt time.Time `json:"lastCheckedAt"`
}

type AppEnvironmentHealth struct {
	Name   string                 `json:"name"`
	Status string                 `json:"status"`
	Checks []AppHealthCheckResult `json:"checks,omitempty"`
}

type AppHealth struct {
	AppID        string                 `json:"appId"`
	Status       string                 `json:"status"`
	Environments []AppEnvironmentHealth `json:"environments"`
	ObservedAt   time.Time              `json:"observedAt"`
}

type MetricWindow struct {
	From        time.Time `json:"from"`
	To          time.Time `json:"to"`
	StepSeconds int       `json:"stepSeconds"`
}

type MetricPoint struct {
	Timestamp time.Time `json:"timestamp"`
	Value     float64   `json:"value"`
}

type MetricSeries struct {
	Name   string        `json:"name"`
	Unit   string        `json:"unit"`
	Points []MetricPoint `json:"points"`
}

type AppMetrics struct {
	AppID       string         `json:"appId"`
	Environment string         `json:"environment"`
	Window      MetricWindow   `json:"window"`
	Series      []MetricSeries `json:"series"`
}

type HostMetrics struct {
	HostID string         `json:"hostId"`
	Window MetricWindow   `json:"window"`
	Series []MetricSeries `json:"series"`
}

type AppLogLine struct {
	Sequence  int64     `json:"sequence"`
	Timestamp time.Time `json:"timestamp"`
	Stream    string    `json:"stream,omitempty"`
	Source    string    `json:"source,omitempty"`
	Message   string    `json:"message"`
}

type AppAlert struct {
	TenantID    string     `json:"tenantId"`
	ID          string     `json:"id"`
	AppID       string     `json:"appId"`
	Environment string     `json:"environment,omitempty"`
	Name        string     `json:"name"`
	Severity    string     `json:"severity"`
	Status      string     `json:"status"`
	Summary     string     `json:"summary,omitempty"`
	FiredAt     time.Time  `json:"firedAt"`
	ResolvedAt  *time.Time `json:"resolvedAt,omitempty"`
	IncidentID  string     `json:"incidentId,omitempty"`
}

type AppListPage[T any] struct {
	Items     []T  `json:"items"`
	Truncated bool `json:"truncated"`
	Partial   bool `json:"partial"`
}
