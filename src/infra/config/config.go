package config

import (
	"crypto/sha256"
	"fmt"
	"log"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

type ServerConfig struct {
	Name                    string `yaml:"name"`
	Port                    int    `yaml:"port"`
	AdminPort               int    `yaml:"admin_port"`
	MetricsPort             int    `yaml:"metrics_port"`
	IdleTimeoutSeconds      int    `yaml:"idle_timeout_seconds"`
	HeaderTimeoutSeconds    int    `yaml:"header_timeout_seconds"`
	DrainDeadlineSeconds    int    `yaml:"drain_deadline_seconds"`
	ShutdownDeadlineSeconds int    `yaml:"shutdown_deadline_seconds"`
}

type DatabaseConfig struct {
	URL                    string `yaml:"url"`
	MaxOpenConns           int    `yaml:"max_open_conns"`
	MaxIdleConns           int    `yaml:"max_idle_conns"`
	ConnMaxLifetimeMinutes int    `yaml:"conn_max_lifetime_minutes"`
	LockTimeout            string `yaml:"lock_timeout"`
	StatementTimeout       string `yaml:"statement_timeout"`
}

type RedisConfig struct {
	Address        string   `yaml:"address"`
	TimeoutSeconds int      `yaml:"timeout_seconds"`
	SentinelAddrs  []string `yaml:"sentinel_addrs"`
	SentinelMaster string   `yaml:"sentinel_master"`
}

type AuthConfig struct {
	JWTSecret          string `yaml:"jwt_secret"`
	Issuer             string `yaml:"issuer"`
	MaxTokenTTLSeconds int    `yaml:"max_token_ttl_seconds"`
}

const (
	defaultMaxTokenTTLSeconds = 28800
)

type SnapshotConfig struct {
	MaxAgeSeconds int `yaml:"max_age_seconds"`
}

type KubernetesConfig struct {
	Endpoint                string            `yaml:"endpoint"`
	KubeconfigPath          string            `yaml:"kubeconfig_path"`
	InventoryEnabled        bool              `yaml:"inventory_enabled"`
	InventoryTimeoutSeconds int               `yaml:"inventory_timeout_seconds"`
	InventoryMaxItems       int               `yaml:"inventory_max_items"`
	ClusterInfo             ClusterInfoConfig `yaml:"cluster_info"`
	Docker                  DockerHostConfig  `yaml:"docker"`
}

type DockerHostConfig struct {
	Enabled                      bool     `yaml:"enabled"`
	EngineAPIVersion             string   `yaml:"engine_api_version"`
	RequestTimeoutSeconds        int      `yaml:"request_timeout_seconds"`
	PullTimeoutSeconds           int      `yaml:"pull_timeout_seconds"`
	DefaultConnectTimeoutSeconds int      `yaml:"default_connect_timeout_seconds"`
	MaxConnectTimeoutSeconds     int      `yaml:"max_connect_timeout_seconds"`
	DefaultStopTimeoutSeconds    int      `yaml:"default_stop_timeout_seconds"`
	MaxStopTimeoutSeconds        int      `yaml:"max_stop_timeout_seconds"`
	MaxItems                     int      `yaml:"max_items"`
	MaxResponseBytes             int64    `yaml:"max_response_bytes"`
	DefaultLogTail               int      `yaml:"default_log_tail"`
	MaxLogTail                   int      `yaml:"max_log_tail"`
	AppIDLabelKey                string   `yaml:"app_id_label_key"`
	DeploymentIDLabelKey         string   `yaml:"deployment_id_label_key"`
	RequestTimeoutSecondsMax     int      `yaml:"request_timeout_seconds_max"`
	PullTimeoutSecondsMax        int      `yaml:"pull_timeout_seconds_max"`
	MaxLogTailCeiling            int      `yaml:"max_log_tail_ceiling"`
	AllowedUnixSockets           []string `yaml:"allowed_unix_sockets"`
	AllowedTCPHosts              []string `yaml:"allowed_tcp_hosts"`
}

func (c DockerHostConfig) Validate() error {
	if !c.Enabled {
		return nil
	}
	if c.RequestTimeoutSeconds < 1 || c.RequestTimeoutSeconds > c.RequestTimeoutSecondsMax {
		return fmt.Errorf("kubernetes.docker.request_timeout_seconds %d must be within [1, request_timeout_seconds_max %d]", c.RequestTimeoutSeconds, c.RequestTimeoutSecondsMax)
	}
	if c.PullTimeoutSeconds < 1 || c.PullTimeoutSeconds > c.PullTimeoutSecondsMax {
		return fmt.Errorf("kubernetes.docker.pull_timeout_seconds %d must be within [1, pull_timeout_seconds_max %d]", c.PullTimeoutSeconds, c.PullTimeoutSecondsMax)
	}
	if c.DefaultLogTail < 1 || c.MaxLogTail < c.DefaultLogTail {
		return fmt.Errorf("kubernetes.docker.max_log_tail %d must be at least default_log_tail %d (and default_log_tail at least 1)", c.MaxLogTail, c.DefaultLogTail)
	}
	if c.MaxLogTail > c.MaxLogTailCeiling {
		return fmt.Errorf("kubernetes.docker.max_log_tail %d must not exceed max_log_tail_ceiling %d", c.MaxLogTail, c.MaxLogTailCeiling)
	}
	return nil
}

type ClusterQuotaPreset struct {
	CPU                   string `yaml:"cpu"`
	Memory                string `yaml:"memory"`
	Pods                  string `yaml:"pods"`
	PersistentVolumeClaim string `yaml:"persistentvolumeclaims"`
	RequestsStorage       string `yaml:"requests_storage"`
	LoadBalancers         string `yaml:"services_loadbalancers"`
	EphemeralStorage      string `yaml:"ephemeral_storage"`
}

type ClusterInfoConfig struct {
	Enabled             bool                          `yaml:"enabled"`
	TimeoutSeconds      int                           `yaml:"timeout_seconds"`
	MaxItems            int                           `yaml:"max_items"`
	CacheTTLSeconds     int                           `yaml:"cache_ttl_seconds"`
	CacheMaxEntries     int                           `yaml:"cache_max_entries"`
	EventMessageMaxLen  int                           `yaml:"event_message_max_len"`
	LabelValueMaxLen    int                           `yaml:"label_value_max_len"`
	TenantLabelKey      string                        `yaml:"tenant_label_key"`
	LegacyTenantLabel   string                        `yaml:"legacy_tenant_label_key"`
	DefaultQuotaPreset  string                        `yaml:"default_quota_preset"`
	MaxNamespaces       int                           `yaml:"max_namespaces_per_tenant"`
	ListConcurrency     int                           `yaml:"list_concurrency"`
	PartialCacheTTLSec  int                           `yaml:"partial_cache_ttl_seconds"`
	EventMaxPages       int                           `yaml:"event_max_pages"`
	ProtectedNames      []string                      `yaml:"protected_namespace_names"`
	AppNameLabelKey     string                        `yaml:"app_name_label_key"`
	DeployRunAnnotation string                        `yaml:"deploy_run_annotation"`
	QuotaName           string                        `yaml:"quota_name"`
	PVCMaxGi            int                           `yaml:"pvc_max_gi"`
	AccessModes         []string                      `yaml:"access_modes"`
	ProtectedPrefixes   []string                      `yaml:"protected_namespace_prefixes"`
	QuotaPresets        map[string]ClusterQuotaPreset `yaml:"quota_presets"`
}

type ArgoCDConfig struct {
	Endpoint       string `yaml:"endpoint"`
	Token          string `yaml:"token"`
	WebhookSecret  string `yaml:"webhook_secret"`
	TimeoutSeconds int    `yaml:"timeout_seconds"`
}

type GitRevertConfig struct {
	Endpoint   string `yaml:"endpoint"`
	Token      string `yaml:"token"`
	Repository string `yaml:"repository"`
	BaseBranch string `yaml:"base_branch"`
	Provider   string `yaml:"provider"`
}

type FeatureFlagsConfig struct {
	Endpoint       string `yaml:"endpoint"`
	Token          string `yaml:"token"`
	TimeoutSeconds int    `yaml:"timeout_seconds"`
}

type ForensicsConfig struct {
	Backend              string `yaml:"backend"`
	Endpoint             string `yaml:"endpoint"`
	Bucket               string `yaml:"bucket"`
	Region               string `yaml:"region"`
	AccessKey            string `yaml:"access_key"`
	SecretKey            string `yaml:"secret_key"`
	TimeoutSeconds       int    `yaml:"timeout_seconds"`
	TempoURL             string `yaml:"tempo_url"`
	PprofPort            int    `yaml:"pprof_port"`
	ProfileSeconds       int    `yaml:"profile_seconds"`
	LogTailLines         int    `yaml:"log_tail_lines"`
	TraceLookbackSeconds int    `yaml:"trace_lookback_seconds"`
}

type SLOConfig struct {
	Target             float64  `yaml:"target"`
	ShortWindowSeconds int      `yaml:"short_window_seconds"`
	LongWindowSeconds  int      `yaml:"long_window_seconds"`
	FastBurn           float64  `yaml:"fast_burn"`
	SlowBurn           float64  `yaml:"slow_burn"`
	Segments           []string `yaml:"segments"`
}

type ProbeConfig struct {
	URL              string  `yaml:"url"`
	Count            int     `yaml:"count"`
	IntervalSeconds  int     `yaml:"interval_seconds"`
	TimeoutSeconds   int     `yaml:"timeout_seconds"`
	SuccessThreshold float64 `yaml:"success_threshold"`
}

type FirstDeployConfig struct {
	ApproverRole           string `yaml:"approver_role"`
	ApprovalTimeoutSeconds int    `yaml:"approval_timeout_seconds"`
}

type NotifyConfig struct {
	Provider       string `yaml:"provider"`
	URL            string `yaml:"url"`
	RoutingKey     string `yaml:"routing_key"`
	TimeoutSeconds int    `yaml:"timeout_seconds"`
}

type CorrelationConfig struct {
	WindowSeconds int `yaml:"window_seconds"`
	MinServices   int `yaml:"min_services"`
}

type RollbackConfig struct {
	ErrDelta                 float64              `yaml:"err_delta"`
	LatRatio                 float64              `yaml:"lat_ratio"`
	MinSample                int                  `yaml:"min_sample"`
	ConsecutiveErrMax        int                  `yaml:"consecutive_err_max"`
	DrainSeconds             int                  `yaml:"drain_seconds"`
	QuarantineSeconds        int                  `yaml:"quarantine_seconds"`
	GitSyncSeconds           int                  `yaml:"git_sync_seconds"`
	BreakerWindowSeconds     int                  `yaml:"breaker_window_seconds"`
	MaxPerWindow             int                  `yaml:"max_per_window"`
	RollbackWindow           int                  `yaml:"rollback_window"`
	InconclusiveMaxSeconds   int                  `yaml:"inconclusive_max_seconds"`
	QuarantineReapSeconds    int                  `yaml:"quarantine_reap_interval_seconds"`
	KubernetesTimeoutSeconds int                  `yaml:"kubernetes_timeout_seconds"`
	Namespace                string               `yaml:"namespace"`
	ArgoCDTimeoutSeconds     int                  `yaml:"argocd_timeout_seconds"`
	GitRevertTimeoutSeconds  int                  `yaml:"git_revert_timeout_seconds"`
	PrometheusTimeoutSeconds int                  `yaml:"prometheus_timeout_seconds"`
	PeerErrThreshold         float64              `yaml:"peer_err_threshold"`
	PeerMinDegraded          int                  `yaml:"peer_min_degraded"`
	PeerErrorQuery           string               `yaml:"peer_error_query"`
	SaturationMax            float64              `yaml:"saturation_max"`
	AbortScaleDownDelaySecs  int                  `yaml:"abort_scale_down_delay_seconds"`
	FeatureFlags             FeatureFlagsConfig   `yaml:"feature_flags"`
	SLO                      SLOConfig            `yaml:"slo"`
	Probe                    ProbeConfig          `yaml:"probe"`
	FirstDeploy              FirstDeployConfig    `yaml:"first_deploy"`
	Notify                   NotifyConfig         `yaml:"notify"`
	Correlation              CorrelationConfig    `yaml:"correlation"`
	SoakSeconds              int                  `yaml:"soak_seconds"`
	Forensics                ForensicsConfig      `yaml:"forensics"`
	FalsePositiveWindowSecs  int                  `yaml:"false_positive_window_seconds"`
	Outbox                   RollbackOutboxConfig `yaml:"outbox"`
	SettingsBounds           RollbackBoundsConfig `yaml:"settings_bounds"`
}

type RollbackOutboxConfig struct {
	RelayIntervalSeconds int `yaml:"relay_interval_seconds"`
	BatchSize            int `yaml:"batch_size"`
	MaxAttempts          int `yaml:"max_attempts"`
}

type RollbackBoundsConfig struct {
	ErrDeltaMax          float64 `yaml:"err_delta_max"`
	LatRatioMax          float64 `yaml:"lat_ratio_max"`
	MinSampleMin         int     `yaml:"min_sample_min"`
	SaturationMaxCeiling float64 `yaml:"saturation_max_ceiling"`
	SoakSecondsMin       int     `yaml:"soak_seconds_min"`
	SLOTargetMin         float64 `yaml:"slo_target_min"`
	ProbeThresholdMin    float64 `yaml:"probe_success_threshold_min"`
	MaxPerWindowCeiling  int     `yaml:"max_per_window_ceiling"`
	DrainSecondsMin      int     `yaml:"drain_seconds_min"`
	CorrelationMinFloor  int     `yaml:"correlation_min_services_floor"`
}

type GCPConfig struct {
	ProjectID          string   `yaml:"project_id"`
	AllowedAPIBaseURLs []string `yaml:"allowed_api_base_urls"`
	CloudSQLAdminURL   string   `yaml:"cloud_sql_admin_url"`
	CloudDNSURL        string   `yaml:"cloud_dns_url"`
	OAuthAccessToken   string   `yaml:"oauth_access_token"`
	CloudDNSZone       string   `yaml:"cloud_dns_zone"`
	CloudDNSRecordName string   `yaml:"cloud_dns_record_name"`
	StandbyLBIP        string   `yaml:"standby_lb_ip"`
	PrimaryLBIP        string   `yaml:"primary_lb_ip"`
}

type ObservabilityConfig struct {
	OTLPEndpoint  string `yaml:"otlp_endpoint"`
	LogsExporter  string `yaml:"logs_exporter"`
	PrometheusURL string `yaml:"prometheus_url"`
	// SnapshotHMACKey hashes personal values in span snapshots.
	SnapshotHMACKey string `yaml:"snapshot_hmac_key"`
}

type DRCLIConfig struct {
	APIBaseURL string `yaml:"api_base_url"`
	TenantID   string `yaml:"tenant_id"`
	AuthToken  string `yaml:"auth_token"`
}

type RBACConfig struct {
	PagerDutyEndpoint      string `yaml:"pagerduty_endpoint"`
	PagerDutyAPIToken      string `yaml:"pagerduty_api_token"`
	JiraEndpoint           string `yaml:"jira_endpoint"`
	JiraAPIToken           string `yaml:"jira_api_token"`
	SIEMWebhookURL         string `yaml:"siem_webhook_url"`
	SIEMAPIToken           string `yaml:"siem_api_token"`
	FederationHMACSecret   string `yaml:"federation_hmac_secret"`
	TaskLeaseHMACSecret    string `yaml:"task_lease_hmac_secret"`
	OIDCIntrospectEndpoint string `yaml:"oidc_introspect_endpoint"`
	OIDCClientID           string `yaml:"oidc_client_id"`
	OIDCClientSecret       string `yaml:"oidc_client_secret"`
	ABACAllowedStartHour   int    `yaml:"abac_allowed_start_hour_utc"`
	ABACAllowedEndHour     int    `yaml:"abac_allowed_end_hour_utc"`
	DevStagingMaxQuota     int    `yaml:"dev_staging_max_quota"`
	SidecarPDPEngine       string `yaml:"sidecar_pdp_engine"`
	SidecarPDPEndpoint     string `yaml:"sidecar_pdp_endpoint"`
	SidecarPDPTimeoutMs    int    `yaml:"sidecar_pdp_timeout_ms"`
	BootstrapSecret        string `yaml:"bootstrap_secret"`
	ChangeFreezeActive     bool   `yaml:"change_freeze_active"`
	RequireStepUpMFA       bool   `yaml:"require_step_up_mfa"`
}

type IdentityConfig struct {
	UserTokenTTLSeconds   int      `yaml:"user_token_ttl_seconds"`
	CITokenTTLSeconds     int      `yaml:"ci_token_ttl_seconds"`
	SessionIdleSeconds    int      `yaml:"session_idle_seconds"`
	SessionMaxSeconds     int      `yaml:"session_max_seconds"`
	StepUpMaxAgeSeconds   int      `yaml:"stepup_max_age_seconds"`
	ClockSkewSeconds      int      `yaml:"clock_skew_seconds"`
	JWKSMinRefreshSeconds int      `yaml:"jwks_min_refresh_seconds"`
	ReconIntervalSeconds  int      `yaml:"recon_interval_seconds"`
	ReconMinRatio         float64  `yaml:"recon_min_ratio"`
	BreakglassHolders     []string `yaml:"breakglass_holders"`
	DelegationMaxHops     int      `yaml:"delegation_max_hops"`
	IdentityProjectID     string   `yaml:"identity_project_id"`
	AllowDeployWithoutID  bool     `yaml:"allow_deploy_without_identity"`
	DirectoryBaseURL      string   `yaml:"directory_base_url"`
	WIFBaseURL            string   `yaml:"wif_base_url"`
	GitHostBaseURL        string   `yaml:"git_host_base_url"`
	ClientBearerToken     string   `yaml:"client_bearer_token"`
	ClientTimeoutSeconds  int      `yaml:"client_timeout_seconds"`

	HTTPAllowedPrivateCIDRs []string `yaml:"http_allowed_private_cidrs"`
}

type ImageSecurityConfig struct {
	ScannerMode             string                      `yaml:"scanner_mode"`
	SelfHostedScannerURL    string                      `yaml:"self_hosted_scanner_url"`
	TrivyBinary             string                      `yaml:"trivy_binary"`
	Enforcement             string                      `yaml:"enforcement"`
	GCPProjectID            string                      `yaml:"gcp_project_id"`
	GCPContainerAnalysisURL string                      `yaml:"gcp_container_analysis_url"`
	GCPBearerToken          string                      `yaml:"gcp_bearer_token"`
	ScannerBaseURL          string                      `yaml:"scanner_base_url"`
	VerifierBaseURL         string                      `yaml:"verifier_base_url"`
	ScannerTimeoutSeconds   int                         `yaml:"scanner_timeout_seconds"`
	TrustedBuilders         []string                    `yaml:"trusted_builders"`
	BaseImageRepoAllowlist  []string                    `yaml:"base_image_repo_allowlist"`
	ScanMaxAgeHours         int                         `yaml:"scan_max_age_hours"`
	ExceptionMaxTTLDays     int                         `yaml:"exception_max_ttl_days"`
	UnknownTriageSLAHours   int                         `yaml:"unknown_triage_sla_hours"`
	HighFixSLADays          int                         `yaml:"high_fix_sla_days"`
	USCVVulnCheckEnabled    bool                        `yaml:"us_cv_vuln_check_enabled"`
	BreakglassGroup         string                      `yaml:"breakglass_group"`
	Registry                ImageSecurityRegistryConfig `yaml:"registry"`
}

type EnvironmentManagementConfig struct {
	JITMaxSeconds            int                             `yaml:"jit_max_seconds"`
	PromoSoakSeconds         int                             `yaml:"promo_soak_seconds"`
	EmergencyReviewSeconds   int                             `yaml:"emergency_review_seconds"`
	ReaperIntervalSeconds    int                             `yaml:"reaper_interval_seconds"`
	DriftIntervalSeconds     int                             `yaml:"drift_interval_seconds"`
	FlowWarnSeconds          int                             `yaml:"flow_warn_seconds"`
	PerimeterSoakSeconds     int                             `yaml:"perimeter_soak_seconds"`
	RestMaxAttempts          int                             `yaml:"rest_max_attempts"`
	TokenLifetimeSeconds     int                             `yaml:"token_lifetime_seconds"`
	EnvReadyStaticSeconds    int                             `yaml:"env_ready_static_seconds"`
	EnvReadyPreviewSeconds   int                             `yaml:"env_ready_preview_seconds"`
	AdoptSLASeconds          int                             `yaml:"adopt_sla_seconds"`
	EnvStuckSeconds          int                             `yaml:"env_stuck_seconds"`
	TenantDefaultQuota       int                             `yaml:"tenant_default_quota"`
	ClientTimeoutSeconds     int                             `yaml:"client_timeout_seconds"`
	ResourceManagerBaseURL   string                          `yaml:"resource_manager_base_url"`
	ServiceUsageBaseURL      string                          `yaml:"service_usage_base_url"`
	CloudBillingBaseURL      string                          `yaml:"cloud_billing_base_url"`
	IAMCredentialsBaseURL    string                          `yaml:"iam_credentials_base_url"`
	STSBaseURL               string                          `yaml:"sts_base_url"`
	OrgPolicyBaseURL         string                          `yaml:"org_policy_base_url"`
	AccessContextBaseURL     string                          `yaml:"access_context_base_url"`
	PAMBaseURL               string                          `yaml:"pam_base_url"`
	GitHostBaseURL           string                          `yaml:"git_host_base_url"`
	CIRunnerBaseURL          string                          `yaml:"ci_runner_base_url"`
	ControlPlaneFailMode     string                          `yaml:"control_plane_fail_mode"`
	GitProvider              string                          `yaml:"git_provider"`
	GitHubOwner              string                          `yaml:"github_owner"`
	GitHubRepo               string                          `yaml:"github_repo"`
	GitHubBaseBranch         string                          `yaml:"github_base_branch"`
	GitHubAppID              string                          `yaml:"github_app_id"`
	GitHubAppInstallationID  string                          `yaml:"github_app_installation_id"`
	GitHubAppPrivateKeyPEM   string                          `yaml:"github_app_private_key_pem"`
	GitLabProjectID          string                          `yaml:"gitlab_project_id"`
	CloudBuildProjectID      string                          `yaml:"cloud_build_project_id"`
	AssetInventoryBaseURL    string                          `yaml:"asset_inventory_base_url"`
	IAMDenyBaseURL           string                          `yaml:"iam_deny_base_url"`
	ComputeBaseURL           string                          `yaml:"compute_base_url"`
	LoggingBaseURL           string                          `yaml:"logging_base_url"`
	IAMBaseURL               string                          `yaml:"iam_base_url"`
	MetadataServerBaseURL    string                          `yaml:"metadata_server_base_url"`
	GCSBaseURL               string                          `yaml:"gcs_base_url"`
	KMSBaseURL               string                          `yaml:"kms_base_url"`
	GKEBaseURL               string                          `yaml:"gke_base_url"`
	CloudDNSBaseURL          string                          `yaml:"cloud_dns_base_url"`
	IAPBaseURL               string                          `yaml:"iap_base_url"`
	WIFAudience              string                          `yaml:"wif_audience"`
	RuntimeOIDCToken         string                          `yaml:"runtime_oidc_token"`
	GitHostToken             string                          `yaml:"git_host_token"`
	TFStateBucket            string                          `yaml:"tf_state_bucket"`
	TFStateKMSKey            string                          `yaml:"tf_state_kms_key"`
	CloudDNSZone             string                          `yaml:"cloud_dns_zone"`
	CloudDNSProjectID        string                          `yaml:"cloud_dns_project_id"`
	IAPBackendService        string                          `yaml:"iap_backend_service"`
	ServiceAccounts          map[string]string               `yaml:"service_accounts"`
	BootstrapProfiles        map[string][]BootstrapSAProfile `yaml:"bootstrap_profiles"`
	BearerToken              string                          `yaml:"bearer_token"`
	MaxAppVariables          int                             `yaml:"max_app_variables"`
	MaxVariableValueBytes    int                             `yaml:"max_variable_value_bytes"`
	ReservedVarKeyPrefix     string                          `yaml:"reserved_variable_key_prefix"`
	MaxFeatureFlags          int                             `yaml:"max_feature_flags"`
	MaxRotateKeys            int                             `yaml:"max_rotate_keys"`
	SecretGenerateMinLen     int                             `yaml:"secret_generate_min_length"`
	SecretGenerateMaxLen     int                             `yaml:"secret_generate_max_length"`
	SecretGenerateDefLen     int                             `yaml:"secret_generate_default_length"`
	AppSecretPathPrefix      string                          `yaml:"app_secret_path_prefix"`
	AsyncOperationPathPrefix string                          `yaml:"async_operation_path_prefix"`
}

type BootstrapSAProfile struct {
	AccountID   string   `yaml:"account_id"`
	DisplayName string   `yaml:"display_name"`
	Roles       []string `yaml:"roles"`
	RoleKeys    []string `yaml:"role_keys"`
}

type FeatureFlags struct {
	EnableStatefulRollback       bool            `yaml:"enable_stateful_rollback"`
	EnableStrictWaveGating       bool            `yaml:"enable_strict_wave_gating"`
	EnableCanaryRollouts         bool            `yaml:"enable_canary_rollouts"`
	EnableMeshRouting            bool            `yaml:"enable_mesh_routing"`
	EnableDRFencingBridge        bool            `yaml:"enable_dr_fencing_bridge"`
	EnablePrometheusAnalysisGate bool            `yaml:"enable_prometheus_analysis_gate"`
	MaxSyncRetryAttempts         int             `yaml:"max_sync_retry_attempts"`
	SyncSoakWindowSeconds        int             `yaml:"sync_soak_window_seconds"`
	Integrations                 map[string]bool `yaml:"integrations"`
}

func (f FeatureFlags) DisabledIntegrationsMap() map[string]bool {
	disabled := map[string]bool{
		"enable_stateful_rollback":        !f.EnableStatefulRollback,
		"enable_strict_wave_gating":       !f.EnableStrictWaveGating,
		"enable_canary_rollouts":          !f.EnableCanaryRollouts,
		"enable_mesh_routing":             !f.EnableMeshRouting,
		"enable_dr_fencing_bridge":        !f.EnableDRFencingBridge,
		"enable_prometheus_analysis_gate": !f.EnablePrometheusAnalysisGate,
	}
	for k, enabled := range f.Integrations {
		disabled[strings.TrimSpace(k)] = !enabled
	}
	out := make(map[string]bool)
	for k, isDisabled := range disabled {
		if isDisabled && k != "" {
			out[k] = true
		}
	}
	return out
}

func (f FeatureFlags) IsIntegrationEnabled(keyOrID string) bool {
	return !f.DisabledIntegrationsMap()[strings.TrimSpace(keyOrID)]
}

type RouteMap struct {
	Trigger  string `yaml:"trigger"`
	Status   string `yaml:"status"`
	Services string `yaml:"services"`
	Live     string `yaml:"live"`
	Ready    string `yaml:"ready"`
}

type EndpointsConfig struct {
	BasePath   string                       `yaml:"base_path"`
	Routes     map[string]RouteMap          `yaml:"routes"`
	RoutePaths map[string]map[string]string `yaml:"-"`
	External   map[string]map[string]string `yaml:"external"`
}

type APIIdempotencyConfig struct {
	RetentionSeconds  int    `yaml:"retention_seconds"`
	LeaseSeconds      int    `yaml:"lease_seconds"`
	RetryAfterSeconds int    `yaml:"retry_after_seconds"`
	KeyMaxLength      int    `yaml:"key_max_length"`
	Store             string `yaml:"store"`
	FingerprintKey    string `yaml:"fingerprint_key"`
}

const IdempotencyStorePostgres = "postgres"

type APIRequestIDConfig struct {
	Format string `yaml:"format"`
}

type APITimestampConfig struct {
	Precision string `yaml:"precision"`
}

type APILimitsConfig struct {
	MaxBodyBytes   int64 `yaml:"max_body_bytes"`
	MaxHeaderBytes int   `yaml:"max_header_bytes"`
	MaxJSONDepth   int   `yaml:"max_json_depth"`
	MaxArrayItems  int   `yaml:"max_array_items"`
}

type APIRateLimitConfig struct {
	PreAuthRPS        int  `yaml:"pre_auth_rps"`
	PreAuthBurst      int  `yaml:"pre_auth_burst"`
	PrincipalRPS      int  `yaml:"principal_rps"`
	PrincipalBurst    int  `yaml:"principal_burst"`
	AgentRPS          int  `yaml:"agent_rps"`
	AgentBurst        int  `yaml:"agent_burst"`
	RetryAfterSeconds int  `yaml:"retry_after_seconds"`
	TrustForwardedFor bool `yaml:"trust_forwarded_for"`
}

type APIPageConfig struct {
	DefaultLimit int    `yaml:"default_limit"`
	MaxLimit     int    `yaml:"max_limit"`
	CursorSecret string `yaml:"cursor_secret"`
}

type APIBatchConfig struct {
	MaxItems int `yaml:"max_items"`
}

type APICORSConfig struct {
	AllowedOrigins []string `yaml:"allowed_origins"`
}

type APIErrorsConfig struct {
	MaxItems int `yaml:"max_items"`
}

type APITXConfig struct {
	RetryBudget int `yaml:"retry_budget"`
}

type APIPlanConfig struct {
	TTLSeconds int `yaml:"ttl_seconds"`
}

type APIDeprecationConfig struct {
	MinSupportWindowDays int `yaml:"min_support_window_days"`
	ZeroUsagePeriodDays  int `yaml:"zero_usage_period_days"`
}

type APIDeadlinesConfig struct {
	DefaultSeconds int `yaml:"default_seconds"`
	ReadSeconds    int `yaml:"read_seconds"`
	WriteSeconds   int `yaml:"write_seconds"`
	WebhookSeconds int `yaml:"webhook_seconds"`
}

type APIConfig struct {
	ProblemBaseURI string               `yaml:"problem_base_uri"`
	Idempotency    APIIdempotencyConfig `yaml:"idempotency"`
	RequestID      APIRequestIDConfig   `yaml:"request_id"`
	Timestamp      APITimestampConfig   `yaml:"timestamp"`
	Limits         APILimitsConfig      `yaml:"limits"`
	RateLimit      APIRateLimitConfig   `yaml:"ratelimit"`
	Page           APIPageConfig        `yaml:"page"`
	Batch          APIBatchConfig       `yaml:"batch"`
	CORS           APICORSConfig        `yaml:"cors"`
	Errors         APIErrorsConfig      `yaml:"errors"`
	TX             APITXConfig          `yaml:"tx"`
	Plan           APIPlanConfig        `yaml:"plan"`
	Deprecation    APIDeprecationConfig `yaml:"deprecation"`
	Deadlines      APIDeadlinesConfig   `yaml:"deadlines"`
}

type TemporalConfig struct {
	Enabled             bool   `yaml:"enabled"`
	HostPort            string `yaml:"host_port"`
	Namespace           string `yaml:"namespace"`
	DefaultTaskQueue    string `yaml:"default_task_queue"`
	CriticalTaskQueue   string `yaml:"critical_task_queue"`
	BackgroundTaskQueue string `yaml:"background_task_queue"`
	LeaseTTLSeconds     int    `yaml:"lease_ttl_seconds"`
	ProcessDeadlineSecs int    `yaml:"process_deadline_seconds"`
	StepDeadlineSecs    int    `yaml:"step_deadline_seconds"`
	MaxAttempts         int    `yaml:"max_attempts"`

	FinalizeTimeoutSeconds       int `yaml:"finalize_timeout_seconds"`
	StepResultRetentionHours     int `yaml:"step_result_retention_hours"`
	OutcomeRecoveryWindowSeconds int `yaml:"outcome_recovery_window_seconds"`
	OutcomeReaperIntervalSeconds int `yaml:"outcome_reaper_interval_seconds"`
	OutcomeReaperBatchSize       int `yaml:"outcome_reaper_batch_size"`
}

type PlatformAuditTrailConfig struct {
	RelayIntervalSeconds int `yaml:"relay_interval_seconds"`
	RelayBatchSize       int `yaml:"relay_batch_size"`
	MaxPayloadBytes      int `yaml:"max_payload_bytes"`
	OutboxRetentionDays  int `yaml:"outbox_retention_days"`
	HotRetentionDays     int `yaml:"hot_retention_days"`

	RequestTimeoutSeconds int   `yaml:"request_timeout_seconds"`
	StoreEnabled          *bool `yaml:"enable_platform_audit_trail_store"`
}

func (c PlatformAuditTrailConfig) IsStoreEnabled() bool {
	return c.StoreEnabled == nil || *c.StoreEnabled
}

type SecretsManagementConfig struct {
	// Comma separated; empty refuses every dynamic database credential target.
	AllowedDatabaseHosts string `yaml:"allowed_database_hosts"`

	MaxSecretBytes          int `yaml:"max_secret_bytes"`
	MaxPathLength           int `yaml:"max_path_length"`
	MaxListLimit            int `yaml:"max_list_limit"`
	RelayIntervalSeconds    int `yaml:"relay_interval_seconds"`
	RelayBatchSize          int `yaml:"relay_batch_size"`
	OutboxRetentionDays     int `yaml:"outbox_retention_days"`
	DefaultLeaseTTLSeconds  int `yaml:"default_lease_ttl_seconds"`
	MaxLeaseTTLSeconds      int `yaml:"max_lease_ttl_seconds"`
	MinLeaseTTLSeconds      int `yaml:"min_lease_ttl_seconds"`
	IssueTimeoutSeconds     int `yaml:"issue_timeout_seconds"`
	RetrievalTTLSeconds     int `yaml:"retrieval_ttl_seconds"`
	UpstreamTimeoutSeconds  int `yaml:"upstream_timeout_seconds"`
	SweepIntervalSeconds    int `yaml:"sweep_interval_seconds"`
	SweepBatchSize          int `yaml:"sweep_batch_size"`
	MaxRevokeAttempts       int `yaml:"max_revoke_attempts"`
	RevokeBackoffSeconds    int `yaml:"revoke_backoff_seconds"`
	MaxRevokeBackoffSeconds int `yaml:"max_revoke_backoff_seconds"`
	MaxGrantRoles           int `yaml:"max_grant_roles"`
	RevokeAmplificationCap  int `yaml:"revoke_amplification_cap"`
	RevokeJitterPercent     int `yaml:"revoke_backoff_jitter_percent"`
}

type SourceControlProviderConfig struct {
	DisplayName            string              `yaml:"display_name"`
	DefaultBaseURL         string              `yaml:"default_base_url"`
	CloudHosts             []string            `yaml:"cloud_hosts"`
	WebHosts               []string            `yaml:"web_hosts"`
	AuthSchemes            []string            `yaml:"auth_schemes"`
	AuthCredentialKeys     map[string][]string `yaml:"auth_credential_keys"`
	WebhookScheme          string              `yaml:"webhook_scheme"`
	WebhookSignatureHeader string              `yaml:"webhook_signature_header"`
	WebhookDeliveryHeader  string              `yaml:"webhook_delivery_header"`
	WebhookEventHeader     string              `yaml:"webhook_event_header"`
	WebhookBasicUser       string              `yaml:"webhook_basic_user"`
	APIVersion             string              `yaml:"api_version"`
	Capabilities           []string            `yaml:"capabilities"`
	DefaultCapabilities    []string            `yaml:"default_capabilities"`
	ScopeCapabilities      map[string][]string `yaml:"scope_capabilities"`
	ScopeHeader            string              `yaml:"scope_header"`
	CISystems              []string            `yaml:"ci_systems"`
	Endpoints              map[string]string   `yaml:"endpoints"`
}

type SourceControlCIConfig struct {
	Kind                   string            `yaml:"kind"`
	Provider               string            `yaml:"provider"`
	Endpoints              map[string]string `yaml:"endpoints"`
	WebhookScheme          string            `yaml:"webhook_scheme"`
	WebhookSignatureHeader string            `yaml:"webhook_signature_header"`
	WebhookDeliveryHeader  string            `yaml:"webhook_delivery_header"`
	WebhookEventHeader     string            `yaml:"webhook_event_header"`
}

type SourceControlIntegrationConfig struct {
	Enabled                      *bool                                  `yaml:"enable_source_control_integration"`
	VerifyTimeoutSeconds         int                                    `yaml:"verify_timeout_seconds"`
	CommitTimeoutSeconds         int                                    `yaml:"commit_timeout_seconds"`
	CITimeoutSeconds             int                                    `yaml:"ci_timeout_seconds"`
	MaxConnectionsPerTenant      int                                    `yaml:"max_connections_per_tenant"`
	MaxRepositoriesPerConnection int                                    `yaml:"max_repositories_per_connection"`
	MaxCIBindingsPerRepository   int                                    `yaml:"max_ci_bindings_per_repository"`
	MaxListLimit                 int                                    `yaml:"max_list_limit"`
	WebhookMaxBodyBytes          int                                    `yaml:"webhook_max_body_bytes"`
	WebhookReplayWindowSeconds   int                                    `yaml:"webhook_replay_window_seconds"`
	WebhookSecretOverlapSeconds  int                                    `yaml:"webhook_secret_overlap_seconds"`
	WebhookRatePerMinute         int                                    `yaml:"webhook_rate_per_minute"`
	WebhookDeadlineSeconds       int                                    `yaml:"webhook_deadline_seconds"`
	InboxRetentionDays           int                                    `yaml:"inbox_retention_days"`
	WebhookMaxAttempts           int                                    `yaml:"webhook_max_attempts"`
	RelayIntervalSeconds         int                                    `yaml:"relay_interval_seconds"`
	RelayBatchSize               int                                    `yaml:"relay_batch_size"`
	OutboxRetentionDays          int                                    `yaml:"outbox_retention_days"`
	CIPollIntervalSeconds        int                                    `yaml:"ci_poll_interval_seconds"`
	CIPollBatchSize              int                                    `yaml:"ci_poll_batch_size"`
	RetryMaxAttempts             int                                    `yaml:"retry_max_attempts"`
	RetryBaseBackoffMillis       int                                    `yaml:"retry_base_backoff_millis"`
	RetryMaxBackoffSeconds       int                                    `yaml:"retry_max_backoff_seconds"`
	MaxRetryAfterSeconds         int                                    `yaml:"max_retry_after_seconds"`
	MaxResponseBytes             int                                    `yaml:"max_response_bytes"`
	MaxDiffBytes                 int                                    `yaml:"max_diff_bytes"`
	MaxLogBytes                  int                                    `yaml:"max_log_bytes"`
	MaxLogArchiveBytes           int                                    `yaml:"max_log_archive_bytes"`
	MaxLogArchiveEntries         int                                    `yaml:"max_log_archive_entries"`
	MaxLogUncompressedBytes      int                                    `yaml:"max_log_uncompressed_bytes"`
	LogDownloadAllowedHosts      string                                 `yaml:"log_download_allowed_hosts"`
	RequestsPerSecond            int                                    `yaml:"requests_per_second"`
	LocalWorkspaceRoot           string                                 `yaml:"local_workspace_root"`
	MaxWorkspaceBytes            int64                                  `yaml:"max_workspace_bytes"`
	LocalJobTimeoutSeconds       int                                    `yaml:"local_job_timeout_seconds"`
	LocalLogMaxBytes             int                                    `yaml:"local_log_max_bytes"`
	LocalGitPollIntervalSeconds  int                                    `yaml:"local_git_poll_interval_seconds"`
	LocalGitPollBatchSize        int                                    `yaml:"local_git_poll_batch_size"`
	OutboundKillSwitch           bool                                   `yaml:"outbound_kill_switch"`
	AllowInsecureLoopback        bool                                   `yaml:"allow_insecure_loopback"`
	ProtectedBranches            string                                 `yaml:"protected_branches"`
	ChangeBranchPrefix           string                                 `yaml:"change_branch_prefix"`
	PublicBaseURL                string                                 `yaml:"public_base_url"`
	TenantAllowedHosts           string                                 `yaml:"tenant_allowed_hosts"`
	LegacyImportTenantID         string                                 `yaml:"legacy_import_tenant_id"`
	LegacyCredentialRef          string                                 `yaml:"legacy_credential_ref"`
	Providers                    map[string]SourceControlProviderConfig `yaml:"providers"`
	CISystems                    map[string]SourceControlCIConfig       `yaml:"ci_systems"`
}

func (c SourceControlIntegrationConfig) FeatureEnabled() bool {
	return c.Enabled != nil && *c.Enabled
}

type IncidentManagementConfig struct {
	WebhookTokens string `yaml:"webhook_tokens"`
	PagerTargets  string `yaml:"pager_targets"`
}

type ServiceTemplatesConfig struct {
	SCMURL                      string   `yaml:"scm_url"`
	SCMToken                    string   `yaml:"scm_token"`
	SCMBotAuthor                string   `yaml:"scm_bot_author"`
	SCMBotEmail                 string   `yaml:"scm_bot_email"`
	SCMSigningSecret            string   `yaml:"scm_signing_secret"`
	CIURL                       string   `yaml:"ci_url"`
	CIToken                     string   `yaml:"ci_token"`
	WorkloadAPIURL              string   `yaml:"workload_api_url"`
	WorkloadAPIToken            string   `yaml:"workload_api_token"`
	AllowedHosts                []string `yaml:"allowed_hosts"`
	RequestTimeoutSeconds       int      `yaml:"request_timeout_seconds"`
	RoutineUpgradeSLADays       int      `yaml:"routine_upgrade_sla_days"`
	SecurityUpgradeSLADays      int      `yaml:"security_upgrade_sla_days"`
	MaxServiceNameLength        int      `yaml:"max_service_name_length"`
	MaxParametersCount          int      `yaml:"max_parameters_count"`
	MaxRenderedFiles            int      `yaml:"max_rendered_files"`
	MaxRenderedTotalBytes       int      `yaml:"max_rendered_total_bytes"`
	MaxConflictStreakForOffPath int      `yaml:"max_conflict_streak_for_off_path"`
	DefaultGeneratorVersion     string   `yaml:"default_generator_version"`
	RequiredPolicySHA           string   `yaml:"required_policy_sha"`
	AllowedSigningKeyIDs        []string `yaml:"allowed_signing_key_ids"`
	AllowedUnsafeFeatures       []string `yaml:"allowed_unsafe_features"`
	AllowedRuntimes             []string `yaml:"allowed_runtimes"`
	DefaultPageLimit            int      `yaml:"default_page_limit"`
	MaxPageLimit                int      `yaml:"max_page_limit"`
	DefaultTier                 string   `yaml:"default_tier"`
	DefaultReplicas             int      `yaml:"default_replicas"`
	DefaultCPURequest           string   `yaml:"default_cpu_request"`
	DefaultCPULimit             string   `yaml:"default_cpu_limit"`
	DefaultMemoryRequest        string   `yaml:"default_memory_request"`
	DefaultMemoryLimit          string   `yaml:"default_memory_limit"`
}

type CentralizedObservabilityConfig struct {
	Enabled                *bool  `yaml:"enable_centralized_observability"`
	LokiURL                string `yaml:"loki_url"`
	TempoURL               string `yaml:"tempo_url"`
	PrometheusURL          string `yaml:"prometheus_url"`
	DefaultStepSeconds     int    `yaml:"default_step_seconds"`
	MaxStepSeconds         int    `yaml:"max_step_seconds"`
	DefaultAppLogLimit     int    `yaml:"default_app_log_limit"`
	RequestTimeoutSeconds  int    `yaml:"request_timeout_seconds"`
	MaxResponseBytes       int    `yaml:"max_response_bytes"`
	DefaultLookbackSeconds int    `yaml:"default_lookback_seconds"`
	MaxLookbackSeconds     int    `yaml:"max_lookback_seconds"`
	MaxSearchLength        int    `yaml:"max_search_length"`
	MaxServiceLength       int    `yaml:"max_service_length"`
	MaxSpans               int    `yaml:"max_spans"`
	MaxAttributesPerSpan   int    `yaml:"max_attributes_per_span"`
	MaxAttributeValueBytes int    `yaml:"max_attribute_value_bytes"`
	MaxBottlenecks         int    `yaml:"max_bottlenecks"`

	AllowedPrivateCIDRs []string `yaml:"allowed_private_cidrs"`

	WorkerIntervalSeconds int     `yaml:"worker_interval_seconds"`
	WorkerBatch           int     `yaml:"worker_batch"`
	WorkerLeaseSeconds    int     `yaml:"worker_lease_seconds"`
	TailIntervalSeconds   int     `yaml:"tail_interval_seconds"`
	ResultRetentionHours  int     `yaml:"result_retention_hours"`
	SaturationPercent     float64 `yaml:"saturation_percent"`
	ErrorRateFactor       float64 `yaml:"error_rate_factor"`
	StatusWindowSeconds   int     `yaml:"status_window_seconds"`
	HostAlertPercent      int     `yaml:"host_alert_percent"`
	HostTopN              int     `yaml:"host_top_n"`
	RegionDegradedPercent int     `yaml:"region_degraded_percent"`
	UptimeDays            int     `yaml:"uptime_days"`
	UptimeDownSeconds     int     `yaml:"uptime_down_seconds"`
}

type MessagingConfig struct {
	URL                    string  `yaml:"url"`
	Stream                 string  `yaml:"stream"`
	Subject                string  `yaml:"subject"`
	RetentionHours         int     `yaml:"retention_hours"`
	MaxAttempts            int     `yaml:"consumer_max_attempts"`
	InitialIntervalMs      int     `yaml:"consumer_initial_interval_ms"`
	BackoffMultiplier      float64 `yaml:"consumer_backoff_multiplier"`
	ProcessingDeadlineSecs int     `yaml:"consumer_deadline_seconds"`
	DeadLetterSubject      string  `yaml:"dead_letter_subject"`
	OutboxRelayIntervalMs  int     `yaml:"outbox_relay_interval_ms"`
	OutboxRelayBatch       int     `yaml:"outbox_relay_batch"`
	OutboxMaxAttempts      int     `yaml:"outbox_max_attempts"`
}

type AppConfig struct {
	Messaging                MessagingConfig                `yaml:"messaging"`
	Environment              string                         `yaml:"environment"`
	Server                   ServerConfig                   `yaml:"server"`
	Database                 DatabaseConfig                 `yaml:"database"`
	Redis                    RedisConfig                    `yaml:"redis"`
	Auth                     AuthConfig                     `yaml:"auth"`
	Kubernetes               KubernetesConfig               `yaml:"kubernetes"`
	Snapshot                 SnapshotConfig                 `yaml:"snapshot"`
	ArgoCD                   ArgoCDConfig                   `yaml:"argocd"`
	GitRevert                GitRevertConfig                `yaml:"git_revert"`
	Rollback                 RollbackConfig                 `yaml:"rollback"`
	SLOManagement            SLOManagementConfig            `yaml:"slo_management"`
	IaC                      IaCConfig                      `yaml:"iac"`
	CostAllocation           CostAllocationConfig           `yaml:"cost_allocation"`
	ServerDeployment         ServerDeploymentConfig         `yaml:"server_deployment"`
	GCP                      GCPConfig                      `yaml:"gcp"`
	RBAC                     RBACConfig                     `yaml:"rbac"`
	Identity                 IdentityConfig                 `yaml:"identity_integration"`
	ImageSecurity            ImageSecurityConfig            `yaml:"image_security"`
	EnvironmentManagement    EnvironmentManagementConfig    `yaml:"environment_management"`
	Observability            ObservabilityConfig            `yaml:"observability"`
	DRCLI                    DRCLIConfig                    `yaml:"dr_cli"`
	FeatureFlags             FeatureFlags                   `yaml:"feature_flags"`
	Endpoints                EndpointsConfig                `yaml:"endpoints"`
	API                      APIConfig                      `yaml:"api"`
	Temporal                 TemporalConfig                 `yaml:"temporal"`
	PlatformAuditTrail       PlatformAuditTrailConfig       `yaml:"platform_audit_trail"`
	SecretsManagement        SecretsManagementConfig        `yaml:"secrets_management"`
	IncidentManagement       IncidentManagementConfig       `yaml:"incident_management"`
	CentralizedObservability CentralizedObservabilityConfig `yaml:"centralized_observability"`
	ServiceTemplates         ServiceTemplatesConfig         `yaml:"service_templates"`
	SourceControl            SourceControlIntegrationConfig `yaml:"source_control_integration"`
	Build                    BuildConfig                    `yaml:"build"`
	DeploymentOrchestrator   DeploymentOrchestratorConfig   `yaml:"deployment_orchestrator"`
	ServiceCatalog           ServiceCatalogConfig           `yaml:"service_catalog"`
	Routing                  RoutingConfig                  `yaml:"routing"`
	SelfService              SelfServiceConfig              `yaml:"self_service"`
	AWS                      AWSConfig                      `yaml:"aws"`
	Mesh                     MeshConfig                     `yaml:"mesh"`
}

type BuildConfig struct {
	ServerEnabled           bool     `yaml:"server_enabled"`
	ServerExecutor          string   `yaml:"server_executor"`
	HostAllowedEnvironments []string `yaml:"host_allowed_environments"`
	IsolatedNamespace       string   `yaml:"isolated_namespace"`
	IsolatedBuilderImage    string   `yaml:"isolated_builder_image"`
	IsolatedFetchImage      string   `yaml:"isolated_fetch_image"`
	IsolatedDeadlineSeconds int64    `yaml:"isolated_deadline_seconds"`
	IsolatedTTLSeconds      int32    `yaml:"isolated_ttl_seconds"`
	IsolatedCPURequest      string   `yaml:"isolated_cpu_request"`
	IsolatedCPULimit        string   `yaml:"isolated_cpu_limit"`
	IsolatedMemoryRequest   string   `yaml:"isolated_memory_request"`
	IsolatedMemoryLimit     string   `yaml:"isolated_memory_limit"`
	IsolatedPollSeconds     int      `yaml:"isolated_poll_seconds"`
	IsolatedEphemeralReq    string   `yaml:"isolated_ephemeral_request"`
	IsolatedEphemeralLimit  string   `yaml:"isolated_ephemeral_limit"`
	IsolatedWorkspaceLimit  string   `yaml:"isolated_workspace_size_limit"`
	IsolatedNetworkPolicy   string   `yaml:"isolated_network_policy"`
	KeepImages              bool     `yaml:"keep_images"`
	CIEnabled               bool     `yaml:"ci_enabled"`
	ImageRepositoryPrefix   string   `yaml:"image_repository_prefix"`
	AllowedRegistries       []string `yaml:"allowed_registries"`
	ClusterNodeContainer    string   `yaml:"cluster_node_container"`
	WorkspaceRoot           string   `yaml:"workspace_root"`
	CIWorkflowID            string   `yaml:"ci_workflow_id"`
	CIArtifactName          string   `yaml:"ci_artifact_name"`
	BatchSize               int      `yaml:"batch_size"`
	WorkerIntervalSeconds   int      `yaml:"worker_interval_seconds"`
	WorkerTickTimeoutSecs   int      `yaml:"worker_tick_timeout_seconds"`
	WorkerShutdownSecs      int      `yaml:"worker_shutdown_timeout_seconds"`
	MaxConcurrentBuilds     int      `yaml:"max_concurrent_builds"`
	ClaimLeaseSeconds       int      `yaml:"claim_lease_seconds"`
	CIPollIntervalSeconds   int      `yaml:"ci_poll_interval_seconds"`
	StageTimeoutSeconds     int      `yaml:"stage_timeout_seconds"`
	TotalDeadlineSeconds    int      `yaml:"total_deadline_seconds"`
	DockerTimeoutSeconds    int      `yaml:"docker_timeout_seconds"`
	MaxLogBytes             int      `yaml:"max_log_bytes"`
	MaxArchiveBytes         int      `yaml:"max_archive_bytes"`
	MaxExtractBytes         int64    `yaml:"max_extract_bytes"`
	MaxExtractFiles         int      `yaml:"max_extract_files"`
	MaxExtractDepth         int      `yaml:"max_extract_depth"`
	MaxExtractPathLen       int      `yaml:"max_extract_path_len"`
	ExtractDirMode          uint32   `yaml:"extract_dir_mode"`
}

func resolveConfigPaths(configPathOrDir string) (string, string) {
	if configPathOrDir == "" {
		configPathOrDir = "config"
	}
	if fi, err := os.Stat(configPathOrDir); err == nil && fi.IsDir() {
		return configPathOrDir, fmt.Sprintf("%s/default.yaml", configPathOrDir)
	}
	if strings.HasSuffix(configPathOrDir, ".yaml") || strings.HasSuffix(configPathOrDir, ".yml") {
		return filepath.Dir(configPathOrDir), configPathOrDir
	}
	return configPathOrDir, configPathOrDir
}

func LoadConfig(configPathOrDir string) (*AppConfig, error) {
	configDir, defaultFile := resolveConfigPaths(configPathOrDir)
	data, err := os.ReadFile(defaultFile)
	if err != nil {
		return nil, fmt.Errorf("failed to read default config at %s: %w", defaultFile, err)
	}
	var cfg AppConfig
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("failed to parse default yaml config: %w", err)
	}
	loadOptionalYAML(fmt.Sprintf("%s/feature-flags.yaml", configDir), &cfg.FeatureFlags)
	loadOptionalYAML(fmt.Sprintf("%s/endpoints.yaml", configDir), &cfg.Endpoints)
	loadOptionalRoutePaths(fmt.Sprintf("%s/endpoints.yaml", configDir), &cfg.Endpoints)
	applyEnvironmentOverrides(&cfg)
	if err := validateConfig(&cfg); err != nil {
		return nil, fmt.Errorf("config validation failed: %w", err)
	}
	return &cfg, nil
}

