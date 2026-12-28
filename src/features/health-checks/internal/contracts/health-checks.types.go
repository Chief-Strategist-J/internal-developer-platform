package healthchecks

type HealthStatus string

const (
	StatusHealthy   HealthStatus = "HEALTHY"
	StatusDegraded  HealthStatus = "DEGRADED"
	StatusUnhealthy HealthStatus = "UNHEALTHY"
)

type ComponentHealth struct {
	Component string       `json:"component"`
	Status    HealthStatus `json:"status"`
	Message   string       `json:"message"`
}

type SystemHealthReport struct {
	Status     HealthStatus      `json:"status"`
	Timestamp  string            `json:"timestamp"`
	Components []ComponentHealth `json:"components"`
}

const (
	SpanLivenessHandler     = "health-checks.liveness.handler"
	SpanReadinessHandler    = "health-checks.readiness.handler"
	SpanSystemHealthHandler = "health-checks.system_health.handler"
	SpanServiceLiveness     = "health-checks.service.check_liveness"
	SpanServiceReadiness    = "health-checks.service.check_readiness"
	SpanServiceSystemHealth = "health-checks.service.evaluate_system_health"
	SpanAdapterDatabase     = "health-checks.adapter.postgresql.ping"
	SpanAdapterCache        = "health-checks.adapter.redis.ping"
	SpanDatabasePing        = "db.ping"
	SpanCachePing           = "cache.ping"
	ErrorKindUnavailable    = "unavailable"
	EventErrorRecovered     = "error.recovered"
	AttrOriginSpanID        = "app.error.origin_span_id"
	AttrRecoveryKind        = "recovery.kind"
	RecoveryUnhealthyStatus = "unhealthy_status"
)
