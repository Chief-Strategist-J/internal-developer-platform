/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY TYPES (V.3 role 04)

 1. Role:
    - Query and result types for log search and trace retrieval, and the feature configuration with its fail-closed validation.
 2. Invariants:
    - Tenant always comes from the verified principal; no type carries a caller-chosen tenant.
    - Trace and span ids are lower-case hex.
    - Every limit is read from configuration; a limit without an owner-sourced value stays unset and blocks startup while the feature is enabled.
    - Zero inline comments below this header.
*/
package contracts

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"
)

const (
	FeatureName = "centralized-observability"

	TraceIDHexLength = 32
	SpanIDHexLength  = 16
	RecordKeyLength  = 16

	QueryPointerPrefix = "/query/"
	PathPointerPrefix  = "/path/"
	QueryParamCursor   = "cursor"
	QueryParamLimit    = "limit"
	QueryParamFrom     = "from"
	QueryParamTo       = "to"
	ListSortKey        = "timestamp_desc_key_desc"
	RuleClosedSchema   = "AP-06"
	RuleValidation     = "AP-21"
	RedactedValue      = "[REDACTED]"
)

type Config struct {
	Enabled                bool
	LokiURL                string
	TempoURL               string
	PrometheusURL          string
	RequestTimeout         time.Duration
	Operations             OperationsSettings
	MaxResponseBytes       int64
	DefaultLookback        time.Duration
	MaxLookback            time.Duration
	MaxSearchLength        int
	MaxServiceLength       int
	MaxSpans               int
	MaxAttributesPerSpan   int
	MaxAttributeValueBytes int
	MaxBottlenecks         int
	DefaultStepSeconds     int
	MaxStepSeconds         int
	DefaultAppLogLimit     int
	AllowedPrivateCIDRs    []string
}

type Limits struct {
	DefaultLookback    time.Duration
	MaxLookback        time.Duration
	MaxSearchLength    int
	MaxServiceLength   int
	DefaultStepSeconds int
	MaxStepSeconds     int
	DefaultAppLogLimit int
}

type TraceBounds struct {
	MaxSpans               int
	MaxAttributesPerSpan   int
	MaxAttributeValueBytes int
	MaxBottlenecks         int
}

func (c Config) Limits() Limits {
	return Limits{
		DefaultLookback: c.DefaultLookback, MaxLookback: c.MaxLookback,
		MaxSearchLength: c.MaxSearchLength, MaxServiceLength: c.MaxServiceLength,
		DefaultStepSeconds: c.DefaultStepSeconds, MaxStepSeconds: c.MaxStepSeconds, DefaultAppLogLimit: c.DefaultAppLogLimit,
	}
}

func (c Config) Bounds() TraceBounds {
	return TraceBounds{MaxSpans: c.MaxSpans, MaxAttributesPerSpan: c.MaxAttributesPerSpan, MaxAttributeValueBytes: c.MaxAttributeValueBytes, MaxBottlenecks: c.MaxBottlenecks}
}

func validStoreURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

func (c Config) missing() []string {
	var out []string
	for _, check := range c.checks() {
		if !check.ok {
			out = append(out, check.key)
		}
	}
	return out
}

type configCheck struct {
	key string
	ok  bool
}

func (c Config) checks() []configCheck {
	return []configCheck{
		{"loki_url (env LOKI_URL, an http(s) URL)", validStoreURL(c.LokiURL)},
		{"tempo_url (env TEMPO_URL, an http(s) URL)", validStoreURL(c.TempoURL)},
		{"request_timeout_seconds", c.RequestTimeout > 0},
		{"max_response_bytes", c.MaxResponseBytes > 0},
		{"default_lookback_seconds", c.DefaultLookback > 0},
		{"max_lookback_seconds", c.MaxLookback >= c.DefaultLookback && c.MaxLookback > 0},
		{"max_search_length", c.MaxSearchLength > 0},
		{"max_service_length", c.MaxServiceLength > 0},
		{"max_spans", c.MaxSpans > 0},
		{"max_attributes_per_span", c.MaxAttributesPerSpan > 0},
		{"max_attribute_value_bytes", c.MaxAttributeValueBytes > 0},
		{"max_bottlenecks", c.MaxBottlenecks > 0},
		{"worker_interval_seconds", c.Operations.WorkerInterval > 0},
		{"worker_batch", c.Operations.WorkerBatch > 0},
		{"worker_lease_seconds", c.Operations.WorkerLease > 0},
		{"tail_interval_seconds", c.Operations.TailInterval > 0},
		{"result_retention_hours", c.Operations.ResultRetention > 0},
		{"status_window_seconds", c.Operations.StatusWindow > 0},
		{"overview", c.Operations.Overview.Complete()},
		{"saturation_percent", c.Operations.SaturationPercent > 0 && c.Operations.SaturationPercent <= 100},
		{"error_rate_factor", c.Operations.ErrorRateFactor > 0},
	}
}