func loadOptionalYAML[T any](path string, dst *T) {
	if data, err := os.ReadFile(path); err == nil {
		_ = yaml.Unmarshal(data, dst)
	}
}

func loadOptionalRoutePaths(path string, dst *EndpointsConfig) {
	if data, err := os.ReadFile(path); err == nil {
		var raw struct {
			Routes map[string]map[string]string `yaml:"routes"`
		}
		if yaml.Unmarshal(data, &raw) == nil && len(raw.Routes) > 0 {
			dst.RoutePaths = raw.Routes
		}
	}
}

type strEnvBinding struct {
	env string
	dst *string
}

type intEnvBinding struct {
	env string
	dst *int
}

type boolEnvBinding struct {
	env string
	dst *bool
}

func applyEnvironmentOverrides(cfg *AppConfig) {
	applyIntEnvOverrides(cfg)
	applyCoreStringEnvOverrides(cfg)
	applySecurityEnvOverrides(cfg)
	applyBuildEnvOverrides(cfg)
	applyGitRevertEnvOverrides(cfg)
	applyRBACAndIntegrationEnvOverrides(cfg)
	applySLOManagementEnvOverrides(cfg)
	applyBoolEnvOverrides(cfg)
	applyRedisSentinelEnvOverrides(cfg)
	applyFallbackEnvOverrides(cfg)
	applyEnvMgmtOverrides(cfg)
	applyTemporalOverrides(cfg)
	ApplyPlatformAuditTrailDefaults(&cfg.PlatformAuditTrail)
	applyAPIDefaults(cfg)
}

