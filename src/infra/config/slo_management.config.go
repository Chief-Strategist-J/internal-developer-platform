/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRAL SLO MANAGEMENT CONFIGURATION (G-07, I-19a)

 1. Role:
    - Typed central configuration structs mapped from config/default.yaml (slo_management.*)
      into slomanagement.ModuleDeps at composition root without per-feature env reads.
 2. Invariants:
    - Zero inline comments below package; fails closed downstream when any bound is zero/unset.
*/
package config

type SLOBurnWindowConfig struct {
	BurnRateMilli      int64 `yaml:"burn_rate_milli"`
	LongWindowSeconds  int   `yaml:"long_window_seconds"`
	ShortWindowSeconds int   `yaml:"short_window_seconds"`
}

type SLOPromQLClientConfig struct {
	BearerToken             string `yaml:"bearer_token"`
	TimeoutSeconds          int    `yaml:"timeout_seconds"`
	MaxConcurrentRequests   int    `yaml:"max_concurrent_requests"`
	FailureThreshold        int    `yaml:"failure_threshold"`
	RecoveryTimeoutSeconds  int    `yaml:"recovery_timeout_seconds"`
	HalfOpenMaxRequests     int    `yaml:"half_open_max_requests"`
}

type SLONotifierClientConfig struct {
	PagerDutyEndpoint       string `yaml:"pagerduty_endpoint"`
	PagerDutyRoutingKey     string `yaml:"pagerduty_routing_key"`
	JiraEndpoint            string `yaml:"jira_endpoint"`
	JiraAPIToken            string `yaml:"jira_api_token"`
	JiraProjectKey          string `yaml:"jira_project_key"`
	TimeoutSeconds          int    `yaml:"timeout_seconds"`
	MaxConcurrentRequests   int    `yaml:"max_concurrent_requests"`
	FailureThreshold        int    `yaml:"failure_threshold"`
	RecoveryTimeoutSeconds  int    `yaml:"recovery_timeout_seconds"`
	HalfOpenMaxRequests     int    `yaml:"half_open_max_requests"`
}

type SLOManagementConfig struct {
	EvalIntervalSeconds       int                     `yaml:"eval_interval_seconds"`
	MinTrafficFloor           int64                   `yaml:"min_traffic_floor"`
	MinAbsoluteErrorCount     int64                   `yaml:"min_absolute_error_count"`
	FreezeThresholdPpm        int64                   `yaml:"freeze_threshold_ppm"`
	AutoRecoveryHysteresisPpm int64                   `yaml:"auto_recovery_hysteresis_ppm"`
	OverrideMaxTTLSeconds     int                     `yaml:"override_max_ttl_seconds"`
	DefaultPageLimit          int                     `yaml:"default_page_limit"`
	MaxPageLimit              int                     `yaml:"max_page_limit"`
	DefaultFreezeMode         string                  `yaml:"default_freeze_mode"`
	AllowedApproverRoles      []string                `yaml:"allowed_approver_roles"`
	Critical                  SLOBurnWindowConfig     `yaml:"critical"`
	Severe                    SLOBurnWindowConfig     `yaml:"severe"`
	Slow                      SLOBurnWindowConfig     `yaml:"slow"`
	PromQL                    SLOPromQLClientConfig   `yaml:"promql"`
	Notifier                  SLONotifierClientConfig `yaml:"notifier"`
}