func (c Config) Validate() error {
	if !c.Enabled {
		return nil
	}
	if gaps := c.missing(); len(gaps) > 0 {
		return fmt.Errorf("centralized_observability is enabled but %s must be set to an owner-declared value", strings.Join(gaps, ", "))
	}
	return nil
}

type LogPosition struct {
	FromNanos int64
	ToNanos   int64
	LastNanos int64
	LastKey   string
	Skip      int
}

type LogQuery struct {
	TenantID  string
	Service   string
	Namespace string
	Level     string
	TraceID   string
	Contains  string
	From      time.Time
	To        time.Time
	Limit     int
	After     *LogPosition
}

type LogRecord struct {
	Time      time.Time
	UnixNanos int64
	Key       string
	Service   string
	Level     string
	TraceID   string
	SpanID    string
	Line      string
}

type LogPage struct {
	Records []LogRecord
	Next    *LogPosition
}

type Span struct {
	SpanID     string
	ParentID   string
	TenantID   string
	Service    string
	Name       string
	StartNanos int64
	EndNanos   int64
	Failed     bool
	Attributes map[string]string
}

type Bottleneck struct {
	SpanID    string
	Service   string
	Name      string
	Category  string
	SelfNanos int64
}

type Trace struct {
	TraceID     string
	Spans       []Span
	Bottlenecks []Bottleneck
	Truncated   bool
}

const (
	RouteOpsLogTail          = "/api/v1/observability/logs/tail"
	RouteOpsLogSources       = "/api/v1/observability/logs/sources"
	RouteOpsLogSource        = RouteOpsLogSources + "/{id}"
	RouteOpsChecks           = "/api/v1/health-monitoring/checks"
	RouteOpsCheck            = RouteOpsChecks + "/{id}"
	RouteOpsCheckResults     = RouteOpsCheck + "/results"
	RouteOpsServerHealth     = "/api/v1/health-monitoring/servers/{id}"
	RouteOpsServiceHealth    = "/api/v1/health-monitoring/services/{id}"
	RouteOpsDependencyHealth = "/api/v1/health-monitoring/dependencies/{id}"
	RouteOpsMetricCoverage   = "/api/v1/observability/metrics/coverage"
	RouteOpsCoverage         = "/api/v1/monitoring/coverage"
	RouteOpsServerCoverage   = RouteOpsCoverage + "/{id}"
	RouteOpsRecommendations  = "/api/v1/monitoring/recommendations"
	RouteOpsInvestigate      = "/api/v1/diagnostics/investigate"
	RouteOpsInvestigations   = "/api/v1/diagnostics/investigations"
	RouteOpsInvestigation    = RouteOpsInvestigations + "/{id}"
	RouteOpsEvidence         = RouteOpsInvestigation + "/evidence"
	RouteOpsTimeline         = RouteOpsInvestigation + "/timeline"
	RouteOpsAdvice           = RouteOpsInvestigation + "/recommendations"
	RouteOpsFeedback         = RouteOpsInvestigation + "/feedback"
	RouteOpsRecheck          = RouteOpsInvestigation + "/recheck"
	RouteOpsRootCauses       = "/api/v1/diagnostics/root-causes"
	RouteOpsImpact           = "/api/v1/diagnostics/dependencies/{id}/impact"
	RouteOpsDashboards       = "/api/v1/dashboards"
	RouteOpsDashboardCheck   = "/api/v1/dashboards:validate"
	RouteOpsDashboard        = RouteOpsDashboards + "/{id}"
	RouteOpsDashboardCopy    = RouteOpsDashboard + "/duplicate"
	RouteOpsDashboardPlan    = RouteOpsDashboard + "/delete-plan"
	RouteOpsRules            = "/api/v1/alerts/rules"
	RouteOpsRuleCheck        = "/api/v1/alerts/rules:validate"
	RouteOpsRule             = RouteOpsRules + "/{id}"
	RouteOpsRulePlan         = RouteOpsRule + "/delete-plan"

	KindLogSource     = "log_source"
	KindHealthCheck   = "health_check"
	KindInvestigation = "investigation"
	KindDeletePlan    = "delete_plan"
	KindRetention     = "retention"

	CheckHTTP = "http"
	CheckTCP  = "tcp"

	StateHealthy   = "healthy"
	StateDegraded  = "degraded"
	StateUnhealthy = "unhealthy"
	StateUnknown   = "unknown"

	CoverageVerified      = "verified"
	CoverageMissing       = "missing"
	CoverageNotConfigured = "not_configured"
	CoverageNotApplicable = "not_applicable"

	CapabilityHostMetrics      = "host_metrics"
	CapabilityContainerMetrics = "container_metrics"
	CapabilityLogs             = "logs"
	CapabilityTraces           = "traces"
	CapabilityHealthChecks     = "health_checks"

	InvestigationQueued    = "queued"
	InvestigationCompleted = "completed"

	FindingRestarts      = "RESTARTS"
	FindingErrorIncrease = "ERROR_INCREASE"
	FindingFailedChecks  = "FAILED_CHECKS"
	FindingCPU           = "CPU_SATURATION"
	FindingMemory        = "MEMORY_SATURATION"
	FindingDisk          = "DISK_SATURATION"
	FindingDependency    = "UNHEALTHY_DEPENDENCY"
	FindingRecentChange  = "RECENT_CHANGE"

	RuleServerDataUnavailable = "SERVER_DATA_UNAVAILABLE"
	RuleStoreNotManaged       = "STORE_NOT_PLATFORM_MANAGED"
	RulePlanMismatch          = "DELETE_PLAN_MISMATCH"
	RuleCheckManagedElsewhere = "CHECK_MANAGED_BY_APPLICATION"

	MsgCheckManagedElsewhere = "this check belongs to an application; change it there"
	BlackboxModuleHTTP       = "http_2xx"
	BlackboxModuleTCP        = "tcp_connect"

	MsgResourceNotFound  = "resource not found"
	MsgResourceStale     = "the resource was changed since it was read; reload and retry"
	MsgOperationsStore   = "monitoring operations store is unavailable"
	MsgServerData        = "server inventory is not available to this module"
	MsgStoreNotManaged   = "no platform-managed store can be changed; change retention on the source itself"
	MsgPlanMismatch      = "create a delete plan for this object and apply it with planId"
	MsgInvalidOperations = "the request is not valid"

	DefaultPeriodSeconds    = 10
	DefaultTimeoutSeconds   = 1
	DefaultFailureThreshold = 3
	DefaultSuccessThreshold = 1
)