func BuildRevision() string { return strings.TrimSpace(os.Getenv("APP_BUILD_REVISION")) }

// HasSetting reports whether the environment already provides a setting.
func HasSetting(name string) bool { return os.Getenv(name) != "" }

func DevGatewayPassword() string { return os.Getenv("IDP_DEV_GATEWAY_PASSWORD") }

func TestDatabaseURL() string {
	if v := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL")); v != "" {
		return v
	}
	return strings.TrimSpace(os.Getenv("DATABASE_URL"))
}

func applyIntEnvOverrides(cfg *AppConfig) {
	bindings := []intEnvBinding{
		{"PORT", &cfg.Server.Port},
		{"ADMIN_PORT", &cfg.Server.AdminPort},
		{"METRICS_PORT", &cfg.Server.MetricsPort},
		{"DEPLOY_EXPOSE_PUBLIC_PORT", &cfg.DeploymentOrchestrator.Expose.PublicPort},
	}
	for _, b := range bindings {
		if raw := os.Getenv(b.env); raw != "" {
			if p, err := strconv.Atoi(raw); err == nil && p > 0 {
				*b.dst = p
			}
		}
	}
	if cfg.Server.MetricsPort <= 0 {
		cfg.Server.MetricsPort = 9090
	}
}

func applyBuildEnvOverrides(cfg *AppConfig) {
	applyEnvBindings([]strEnvBinding{
		{"BUILD_SERVER_EXECUTOR", &cfg.Build.ServerExecutor},
		{"BUILD_IMAGE_REPOSITORY_PREFIX", &cfg.Build.ImageRepositoryPrefix},
		{"DEPLOY_EXPOSE_HOST_PATTERN", &cfg.DeploymentOrchestrator.Expose.HostPattern},
		{"BUILD_CLUSTER_NODE_CONTAINER", &cfg.Build.ClusterNodeContainer},
		{"BUILD_WORKSPACE_ROOT", &cfg.Build.WorkspaceRoot},
	})
	if v := os.Getenv("BUILD_HOST_ALLOWED_ENVIRONMENTS"); v != "" {
		cfg.Build.HostAllowedEnvironments = strings.Split(v, ",")
	}
}

func applySecurityEnvOverrides(cfg *AppConfig) {
	if v := strings.TrimSpace(os.Getenv("CENTRALIZED_OBSERVABILITY_ALLOWED_PRIVATE_CIDRS")); v != "" {
		cfg.CentralizedObservability.AllowedPrivateCIDRs = strings.Split(v, ",")
	}
	if v := strings.TrimSpace(os.Getenv("IDENTITY_HTTP_ALLOWED_PRIVATE_CIDRS")); v != "" {
		cfg.Identity.HTTPAllowedPrivateCIDRs = strings.Split(v, ",")
	}
	applyEnvBindings([]strEnvBinding{
		{"SECRETS_ALLOWED_DATABASE_HOSTS", &cfg.SecretsManagement.AllowedDatabaseHosts},
		{"INCIDENT_WEBHOOK_TOKENS", &cfg.IncidentManagement.WebhookTokens},
		{"INCIDENT_PAGER_TARGETS", &cfg.IncidentManagement.PagerTargets},
		{"LOKI_URL", &cfg.CentralizedObservability.LokiURL},
		{"SERVICE_TEMPLATES_SCM_URL", &cfg.ServiceTemplates.SCMURL},
		{"SERVICE_TEMPLATES_SCM_TOKEN", &cfg.ServiceTemplates.SCMToken},
		{"ROUTING_GITOPS_TOKEN", &cfg.Routing.GitOpsToken},
		{"SERVICE_TEMPLATES_SCM_SIGNING_SECRET", &cfg.ServiceTemplates.SCMSigningSecret},
		{"SERVICE_TEMPLATES_CI_URL", &cfg.ServiceTemplates.CIURL},
		{"SERVICE_TEMPLATES_CI_TOKEN", &cfg.ServiceTemplates.CIToken},
		{"SERVICE_TEMPLATES_WORKLOAD_API_URL", &cfg.ServiceTemplates.WorkloadAPIURL},
		{"SERVICE_TEMPLATES_WORKLOAD_API_TOKEN", &cfg.ServiceTemplates.WorkloadAPIToken},
		{"TEMPO_URL", &cfg.CentralizedObservability.TempoURL},
		{"SOURCE_CONTROL_TENANT_ALLOWED_HOSTS", &cfg.SourceControl.TenantAllowedHosts},
		{"SOURCE_CONTROL_LEGACY_TENANT_ID", &cfg.SourceControl.LegacyImportTenantID},
		{"SOURCE_CONTROL_PUBLIC_BASE_URL", &cfg.SourceControl.PublicBaseURL},
		{"IMAGE_SECURITY_SCANNER_URL", &cfg.ImageSecurity.SelfHostedScannerURL},
		{"IMAGE_SECURITY_TRIVY_BINARY", &cfg.ImageSecurity.TrivyBinary},
		{"IMAGE_SECURITY_ENFORCEMENT", &cfg.ImageSecurity.Enforcement},
		{"SOURCE_CONTROL_LOCAL_WORKSPACE_ROOT", &cfg.SourceControl.LocalWorkspaceRoot},
	})
}