type OperationsSettings struct {
	WorkerInterval    time.Duration
	WorkerBatch       int
	WorkerLease       time.Duration
	TailInterval      time.Duration
	ResultRetention   time.Duration
	SaturationPercent float64
	ErrorRateFactor   float64
	StatusWindow      time.Duration
	Overview          OverviewDefaults
}

type Resource struct {
	ID        string          `json:"id"`
	TenantID  string          `json:"-"`
	Kind      string          `json:"-"`
	Body      json.RawMessage `json:"spec"`
	Status    json.RawMessage `json:"status"`
	Version   int64           `json:"version"`
	CreatedAt time.Time       `json:"createdAt"`
	UpdatedAt time.Time       `json:"updatedAt"`
}

type ResourceQuery struct {
	Kind         string
	AfterID      string
	Limit        int
	WithFindings bool
}

type CheckResult struct {
	ID              string    `json:"id"`
	CheckedAt       time.Time `json:"checkedAt"`
	Success         bool      `json:"success"`
	DurationSeconds float64   `json:"durationSeconds"`
}

type LogSourceSpec struct {
	Name     string `json:"name"`
	ServerID string `json:"serverId"`
	Type     string `json:"type"`
	Path     string `json:"path"`
	Selector string `json:"selector"`
	Enabled  bool   `json:"enabled"`
}

type LogSourcePatch struct {
	Name     *string `json:"name"`
	Path     *string `json:"path"`
	Selector *string `json:"selector"`
	Enabled  *bool   `json:"enabled"`
}

type HealthCheckSpec struct {
	Name              string `json:"name"`
	Type              string `json:"type"`
	Target            string `json:"target"`
	Module            string `json:"module"`
	ServiceName       string `json:"serviceName"`
	ServerID          string `json:"serverId"`
	PeriodSeconds     int    `json:"periodSeconds"`
	TimeoutSeconds    int    `json:"timeoutSeconds"`
	FailureThreshold  int    `json:"failureThreshold"`
	SuccessThreshold  int    `json:"successThreshold"`
	DegradedLatencyMs int    `json:"degradedLatencyMs,omitempty"`
	ExternalID        string `json:"externalId,omitempty"`
}