func applyCoreStringEnvOverrides(cfg *AppConfig) {
	for _, b := range []strEnvBinding{
		{"DATABASE_URL", &cfg.Database.URL},
		{"MESSAGING_URL", &cfg.Messaging.URL},
		{"REDIS_ADDR", &cfg.Redis.Address},
		{"JWT_SECRET", &cfg.Auth.JWTSecret},
		{"AUTH_ISSUER", &cfg.Auth.Issuer},
		{"KUBERNETES_API_URL", &cfg.Kubernetes.Endpoint},
		{"KUBECONFIG", &cfg.Kubernetes.KubeconfigPath},
		{"ARGOCD_SERVER_URL", &cfg.ArgoCD.Endpoint},
		{"ARGOCD_TOKEN", &cfg.ArgoCD.Token},
		{"GITOPS_WEBHOOK_SECRET", &cfg.ArgoCD.WebhookSecret},
		{"OTEL_EXPORTER_OTLP_ENDPOINT", &cfg.Observability.OTLPEndpoint},
		{"OTEL_LOGS_EXPORTER", &cfg.Observability.LogsExporter},
		{"PROMETHEUS_URL", &cfg.Observability.PrometheusURL},
		{"OBSERVABILITY_SNAPSHOT_HMAC_KEY", &cfg.Observability.SnapshotHMACKey},
		{"GOOGLE_CLOUD_PROJECT", &cfg.GCP.ProjectID},
		{"CLOUD_SQL_ADMIN_BASE_URL", &cfg.GCP.CloudSQLAdminURL},
		{"CLOUD_DNS_BASE_URL", &cfg.GCP.CloudDNSURL},
		{"GOOGLE_OAUTH_ACCESS_TOKEN", &cfg.GCP.OAuthAccessToken},
		{"CLOUD_DNS_MANAGED_ZONE", &cfg.GCP.CloudDNSZone},
		{"CLOUD_DNS_RECORD_NAME", &cfg.GCP.CloudDNSRecordName},
		{"SERVER_DEPLOYMENT_ACME_EMAIL", &cfg.ServerDeployment.ACMEEmail},
		{"SERVER_DEPLOYMENT_ACME_DIRECTORY_URL", &cfg.ServerDeployment.ACMEDirectoryURL},
		{"SERVER_DEPLOYMENT_TRAEFIK_IMAGE", &cfg.ServerDeployment.TraefikImage},
		{"STANDBY_LOAD_BALANCER_IP", &cfg.GCP.StandbyLBIP},
		{"PRIMARY_LOAD_BALANCER_IP", &cfg.GCP.PrimaryLBIP},
	} {
		if v := os.Getenv(b.env); v != "" {
			*b.dst = v
		}
	}
}

func applyGitRevertEnvOverrides(cfg *AppConfig) {
	applyEnvBindings([]strEnvBinding{
		{"GIT_REVERT_API_URL", &cfg.GitRevert.Endpoint},
		{"GIT_REVERT_TOKEN", &cfg.GitRevert.Token},
		{"GIT_REVERT_REPOSITORY", &cfg.GitRevert.Repository},
		{"GIT_REVERT_BASE_BRANCH", &cfg.GitRevert.BaseBranch},
		{"GIT_REVERT_PROVIDER", &cfg.GitRevert.Provider},
		{"ROLLBACK_NOTIFY_ROUTING_KEY", &cfg.Rollback.Notify.RoutingKey},
		{"ROLLBACK_NOTIFY_URL", &cfg.Rollback.Notify.URL},
		{"ROLLBACK_PROBE_URL", &cfg.Rollback.Probe.URL},
		{"ROLLBACK_FEATURE_FLAGS_URL", &cfg.Rollback.FeatureFlags.Endpoint},
		{"ROLLBACK_FEATURE_FLAGS_TOKEN", &cfg.Rollback.FeatureFlags.Token},
		{"ROLLBACK_FORENSICS_ACCESS_KEY", &cfg.Rollback.Forensics.AccessKey},
		{"ROLLBACK_FORENSICS_SECRET_KEY", &cfg.Rollback.Forensics.SecretKey},
		{"COST_ALLOCATION_OPERATOR_TENANT_ID", &cfg.CostAllocation.OperatorTenantID},
		{"IAC_RUNNER_URL", &cfg.IaC.Runner.URL},
		{"IAC_RUNNER_TOKEN", &cfg.IaC.Runner.Token},
		{"IAC_EVENTS_PUBLISHER_URL", &cfg.IaC.Outbox.PublisherURL},
		{"IAC_EVENTS_PUBLISHER_TOKEN", &cfg.IaC.Outbox.PublisherToken},
	})
}

func applyRBACAndIntegrationEnvOverrides(cfg *AppConfig) {
	for _, b := range []strEnvBinding{
		{"PAGERDUTY_ENDPOINT", &cfg.RBAC.PagerDutyEndpoint},
		{"PAGERDUTY_API_TOKEN", &cfg.RBAC.PagerDutyAPIToken},
		{"JIRA_ENDPOINT", &cfg.RBAC.JiraEndpoint},
		{"JIRA_API_TOKEN", &cfg.RBAC.JiraAPIToken},
		{"SIEM_WEBHOOK_URL", &cfg.RBAC.SIEMWebhookURL},
		{"SIEM_API_TOKEN", &cfg.RBAC.SIEMAPIToken},
		{"RBAC_FEDERATION_HMAC_SECRET", &cfg.RBAC.FederationHMACSecret},
		{"RBAC_TASK_LEASE_HMAC_SECRET", &cfg.RBAC.TaskLeaseHMACSecret},
		{"OIDC_INTROSPECT_ENDPOINT", &cfg.RBAC.OIDCIntrospectEndpoint},
		{"OIDC_CLIENT_ID", &cfg.RBAC.OIDCClientID},
		{"OIDC_CLIENT_SECRET", &cfg.RBAC.OIDCClientSecret},
		{"RBAC_BOOTSTRAP_SECRET", &cfg.RBAC.BootstrapSecret},
		{"DR_API_BASE_URL", &cfg.DRCLI.APIBaseURL},
		{"DR_TENANT_ID", &cfg.DRCLI.TenantID},
		{"DR_AUTH_TOKEN", &cfg.DRCLI.AuthToken},
		{"IDENTITY_DIRECTORY_BASE_URL", &cfg.Identity.DirectoryBaseURL},
		{"IDENTITY_WIF_BASE_URL", &cfg.Identity.WIFBaseURL},
		{"IDENTITY_GIT_HOST_BASE_URL", &cfg.Identity.GitHostBaseURL},
		{"IDENTITY_CLIENT_BEARER_TOKEN", &cfg.Identity.ClientBearerToken},
	} {
		if v := os.Getenv(b.env); v != "" {
			*b.dst = v
		}
	}
}

func applySLOManagementEnvOverrides(cfg *AppConfig) {
	applyEnvBindings([]strEnvBinding{
		{"SLO_PROMETHEUS_URL", &cfg.Observability.PrometheusURL},
		{"SLO_PROMETHEUS_BEARER_TOKEN", &cfg.SLOManagement.PromQL.BearerToken},
		{"SLO_PAGERDUTY_ENDPOINT", &cfg.SLOManagement.Notifier.PagerDutyEndpoint},
		{"SLO_PAGERDUTY_ROUTING_KEY", &cfg.SLOManagement.Notifier.PagerDutyRoutingKey},
		{"SLO_JIRA_ENDPOINT", &cfg.SLOManagement.Notifier.JiraEndpoint},
		{"SLO_JIRA_API_TOKEN", &cfg.SLOManagement.Notifier.JiraAPIToken},
		{"SLO_JIRA_PROJECT_KEY", &cfg.SLOManagement.Notifier.JiraProjectKey},
	})
}

func applyBoolEnvOverrides(cfg *AppConfig) {
	for _, b := range []boolEnvBinding{
		{"ENABLE_CANARY_ROLLOUTS", &cfg.FeatureFlags.EnableCanaryRollouts},
		{"ENABLE_MESH_ROUTING", &cfg.FeatureFlags.EnableMeshRouting},
		{"ENABLE_DR_FENCING_BRIDGE", &cfg.FeatureFlags.EnableDRFencingBridge},
		{"ENABLE_PROMETHEUS_ANALYSIS_GATE", &cfg.FeatureFlags.EnablePrometheusAnalysisGate},
		{"RBAC_CHANGE_FREEZE_ACTIVE", &cfg.RBAC.ChangeFreezeActive},
		{"RBAC_REQUIRE_STEP_UP_MFA", &cfg.RBAC.RequireStepUpMFA},
		{"API_RATELIMIT_TRUST_FORWARDED_FOR", &cfg.API.RateLimit.TrustForwardedFor},
		{"TEMPORAL_ENABLED", &cfg.Temporal.Enabled},
		{"BUILD_SERVER_ENABLED", &cfg.Build.ServerEnabled},
	} {
		if v := os.Getenv(b.env); v != "" {
			*b.dst = strings.EqualFold(v, "true")
		}
	}
	if raw := strings.TrimSpace(os.Getenv("IDP_DISABLED_INTEGRATIONS")); raw != "" {
		if cfg.FeatureFlags.Integrations == nil {
			cfg.FeatureFlags.Integrations = make(map[string]bool)
		}
		for _, item := range strings.Split(raw, ",") {
			if trimmed := strings.TrimSpace(item); trimmed != "" {
				cfg.FeatureFlags.Integrations[trimmed] = false
			}
		}
	}
}

func applyRedisSentinelEnvOverrides(cfg *AppConfig) {
	if sentinelAddrs := os.Getenv("REDIS_SENTINEL_ADDRS"); sentinelAddrs != "" {
		parts := strings.Split(sentinelAddrs, ",")
		cleaned := make([]string, 0, len(parts))
		for _, part := range parts {
			if trimmed := strings.TrimSpace(part); trimmed != "" {
				cleaned = append(cleaned, trimmed)
			}
		}
		cfg.Redis.SentinelAddrs = cleaned
	}
	if sentinelMaster := os.Getenv("REDIS_SENTINEL_MASTER"); sentinelMaster != "" {
		cfg.Redis.SentinelMaster = strings.TrimSpace(sentinelMaster)
	}
}

func applyFallbackEnvOverrides(cfg *AppConfig) {
	if env := os.Getenv("ENVIRONMENT"); env != "" {
		cfg.Environment = env
	} else if appEnv := os.Getenv("APP_ENV"); appEnv != "" {
		cfg.Environment = appEnv
	}
	if cfg.Identity.ClientBearerToken == "" && cfg.GCP.OAuthAccessToken != "" {
		cfg.Identity.ClientBearerToken = cfg.GCP.OAuthAccessToken
	}
}

func applyAPIDefaults(cfg *AppConfig) {
	d := DefaultAPIConfig()
	applyAPIContractDefaults(cfg, d)
	applyAPILimitDefaults(cfg, d)
	applyAPIPolicyDefaults(cfg, d)
}

func applyAPIContractDefaults(cfg *AppConfig, d APIConfig) {
	if cfg.API.ProblemBaseURI == "" {
		cfg.API.ProblemBaseURI = d.ProblemBaseURI
	}
	if cfg.API.Idempotency.RetentionSeconds <= 0 {
		cfg.API.Idempotency.RetentionSeconds = d.Idempotency.RetentionSeconds
	}
	if cfg.API.Idempotency.LeaseSeconds <= 0 {
		cfg.API.Idempotency.LeaseSeconds = d.Idempotency.LeaseSeconds
	}
	if cfg.API.Idempotency.RetryAfterSeconds <= 0 {
		cfg.API.Idempotency.RetryAfterSeconds = d.Idempotency.RetryAfterSeconds
	}
	if cfg.API.Idempotency.KeyMaxLength <= 0 {
		cfg.API.Idempotency.KeyMaxLength = d.Idempotency.KeyMaxLength
	}
	if cfg.API.RequestID.Format == "" {
		cfg.API.RequestID.Format = d.RequestID.Format
	}
	if cfg.API.Timestamp.Precision == "" {
		cfg.API.Timestamp.Precision = d.Timestamp.Precision
	}
}