type ApplicationCheck struct {
	TenantID string
	ID       string
	Spec     HealthCheckSpec
}

type HealthCheckPatch struct {
	Name              *string `json:"name"`
	Target            *string `json:"target"`
	Module            *string `json:"module"`
	PeriodSeconds     *int    `json:"periodSeconds"`
	TimeoutSeconds    *int    `json:"timeoutSeconds"`
	FailureThreshold  *int    `json:"failureThreshold"`
	SuccessThreshold  *int    `json:"successThreshold"`
	DegradedLatencyMs *int    `json:"degradedLatencyMs"`
}

type CheckStatus struct {
	State                string     `json:"state"`
	ConsecutiveSuccesses int        `json:"consecutiveSuccesses"`
	ConsecutiveFailures  int        `json:"consecutiveFailures"`
	LastCheckedAt        *time.Time `json:"lastCheckedAt"`
}

type HealthSignal struct {
	Source string `json:"source"`
	Name   string `json:"name"`
	State  string `json:"state"`
}

type HealthReport struct {
	ID      string         `json:"id"`
	State   string         `json:"state"`
	Signals []HealthSignal `json:"signals"`
}

type Capability struct {
	Name   string `json:"name"`
	Status string `json:"status"`
}

type CoverageReport struct {
	ServerID     string       `json:"serverId,omitempty"`
	Verified     int          `json:"verified"`
	Applicable   int          `json:"applicable"`
	Ratio        *float64     `json:"ratio"`
	Capabilities []Capability `json:"capabilities"`
	TargetsUp    *int         `json:"targetsUp,omitempty"`
	TargetsDown  *int         `json:"targetsDown,omitempty"`
}

type Recommendation struct {
	Code   string `json:"code"`
	Action string `json:"action"`
}

type ServerInfo struct {
	Host          string
	HasContainers bool
}

type Change struct {
	Kind       string    `json:"kind"`
	Summary    string    `json:"summary"`
	OccurredAt time.Time `json:"occurredAt"`
}

type InvestigationSpec struct {
	ServiceName string     `json:"serviceName"`
	ServerID    string     `json:"serverId"`
	From        time.Time  `json:"from"`
	To          time.Time  `json:"to"`
	Feedback    []Feedback `json:"feedback,omitempty"`
}

type Feedback struct {
	Helpful   bool      `json:"helpful"`
	Comment   string    `json:"comment"`
	ActorID   string    `json:"actorId"`
	CreatedAt time.Time `json:"createdAt"`
}

type FeedbackRequest struct {
	Helpful bool   `json:"helpful"`
	Comment string `json:"comment"`
}

type Evidence struct {
	ID         string    `json:"id"`
	Kind       string    `json:"kind"`
	Available  bool      `json:"available"`
	Detail     string    `json:"detail"`
	Value      float64   `json:"value"`
	Baseline   float64   `json:"baseline"`
	OccurredAt time.Time `json:"occurredAt"`
}

type Finding struct {
	Code        string   `json:"code"`
	Summary     string   `json:"summary"`
	EvidenceIDs []string `json:"evidenceIds"`
}

type InvestigationStatus struct {
	State           string           `json:"state"`
	Findings        []Finding        `json:"findings"`
	Evidence        []Evidence       `json:"evidence"`
	Recommendations []Recommendation `json:"recommendations"`
}

type RootCause struct {
	InvestigationID string    `json:"investigationId"`
	ServiceName     string    `json:"serviceName"`
	Findings        []Finding `json:"findings"`
}

type Impact struct {
	Service string         `json:"service"`
	Callers []HealthReport `json:"callers"`
}

type GrafanaDashboardRequest struct {
	Dashboard map[string]any `json:"dashboard"`
	FolderUID string         `json:"folderUid"`
	Message   string         `json:"message"`
}

type DuplicateRequest struct {
	Title string `json:"title"`
}

type AlertRuleRequest struct {
	Rule map[string]any `json:"rule"`
}

type DeletePlan struct {
	Target string `json:"target"`
	ETag   string `json:"etag"`
}

type RetentionRequest struct {
	Store         string `json:"store"`
	ComponentID   string `json:"componentId"`
	RetentionTime string `json:"retentionTime"`
	PlanID        string `json:"planId,omitempty"`
}

const (
	SourceLoki     = sourceLoki
	SourceTempo    = sourceTempo
	SourceBlackbox = "blackbox"
)