func applyAPILimitDefaults(cfg *AppConfig, d APIConfig) {
	if cfg.API.Limits.MaxBodyBytes <= 0 {
		cfg.API.Limits.MaxBodyBytes = d.Limits.MaxBodyBytes
	}
	if cfg.API.Limits.MaxHeaderBytes <= 0 {
		cfg.API.Limits.MaxHeaderBytes = d.Limits.MaxHeaderBytes
	}
	if cfg.API.Limits.MaxJSONDepth <= 0 {
		cfg.API.Limits.MaxJSONDepth = d.Limits.MaxJSONDepth
	}
	if cfg.API.Limits.MaxArrayItems <= 0 {
		cfg.API.Limits.MaxArrayItems = d.Limits.MaxArrayItems
	}
	if cfg.API.RateLimit.PreAuthRPS <= 0 {
		cfg.API.RateLimit.PreAuthRPS = d.RateLimit.PreAuthRPS
	}
	if cfg.API.RateLimit.PreAuthBurst <= 0 {
		cfg.API.RateLimit.PreAuthBurst = d.RateLimit.PreAuthBurst
	}
	if cfg.API.RateLimit.PrincipalRPS <= 0 {
		cfg.API.RateLimit.PrincipalRPS = d.RateLimit.PrincipalRPS
	}
	if cfg.API.RateLimit.PrincipalBurst <= 0 {
		cfg.API.RateLimit.PrincipalBurst = d.RateLimit.PrincipalBurst
	}
}

func applyAPIPolicyDefaults(cfg *AppConfig, d APIConfig) {
	if cfg.API.RateLimit.AgentRPS <= 0 {
		cfg.API.RateLimit.AgentRPS = d.RateLimit.AgentRPS
	}
	if cfg.API.RateLimit.AgentBurst <= 0 {
		cfg.API.RateLimit.AgentBurst = d.RateLimit.AgentBurst
	}
	if cfg.API.RateLimit.RetryAfterSeconds <= 0 {
		cfg.API.RateLimit.RetryAfterSeconds = d.RateLimit.RetryAfterSeconds
	}
	applyAPIPagingAndMiscDefaults(cfg, d)
}

func applyAPIPagingAndMiscDefaults(cfg *AppConfig, d APIConfig) {
	if cfg.API.Page.DefaultLimit <= 0 {
		cfg.API.Page.DefaultLimit = d.Page.DefaultLimit
	}
	if cfg.API.Page.MaxLimit <= 0 {
		cfg.API.Page.MaxLimit = d.Page.MaxLimit
	}
	if v := os.Getenv("API_PAGE_CURSOR_SECRET"); v != "" {
		cfg.API.Page.CursorSecret = v
	}
	if v := os.Getenv("API_IDEMPOTENCY_FINGERPRINT_KEY"); v != "" {
		cfg.API.Idempotency.FingerprintKey = v
	}
	if v := os.Getenv("API_IDEMPOTENCY_STORE"); v != "" {
		cfg.API.Idempotency.Store = v
	}
	if cfg.API.Batch.MaxItems <= 0 {
		cfg.API.Batch.MaxItems = d.Batch.MaxItems
	}
	if cfg.API.Errors.MaxItems <= 0 {
		cfg.API.Errors.MaxItems = d.Errors.MaxItems
	}
	if cfg.API.TX.RetryBudget <= 0 {
		cfg.API.TX.RetryBudget = d.TX.RetryBudget
	}
	if cfg.API.Plan.TTLSeconds <= 0 {
		cfg.API.Plan.TTLSeconds = d.Plan.TTLSeconds
	}
	applyAPIDeadlineDefaults(cfg, d)
}

func applyAPIDeadlineDefaults(cfg *AppConfig, d APIConfig) {
	if cfg.API.Deadlines.DefaultSeconds <= 0 {
		cfg.API.Deadlines.DefaultSeconds = d.Deadlines.DefaultSeconds
	}
	if cfg.API.Deadlines.ReadSeconds <= 0 {
		cfg.API.Deadlines.ReadSeconds = d.Deadlines.ReadSeconds
	}
	if cfg.API.Deadlines.WriteSeconds <= 0 {
		cfg.API.Deadlines.WriteSeconds = d.Deadlines.WriteSeconds
	}
	if cfg.API.Deadlines.WebhookSeconds <= 0 {
		cfg.API.Deadlines.WebhookSeconds = d.Deadlines.WebhookSeconds
	}
}

func applyEnvMgmtOverrides(cfg *AppConfig) {
	em := &cfg.EnvironmentManagement
	applyEnvBindings([]strEnvBinding{
		{"ENV_MGMT_RM_BASE_URL", &em.ResourceManagerBaseURL},
		{"ENV_MGMT_SU_BASE_URL", &em.ServiceUsageBaseURL},
		{"ENV_MGMT_CB_BASE_URL", &em.CloudBillingBaseURL},
		{"ENV_MGMT_GIT_BASE_URL", &em.GitHostBaseURL},
		{"ENV_MGMT_CI_BASE_URL", &em.CIRunnerBaseURL},
		{"ENV_MGMT_ASSET_INVENTORY_BASE_URL", &em.AssetInventoryBaseURL},
		{"ENV_MGMT_IAM_DENY_BASE_URL", &em.IAMDenyBaseURL},
		{"ENV_MGMT_COMPUTE_BASE_URL", &em.ComputeBaseURL},
		{"ENV_MGMT_LOGGING_BASE_URL", &em.LoggingBaseURL},
		{"ENV_MGMT_IAM_BASE_URL", &em.IAMBaseURL},
		{"ENV_MGMT_METADATA_BASE_URL", &em.MetadataServerBaseURL},
		{"ENV_MGMT_GCS_BASE_URL", &em.GCSBaseURL},
		{"ENV_MGMT_KMS_BASE_URL", &em.KMSBaseURL},
		{"ENV_MGMT_GKE_BASE_URL", &em.GKEBaseURL},
		{"ENV_MGMT_CLOUD_DNS_BASE_URL", &em.CloudDNSBaseURL},
		{"ENV_MGMT_IAP_BASE_URL", &em.IAPBaseURL},
		{"ENV_MGMT_CONTROL_PLANE_FAIL_MODE", &em.ControlPlaneFailMode},
		{"ENV_MGMT_GIT_PROVIDER", &em.GitProvider},
		{"ENV_MGMT_GITHUB_OWNER", &em.GitHubOwner},
		{"ENV_MGMT_GITHUB_REPO", &em.GitHubRepo},
		{"ENV_MGMT_GITHUB_BASE_BRANCH", &em.GitHubBaseBranch},
		{"ENV_MGMT_GITLAB_PROJECT_ID", &em.GitLabProjectID},
		{"ENV_MGMT_GITHUB_APP_ID", &em.GitHubAppID},
		{"ENV_MGMT_GITHUB_APP_INSTALLATION_ID", &em.GitHubAppInstallationID},
		{"ENV_MGMT_GITHUB_APP_PRIVATE_KEY_PEM", &em.GitHubAppPrivateKeyPEM},
		{"ENV_MGMT_CLOUD_BUILD_PROJECT_ID", &em.CloudBuildProjectID},
		{"ENV_MGMT_WIF_AUDIENCE", &em.WIFAudience},
		{"ENV_MGMT_RUNTIME_OIDC_TOKEN", &em.RuntimeOIDCToken},
		{"ENV_MGMT_GIT_HOST_TOKEN", &em.GitHostToken},
		{"ENV_MGMT_TF_STATE_BUCKET", &em.TFStateBucket},
		{"ENV_MGMT_TF_STATE_KMS_KEY", &em.TFStateKMSKey},
		{"ENV_MGMT_CLOUD_DNS_ZONE", &em.CloudDNSZone},
		{"ENV_MGMT_CLOUD_DNS_PROJECT_ID", &em.CloudDNSProjectID},
		{"ENV_MGMT_IAP_BACKEND_SERVICE", &em.IAPBackendService},
		{"ENV_MGMT_BEARER_TOKEN", &em.BearerToken},
	})
	if em.BearerToken == "" && cfg.GCP.OAuthAccessToken != "" {
		em.BearerToken = cfg.GCP.OAuthAccessToken
	}
}

func applyEnvBindings(bindings []strEnvBinding) {
	for _, b := range bindings {
		if v := os.Getenv(b.env); v != "" {
			*b.dst = v
		}
	}
}

func applyTemporalOverrides(cfg *AppConfig) {
	applyEnvBindings([]strEnvBinding{
		{"TEMPORAL_HOST_PORT", &cfg.Temporal.HostPort},
		{"TEMPORAL_NAMESPACE", &cfg.Temporal.Namespace},
		{"TEMPORAL_DEFAULT_TASK_QUEUE", &cfg.Temporal.DefaultTaskQueue},
		{"TEMPORAL_CRITICAL_TASK_QUEUE", &cfg.Temporal.CriticalTaskQueue},
		{"TEMPORAL_BACKGROUND_TASK_QUEUE", &cfg.Temporal.BackgroundTaskQueue},
	})
	if cfg.Temporal.Namespace == "" {
		cfg.Temporal.Namespace = "default"
	}
	if cfg.Temporal.DefaultTaskQueue == "" {
		cfg.Temporal.DefaultTaskQueue = "idp-orchestration-normal"
	}
	if cfg.Temporal.CriticalTaskQueue == "" {
		cfg.Temporal.CriticalTaskQueue = "idp-orchestration-critical"
	}
	if cfg.Temporal.BackgroundTaskQueue == "" {
		cfg.Temporal.BackgroundTaskQueue = "idp-orchestration-background"
	}
	if cfg.Temporal.LeaseTTLSeconds <= 0 {
		cfg.Temporal.LeaseTTLSeconds = 30
	}
	ApplyTemporalRecoveryDefaults(&cfg.Temporal)
}

func ApplyTemporalRecoveryDefaults(t *TemporalConfig) {
	for _, d := range []struct {
		dst *int
		def int
	}{
		{&t.FinalizeTimeoutSeconds, 30},
		{&t.StepResultRetentionHours, 720},
		{&t.OutcomeRecoveryWindowSeconds, 1800},
		{&t.OutcomeReaperIntervalSeconds, 60},
		{&t.OutcomeReaperBatchSize, 50},
	} {
		if *d.dst <= 0 {
			*d.dst = d.def
		}
	}
}

func ApplyPlatformAuditTrailDefaults(c *PlatformAuditTrailConfig) {
	for _, d := range []struct {
		dst *int
		def int
	}{
		{&c.RelayIntervalSeconds, 5},
		{&c.RelayBatchSize, 100},
		{&c.MaxPayloadBytes, 65536},
		{&c.OutboxRetentionDays, 7},
		{&c.HotRetentionDays, 90},
		{&c.RequestTimeoutSeconds, 2},
	} {
		if *d.dst <= 0 {
			*d.dst = d.def
		}
	}
}

func validateConfig(cfg *AppConfig) error {
	if err := validatePortConfig(cfg); err != nil {
		return err
	}
	envLower := strings.ToLower(strings.TrimSpace(cfg.Environment))
	if err := validateEndpointAndSecretConfig(cfg, envLower); err != nil {
		return err
	}
	if err := cfg.Kubernetes.Docker.Validate(); err != nil {
		return err
	}
	if err := cfg.IaC.Connectors.Validate(); err != nil {
		return err
	}
	if cfg.Auth.MaxTokenTTLSeconds <= 0 {
		cfg.Auth.MaxTokenTTLSeconds = defaultMaxTokenTTLSeconds
	}
	return validateAPISigningConfig(cfg, envLower)
}

func isDevEnvironment(env string) bool {
	switch env {
	case "", "dev", "development", "local", "test":
		return true
	}
	return false
}

func validateAPISigningConfig(cfg *AppConfig, envLower string) error {
	if isDevEnvironment(envLower) {
		warnUnsetAPISigningKeys(cfg)
		return nil
	}
	if strings.TrimSpace(cfg.API.Page.CursorSecret) == "" {
		return fmt.Errorf("api.page.cursor_secret must be set via API_PAGE_CURSOR_SECRET in %s", envLower)
	}
	if strings.TrimSpace(cfg.API.Idempotency.FingerprintKey) == "" {
		return fmt.Errorf("api.idempotency.fingerprint_key must be set via API_IDEMPOTENCY_FINGERPRINT_KEY in %s", envLower)
	}
	if strings.EqualFold(cfg.API.Idempotency.Store, "memory") {
		return fmt.Errorf("api.idempotency.store %q is not supported; use postgres", cfg.API.Idempotency.Store)
	}
	return nil
}

func warnUnsetAPISigningKeys(cfg *AppConfig) {
	if strings.TrimSpace(cfg.API.Page.CursorSecret) == "" {
		log.Printf("WARN api.page.cursor_secret is unset: using a generated per-process key, cursors do not survive restarts or span replicas")
	}
	if strings.TrimSpace(cfg.API.Idempotency.FingerprintKey) == "" {
		log.Printf("WARN api.idempotency.fingerprint_key is unset: using a generated per-process key, fingerprints do not span replicas")
	}
}

func validatePortConfig(cfg *AppConfig) error {
	if cfg.Server.Port < 1 || cfg.Server.Port > 65535 {
		return fmt.Errorf("server port %d out of valid range [1, 65535]", cfg.Server.Port)
	}
	if cfg.Server.AdminPort < 1 || cfg.Server.AdminPort > 65535 {
		return fmt.Errorf("admin port %d out of valid range [1, 65535]", cfg.Server.AdminPort)
	}
	if cfg.Server.Port == cfg.Server.AdminPort {
		return fmt.Errorf("server port and admin port must not collide: %d", cfg.Server.Port)
	}
	return nil
}

func validateEndpointAndSecretConfig(cfg *AppConfig, envLower string) error {
	for _, item := range []struct{ val, msg string }{
		{cfg.Redis.Address, "redis address must not be empty"},
		{cfg.Kubernetes.Endpoint, "kubernetes endpoint must not be empty"},
		{cfg.ArgoCD.Endpoint, "argocd endpoint must not be empty"},
	} {
		if strings.TrimSpace(item.val) == "" {
			return fmt.Errorf("%s", item.msg)
		}
	}
	return validateDatabaseAndJWTSecrets(cfg, envLower, isDevEnvironment(envLower))
}

const (
	minSecretLength = 16
	// The development value once kept in Git, by digest.
	revokedBootstrapSecretSHA256 = "4cb7f650a3689e5214b29d35f7516a6103707068c9be67e046eca4ed619cf0cb"
)

func validateBootstrapSecret(secret, envLower string, isDev bool) error {
	if isDev || secret == "" {
		return nil
	}
	if fmt.Sprintf("%x", sha256.Sum256([]byte(secret))) == revokedBootstrapSecretSHA256 || len(secret) < minSecretLength {
		return fmt.Errorf("rbac.bootstrap_secret must be at least %d characters and not a published value in %s", minSecretLength, envLower)
	}
	return nil
}

func validateDatabaseAndJWTSecrets(cfg *AppConfig, envLower string, isDev bool) error {
	if err := validatePostgresDSN(strings.TrimSpace(cfg.Database.URL), envLower, isDev); err != nil {
		return err
	}
	if err := validateBootstrapSecret(strings.TrimSpace(cfg.RBAC.BootstrapSecret), envLower, isDev); err != nil {
		return err
	}
	jwtSecret := strings.TrimSpace(cfg.Auth.JWTSecret)
	if jwtSecret == "" {
		if !isDev {
			return fmt.Errorf("auth.jwt_secret must be set via JWT_SECRET in %s", envLower)
		}
		log.Printf("WARN auth.jwt_secret is unset; set JWT_SECRET in environment")
		return nil
	}
	if len(jwtSecret) < minSecretLength {
		return fmt.Errorf("jwt secret length must be at least %d characters for security", minSecretLength)
	}
	if !isDev && strings.TrimSpace(cfg.ArgoCD.WebhookSecret) == "" {
		return fmt.Errorf("argocd.webhook_secret must be set via GITOPS_WEBHOOK_SECRET in %s", envLower)
	}
	return nil
}

func validatePostgresDSN(dbURL, envLower string, isDev bool) error {
	if dbURL == "" {
		if !isDev {
			return fmt.Errorf("database.url must be set via DATABASE_URL in %s", envLower)
		}
		log.Printf("WARN database.url is unset; set DATABASE_URL in environment")
		return nil
	}
	if isDev {
		return nil
	}
	hosts, sslmode := parsePostgresHostsAndSSLMode(dbURL)
	if sslmode == "disable" {
		return fmt.Errorf("database.url must not disable TLS (sslmode=disable) in %s", envLower)
	}
	if !allLoopbackHosts(hosts) && sslmode != "verify-full" && sslmode != "verify-ca" {
		return fmt.Errorf("database.url for non-loopback host in %s must set sslmode=verify-full or sslmode=verify-ca (got %q)", envLower, sslmode)
	}
	return nil
}

func parsePostgresHostsAndSSLMode(dsn string) ([]string, string) {
	if strings.Contains(dsn, "://") {
		if u, err := url.Parse(dsn); err == nil {
			q := u.Query()
			sslmode := strings.ToLower(strings.TrimSpace(q.Get("sslmode")))
			var hosts []string
			for _, h := range strings.Split(u.Host, ",") {
				if host := stripHostPort(h); host != "" {
					hosts = append(hosts, host)
				}
			}
			return hosts, sslmode
		}
	}
	var hosts []string
	sslmode := ""
	for _, field := range strings.Fields(dsn) {
		k, v, ok := strings.Cut(field, "=")
		if !ok {
			continue
		}
		val := strings.Trim(v, "'\"")
		switch strings.ToLower(k) {
		case "sslmode":
			sslmode = strings.ToLower(val)
		case "host":
			for _, h := range strings.Split(val, ",") {
				if host := stripHostPort(h); host != "" {
					hosts = append(hosts, host)
				}
			}
		}
	}
	return hosts, sslmode
}

func stripHostPort(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if host, _, err := net.SplitHostPort(trimmed); err == nil {
		return strings.Trim(host, "[]")
	}
	return strings.Trim(trimmed, "[]")
}

func allLoopbackHosts(hosts []string) bool {
	if len(hosts) == 0 {
		return false
	}
	for _, h := range hosts {
		lower := strings.ToLower(strings.TrimSpace(h))
		if lower == "localhost" {
			continue
		}
		ip := net.ParseIP(lower)
		if ip == nil || !ip.IsLoopback() {
			return false
		}
	}
	return true
}

func (c *AppConfig) PublicBindAddress() string {
	return fmt.Sprintf(":%d", c.Server.Port)
}

func (c *AppConfig) AdminBindAddress() string {
	return fmt.Sprintf("0.0.0.0:%d", c.Server.AdminPort)
}

func (c *AppConfig) MetricsBindAddress() string {
	port := c.Server.MetricsPort
	if port <= 0 {
		port = 9090
	}
	return fmt.Sprintf("0.0.0.0:%d", port)
}

type CLISettings struct {
	ClusterName         string
	APIURL              string
	PortalURL           string
	BootstrapSecret     string
	OTLPEndpoint        string
	SupervisorMode      bool
	PortForwardEnabled  bool
	PortForwardBindAddr string
	ExcludedTargets     string
	SkippedParts        string
	LocalAPIPort        string
	LocalAdminPort      string
	LocalMetricsPort    string
	LocalPortalPort     string
	LocalNamespace      string
	RepoRoot            string
	BindTimeout         time.Duration
	RetryBaseDelay      time.Duration
	RetryMaxDelay       time.Duration
	HealthInterval      time.Duration
	ProbeTimeout        time.Duration
	ProbeGrace          time.Duration
	StopGrace           time.Duration
	MissedThreshold     int
	RetryBudgetRatio    float64
	EventQueueSize      int
	TenantID            string
}

func envSettingOrDefault(key string, fallback string) string {
	val, ok := os.LookupEnv(key)
	if !ok {
		return fallback
	}
	trimmed := strings.TrimSpace(val)
	if trimmed == "" {
		return fallback
	}
	return trimmed
}

func envDurationOrDefault(key string, fallback time.Duration) time.Duration {
	if raw := envSettingOrDefault(key, ""); raw != "" {
		if parsed, err := time.ParseDuration(raw); err == nil && parsed > 0 {
			return parsed
		}
	}
	return fallback
}

func envBoolOrDefault(key string, fallback bool) bool {
	if raw := envSettingOrDefault(key, ""); raw != "" {
		switch strings.ToLower(raw) {
		case "1", "true", "yes", "on":
			return true
		case "0", "false", "no", "off":
			return false
		}
	}
	return fallback
}

func envIntOrDefault(key string, fallback int) int {
	if raw := envSettingOrDefault(key, ""); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			return parsed
		}
	}
	return fallback
}

func LoadCLISettings() CLISettings {
	return CLISettings{
		ClusterName:         envSettingOrDefault("IDP_CLUSTER_NAME", "idp-cluster"),
		TenantID:            envSettingOrDefault("IDP_TENANT_ID", envSettingOrDefault("DEV_TENANT_ID", "tenant-fintech")),
		APIURL:              envSettingOrDefault("IDP_API_URL", "http://127.0.0.1:8080"),
		PortalURL:           envSettingOrDefault("IDP_PORTAL_URL", "http://127.0.0.1:7007"),
		BootstrapSecret:     envSettingOrDefault("RBAC_BOOTSTRAP_SECRET", ""),
		OTLPEndpoint:        envSettingOrDefault("IDP_OTLP_ENDPOINT", "127.0.0.1:4318"),
		SupervisorMode:      envBoolOrDefault("IDP_INTERNAL_SUPERVISOR", false),
		PortForwardEnabled:  envBoolOrDefault("IDP_PORT_FORWARD_ENABLED", true),
		PortForwardBindAddr: envSettingOrDefault("IDP_PF_BIND_ADDR", "127.0.0.1"),
		ExcludedTargets:     envSettingOrDefault("IDP_PF_EXCLUDED_TARGETS", ""),
		SkippedParts:        envSettingOrDefault("IDP_SKIPPED_PARTS", ""),
		LocalAPIPort:        envSettingOrDefault("LOCAL_API_PORT", "8090"),
		LocalAdminPort:      envSettingOrDefault("LOCAL_ADMIN_PORT", "8091"),
		LocalMetricsPort:    envSettingOrDefault("LOCAL_METRICS_PORT", "9091"),
		LocalPortalPort:     envSettingOrDefault("LOCAL_PORTAL_PORT", "7007"),
		LocalNamespace:      envSettingOrDefault("DEV_NAMESPACE", "dev"),
		RepoRoot:            envSettingOrDefault("IDP_REPO_ROOT", ""),
		BindTimeout:         envDurationOrDefault("IDP_PF_BIND_TIMEOUT", 12*time.Second),
		RetryBaseDelay:      envDurationOrDefault("IDP_PF_RETRY_BASE_DELAY", 1500*time.Millisecond),
		RetryMaxDelay:       envDurationOrDefault("IDP_PF_RETRY_MAX_DELAY", 15*time.Second),
		HealthInterval:      envDurationOrDefault("IDP_PF_HEALTH_INTERVAL", 10*time.Second),
		ProbeTimeout:        envDurationOrDefault("IDP_PF_PROBE_TIMEOUT", 300*time.Millisecond),
		ProbeGrace:          envDurationOrDefault("IDP_PF_PROBE_GRACE", 4*time.Second),
		StopGrace:           envDurationOrDefault("IDP_PF_STOP_GRACE", 1200*time.Millisecond),
		MissedThreshold:     envIntOrDefault("IDP_PF_MISSED_THRESHOLD", 2),
		RetryBudgetRatio:    0.25,
		EventQueueSize:      envIntOrDefault("IDP_PF_EVENT_QUEUE_SIZE", 64),
	}
}
