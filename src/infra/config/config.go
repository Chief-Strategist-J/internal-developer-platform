package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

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
}

type RedisConfig struct {
	Address        string   `yaml:"address"`
	TimeoutSeconds int      `yaml:"timeout_seconds"`
	SentinelAddrs  []string `yaml:"sentinel_addrs"`
	SentinelMaster string   `yaml:"sentinel_master"`
}

type AuthConfig struct {
	JWTSecret string `yaml:"jwt_secret"`
	Issuer    string `yaml:"issuer"`
}

type KubernetesConfig struct {
	Endpoint       string `yaml:"endpoint"`
	KubeconfigPath string `yaml:"kubeconfig_path"`
}

type ArgoCDConfig struct {
	Endpoint      string `yaml:"endpoint"`
	Token         string `yaml:"token"`
	WebhookSecret string `yaml:"webhook_secret"`
}

type GCPConfig struct {
	ProjectID          string `yaml:"project_id"`
	CloudSQLAdminURL   string `yaml:"cloud_sql_admin_url"`
	CloudDNSURL        string `yaml:"cloud_dns_url"`
	OAuthAccessToken   string `yaml:"oauth_access_token"`
	CloudDNSZone       string `yaml:"cloud_dns_zone"`
	CloudDNSRecordName string `yaml:"cloud_dns_record_name"`
	StandbyLBIP        string `yaml:"standby_lb_ip"`
	PrimaryLBIP        string `yaml:"primary_lb_ip"`
}

type ObservabilityConfig struct {
	OTLPEndpoint  string `yaml:"otlp_endpoint"`
	PrometheusURL string `yaml:"prometheus_url"`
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
	DirectoryBaseURL      string   `yaml:"directory_base_url"`
	WIFBaseURL            string   `yaml:"wif_base_url"`
	GitHostBaseURL        string   `yaml:"git_host_base_url"`
	ClientBearerToken     string   `yaml:"client_bearer_token"`
	ClientTimeoutSeconds  int      `yaml:"client_timeout_seconds"`
}

type ImageSecurityConfig struct {
	ScannerMode             string   `yaml:"scanner_mode"`
	SelfHostedScannerURL    string   `yaml:"self_hosted_scanner_url"`
	GCPProjectID            string   `yaml:"gcp_project_id"`
	GCPContainerAnalysisURL string   `yaml:"gcp_container_analysis_url"`
	GCPBearerToken          string   `yaml:"gcp_bearer_token"`
	ScannerBaseURL          string   `yaml:"scanner_base_url"`
	VerifierBaseURL         string   `yaml:"verifier_base_url"`
	ScannerTimeoutSeconds  int      `yaml:"scanner_timeout_seconds"`
	TrustedBuilders        []string `yaml:"trusted_builders"`
	BaseImageRepoAllowlist []string `yaml:"base_image_repo_allowlist"`
	ScanMaxAgeHours        int      `yaml:"scan_max_age_hours"`
	ExceptionMaxTTLDays    int      `yaml:"exception_max_ttl_days"`
	UnknownTriageSLAHours  int      `yaml:"unknown_triage_sla_hours"`
	HighFixSLADays         int      `yaml:"high_fix_sla_days"`
	USCVVulnCheckEnabled   bool     `yaml:"us_cv_vuln_check_enabled"`
	BreakglassGroup        string   `yaml:"breakglass_group"`
}

type EnvironmentManagementConfig struct {
	JITMaxSeconds           int    `yaml:"jit_max_seconds"`
	PromoSoakSeconds        int    `yaml:"promo_soak_seconds"`
	EmergencyReviewSeconds  int    `yaml:"emergency_review_seconds"`
	ReaperIntervalSeconds   int    `yaml:"reaper_interval_seconds"`
	DriftIntervalSeconds    int    `yaml:"drift_interval_seconds"`
	FlowWarnSeconds         int    `yaml:"flow_warn_seconds"`
	PerimeterSoakSeconds    int    `yaml:"perimeter_soak_seconds"`
	RestMaxAttempts         int    `yaml:"rest_max_attempts"`
	TokenLifetimeSeconds    int    `yaml:"token_lifetime_seconds"`
	EnvReadyStaticSeconds   int    `yaml:"env_ready_static_seconds"`
	EnvReadyPreviewSeconds  int    `yaml:"env_ready_preview_seconds"`
	AdoptSLASeconds         int    `yaml:"adopt_sla_seconds"`
	EnvStuckSeconds         int    `yaml:"env_stuck_seconds"`
	TenantDefaultQuota      int    `yaml:"tenant_default_quota"`
	ClientTimeoutSeconds    int    `yaml:"client_timeout_seconds"`
	ResourceManagerBaseURL  string `yaml:"resource_manager_base_url"`
	ServiceUsageBaseURL     string `yaml:"service_usage_base_url"`
	CloudBillingBaseURL     string `yaml:"cloud_billing_base_url"`
	IAMCredentialsBaseURL   string `yaml:"iam_credentials_base_url"`
	STSBaseURL              string `yaml:"sts_base_url"`
	OrgPolicyBaseURL        string `yaml:"org_policy_base_url"`
	AccessContextBaseURL    string `yaml:"access_context_base_url"`
	PAMBaseURL              string `yaml:"pam_base_url"`
	GitHostBaseURL          string `yaml:"git_host_base_url"`
	CIRunnerBaseURL         string `yaml:"ci_runner_base_url"`
	BearerToken             string `yaml:"bearer_token"`
}

type FeatureFlags struct {
	EnableStatefulRollback       bool `yaml:"enable_stateful_rollback"`
	EnableStrictWaveGating       bool `yaml:"enable_strict_wave_gating"`
	EnableCanaryRollouts         bool `yaml:"enable_canary_rollouts"`
	EnableMeshRouting            bool `yaml:"enable_mesh_routing"`
	EnableDRFencingBridge        bool `yaml:"enable_dr_fencing_bridge"`
	EnablePrometheusAnalysisGate bool `yaml:"enable_prometheus_analysis_gate"`
	MaxSyncRetryAttempts         int  `yaml:"max_sync_retry_attempts"`
	SyncSoakWindowSeconds        int  `yaml:"sync_soak_window_seconds"`
}

type RouteMap struct {
	Trigger  string `yaml:"trigger"`
	Status   string `yaml:"status"`
	Services string `yaml:"services"`
	Live     string `yaml:"live"`
	Ready    string `yaml:"ready"`
}

type EndpointsConfig struct {
	BasePath string              `yaml:"base_path"`
	Routes   map[string]RouteMap `yaml:"routes"`
}

type APIIdempotencyConfig struct {
	RetentionSeconds  int `yaml:"retention_seconds"`
	LeaseSeconds      int `yaml:"lease_seconds"`
	RetryAfterSeconds int `yaml:"retry_after_seconds"`
	KeyMaxLength      int `yaml:"key_max_length"`
}

type APIRequestIDConfig struct {
	Format string `yaml:"format"`
}

type APITimestampConfig struct {
	Precision string `yaml:"precision"`
}

type APILimitsConfig struct {
	MaxBodyBytes  int64 `yaml:"max_body_bytes"`
	MaxHeaderBytes int  `yaml:"max_header_bytes"`
	MaxJSONDepth  int   `yaml:"max_json_depth"`
	MaxArrayItems int   `yaml:"max_array_items"`
}

type APIRateLimitConfig struct {
	PreAuthRPS        int `yaml:"pre_auth_rps"`
	PreAuthBurst      int `yaml:"pre_auth_burst"`
	PrincipalRPS      int `yaml:"principal_rps"`
	PrincipalBurst    int `yaml:"principal_burst"`
	AgentRPS          int `yaml:"agent_rps"`
	AgentBurst        int `yaml:"agent_burst"`
	RetryAfterSeconds int `yaml:"retry_after_seconds"`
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
}

type AppConfig struct {
	Environment   string              `yaml:"environment"`
	Server        ServerConfig        `yaml:"server"`
	Database      DatabaseConfig      `yaml:"database"`
	Redis         RedisConfig         `yaml:"redis"`
	Auth          AuthConfig          `yaml:"auth"`
	Kubernetes    KubernetesConfig    `yaml:"kubernetes"`
	ArgoCD        ArgoCDConfig        `yaml:"argocd"`
	GCP           GCPConfig           `yaml:"gcp"`
	RBAC          RBACConfig          `yaml:"rbac"`
	Identity      IdentityConfig      `yaml:"identity_integration"`
	ImageSecurity         ImageSecurityConfig         `yaml:"image_security"`
	EnvironmentManagement EnvironmentManagementConfig `yaml:"environment_management"`
	Observability         ObservabilityConfig         `yaml:"observability"`
	DRCLI         DRCLIConfig         `yaml:"dr_cli"`
	FeatureFlags  FeatureFlags        `yaml:"feature_flags"`
	Endpoints     EndpointsConfig     `yaml:"endpoints"`
	API           APIConfig           `yaml:"api"`
}

func LoadConfig(configPathOrDir string) (*AppConfig, error) {
	if configPathOrDir == "" {
		configPathOrDir = "config"
	}

	configDir := configPathOrDir
	defaultFile := configPathOrDir
	if fi, err := os.Stat(configPathOrDir); err == nil && fi.IsDir() {
		defaultFile = fmt.Sprintf("%s/default.yaml", configDir)
	} else if strings.HasSuffix(configPathOrDir, ".yaml") || strings.HasSuffix(configPathOrDir, ".yml") {
		configDir = filepath.Dir(configPathOrDir)
	}

	data, err := os.ReadFile(defaultFile)
	if err != nil {
		return nil, fmt.Errorf("failed to read default config at %s: %w", defaultFile, err)
	}

	var cfg AppConfig
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("failed to parse default yaml config: %w", err)
	}

	flagsFile := fmt.Sprintf("%s/feature-flags.yaml", configDir)
	if flagData, flagErr := os.ReadFile(flagsFile); flagErr == nil {
		_ = yaml.Unmarshal(flagData, &cfg.FeatureFlags)
	}

	endpointsFile := fmt.Sprintf("%s/endpoints.yaml", configDir)
	if epData, epErr := os.ReadFile(endpointsFile); epErr == nil {
		_ = yaml.Unmarshal(epData, &cfg.Endpoints)
	}

	applyEnvironmentOverrides(&cfg)

	if err := validateConfig(&cfg); err != nil {
		return nil, fmt.Errorf("config validation failed: %w", err)
	}

	return &cfg, nil
}

func applyEnvironmentOverrides(cfg *AppConfig) {
	if portStr := os.Getenv("PORT"); portStr != "" {
		if p, err := strconv.Atoi(portStr); err == nil && p > 0 {
			cfg.Server.Port = p
		}
	}

	if adminPortStr := os.Getenv("ADMIN_PORT"); adminPortStr != "" {
		if p, err := strconv.Atoi(adminPortStr); err == nil && p > 0 {
			cfg.Server.AdminPort = p
		}
	}

	if metricsPortStr := os.Getenv("METRICS_PORT"); metricsPortStr != "" {
		if p, err := strconv.Atoi(metricsPortStr); err == nil && p > 0 {
			cfg.Server.MetricsPort = p
		}
	}
	if cfg.Server.MetricsPort <= 0 {
		cfg.Server.MetricsPort = 9090
	}

	if dbURL := os.Getenv("DATABASE_URL"); dbURL != "" {
		cfg.Database.URL = dbURL
	}

	if redisAddr := os.Getenv("REDIS_ADDR"); redisAddr != "" {
		cfg.Redis.Address = redisAddr
	}

	if sentinelAddrs := os.Getenv("REDIS_SENTINEL_ADDRS"); sentinelAddrs != "" {
		parts := strings.Split(sentinelAddrs, ",")
		cleaned := make([]string, 0, len(parts))
		for _, part := range parts {
			trimmed := strings.TrimSpace(part)
			if trimmed != "" {
				cleaned = append(cleaned, trimmed)
			}
		}
		cfg.Redis.SentinelAddrs = cleaned
	}

	if sentinelMaster := os.Getenv("REDIS_SENTINEL_MASTER"); sentinelMaster != "" {
		cfg.Redis.SentinelMaster = strings.TrimSpace(sentinelMaster)
	}

	if jwtSecret := os.Getenv("JWT_SECRET"); jwtSecret != "" {
		cfg.Auth.JWTSecret = jwtSecret
	}

	if issuer := os.Getenv("AUTH_ISSUER"); issuer != "" {
		cfg.Auth.Issuer = issuer
	}

	if k8sURL := os.Getenv("KUBERNETES_API_URL"); k8sURL != "" {
		cfg.Kubernetes.Endpoint = k8sURL
	}

	if argoURL := os.Getenv("ARGOCD_SERVER_URL"); argoURL != "" {
		cfg.ArgoCD.Endpoint = argoURL
	}

	if argoToken := os.Getenv("ARGOCD_TOKEN"); argoToken != "" {
		cfg.ArgoCD.Token = argoToken
	}

	if gcpProject := os.Getenv("GOOGLE_CLOUD_PROJECT"); gcpProject != "" {
		cfg.GCP.ProjectID = gcpProject
	}

	if sqlAdminURL := os.Getenv("CLOUD_SQL_ADMIN_BASE_URL"); sqlAdminURL != "" {
		cfg.GCP.CloudSQLAdminURL = sqlAdminURL
	}

	if dnsURL := os.Getenv("CLOUD_DNS_BASE_URL"); dnsURL != "" {
		cfg.GCP.CloudDNSURL = dnsURL
	}

	if pdEndpoint := os.Getenv("PAGERDUTY_ENDPOINT"); pdEndpoint != "" {
		cfg.RBAC.PagerDutyEndpoint = pdEndpoint
	}
	if pdToken := os.Getenv("PAGERDUTY_API_TOKEN"); pdToken != "" {
		cfg.RBAC.PagerDutyAPIToken = pdToken
	}
	if jiraEndpoint := os.Getenv("JIRA_ENDPOINT"); jiraEndpoint != "" {
		cfg.RBAC.JiraEndpoint = jiraEndpoint
	}
	if jiraToken := os.Getenv("JIRA_API_TOKEN"); jiraToken != "" {
		cfg.RBAC.JiraAPIToken = jiraToken
	}
	if siemURL := os.Getenv("SIEM_WEBHOOK_URL"); siemURL != "" {
		cfg.RBAC.SIEMWebhookURL = siemURL
	}
	if siemToken := os.Getenv("SIEM_API_TOKEN"); siemToken != "" {
		cfg.RBAC.SIEMAPIToken = siemToken
	}
	if fedSecret := os.Getenv("RBAC_FEDERATION_HMAC_SECRET"); fedSecret != "" {
		cfg.RBAC.FederationHMACSecret = fedSecret
	}
	if leaseSecret := os.Getenv("RBAC_TASK_LEASE_HMAC_SECRET"); leaseSecret != "" {
		cfg.RBAC.TaskLeaseHMACSecret = leaseSecret
	}
	if oidcURL := os.Getenv("OIDC_INTROSPECT_ENDPOINT"); oidcURL != "" {
		cfg.RBAC.OIDCIntrospectEndpoint = oidcURL
	}
	if oidcID := os.Getenv("OIDC_CLIENT_ID"); oidcID != "" {
		cfg.RBAC.OIDCClientID = oidcID
	}
	if oidcSecret := os.Getenv("OIDC_CLIENT_SECRET"); oidcSecret != "" {
		cfg.RBAC.OIDCClientSecret = oidcSecret
	}
	if bootstrapSecret := os.Getenv("RBAC_BOOTSTRAP_SECRET"); bootstrapSecret != "" {
		cfg.RBAC.BootstrapSecret = bootstrapSecret
	}
	if env := os.Getenv("ENVIRONMENT"); env != "" {
		cfg.Environment = env
	} else if appEnv := os.Getenv("APP_ENV"); appEnv != "" {
		cfg.Environment = appEnv
	}
	if kubeCfg := os.Getenv("KUBECONFIG"); kubeCfg != "" {
		cfg.Kubernetes.KubeconfigPath = kubeCfg
	}
	if webhookSecret := os.Getenv("GITOPS_WEBHOOK_SECRET"); webhookSecret != "" {
		cfg.ArgoCD.WebhookSecret = webhookSecret
	}
	if otlp := os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT"); otlp != "" {
		cfg.Observability.OTLPEndpoint = otlp
	}
	if promURL := os.Getenv("PROMETHEUS_URL"); promURL != "" {
		cfg.Observability.PrometheusURL = promURL
	}
	if v := os.Getenv("ENABLE_CANARY_ROLLOUTS"); v != "" {
		cfg.FeatureFlags.EnableCanaryRollouts = strings.EqualFold(v, "true")
	}
	if v := os.Getenv("ENABLE_MESH_ROUTING"); v != "" {
		cfg.FeatureFlags.EnableMeshRouting = strings.EqualFold(v, "true")
	}
	if v := os.Getenv("ENABLE_DR_FENCING_BRIDGE"); v != "" {
		cfg.FeatureFlags.EnableDRFencingBridge = strings.EqualFold(v, "true")
	}
	if v := os.Getenv("ENABLE_PROMETHEUS_ANALYSIS_GATE"); v != "" {
		cfg.FeatureFlags.EnablePrometheusAnalysisGate = strings.EqualFold(v, "true")
	}
	if gcpTok := os.Getenv("GOOGLE_OAUTH_ACCESS_TOKEN"); gcpTok != "" {
		cfg.GCP.OAuthAccessToken = gcpTok
	}
	if zone := os.Getenv("CLOUD_DNS_MANAGED_ZONE"); zone != "" {
		cfg.GCP.CloudDNSZone = zone
	}
	if rec := os.Getenv("CLOUD_DNS_RECORD_NAME"); rec != "" {
		cfg.GCP.CloudDNSRecordName = rec
	}
	if sip := os.Getenv("STANDBY_LOAD_BALANCER_IP"); sip != "" {
		cfg.GCP.StandbyLBIP = sip
	}
	if pip := os.Getenv("PRIMARY_LOAD_BALANCER_IP"); pip != "" {
		cfg.GCP.PrimaryLBIP = pip
	}
	if drURL := os.Getenv("DR_API_BASE_URL"); drURL != "" {
		cfg.DRCLI.APIBaseURL = drURL
	}
	if drTenant := os.Getenv("DR_TENANT_ID"); drTenant != "" {
		cfg.DRCLI.TenantID = drTenant
	}
	if drToken := os.Getenv("DR_AUTH_TOKEN"); drToken != "" {
		cfg.DRCLI.AuthToken = drToken
	}
	if idDir := os.Getenv("IDENTITY_DIRECTORY_BASE_URL"); idDir != "" {
		cfg.Identity.DirectoryBaseURL = idDir
	}
	if idWIF := os.Getenv("IDENTITY_WIF_BASE_URL"); idWIF != "" {
		cfg.Identity.WIFBaseURL = idWIF
	}
	if idGit := os.Getenv("IDENTITY_GIT_HOST_BASE_URL"); idGit != "" {
		cfg.Identity.GitHostBaseURL = idGit
	}
	if idTok := os.Getenv("IDENTITY_CLIENT_BEARER_TOKEN"); idTok != "" {
		cfg.Identity.ClientBearerToken = idTok
	} else if cfg.Identity.ClientBearerToken == "" && cfg.GCP.OAuthAccessToken != "" {
		cfg.Identity.ClientBearerToken = cfg.GCP.OAuthAccessToken
	}
	applyEnvMgmtOverrides(cfg)
	applyAPIDefaults(cfg)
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
	if strings.TrimSpace(cfg.API.Page.CursorSecret) == "" {
		cfg.API.Page.CursorSecret = d.Page.CursorSecret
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
}

func applyEnvMgmtOverrides(cfg *AppConfig) {
	if v := os.Getenv("ENV_MGMT_RM_BASE_URL"); v != "" {
		cfg.EnvironmentManagement.ResourceManagerBaseURL = v
	}
	if v := os.Getenv("ENV_MGMT_SU_BASE_URL"); v != "" {
		cfg.EnvironmentManagement.ServiceUsageBaseURL = v
	}
	if v := os.Getenv("ENV_MGMT_CB_BASE_URL"); v != "" {
		cfg.EnvironmentManagement.CloudBillingBaseURL = v
	}
	if v := os.Getenv("ENV_MGMT_GIT_BASE_URL"); v != "" {
		cfg.EnvironmentManagement.GitHostBaseURL = v
	}
	if v := os.Getenv("ENV_MGMT_CI_BASE_URL"); v != "" {
		cfg.EnvironmentManagement.CIRunnerBaseURL = v
	}
	if v := os.Getenv("ENV_MGMT_BEARER_TOKEN"); v != "" {
		cfg.EnvironmentManagement.BearerToken = v
	} else if cfg.EnvironmentManagement.BearerToken == "" && cfg.GCP.OAuthAccessToken != "" {
		cfg.EnvironmentManagement.BearerToken = cfg.GCP.OAuthAccessToken
	}
}

func validateConfig(cfg *AppConfig) error {
	if cfg.Server.Port < 1 || cfg.Server.Port > 65535 {
		return fmt.Errorf("server port %d out of valid range [1, 65535]", cfg.Server.Port)
	}

	if cfg.Server.AdminPort < 1 || cfg.Server.AdminPort > 65535 {
		return fmt.Errorf("admin port %d out of valid range [1, 65535]", cfg.Server.AdminPort)
	}

	if cfg.Server.Port == cfg.Server.AdminPort {
		return fmt.Errorf("server port and admin port must not collide: %d", cfg.Server.Port)
	}

	if strings.TrimSpace(cfg.Database.URL) == "" {
		return fmt.Errorf("database url must not be empty")
	}

	if strings.TrimSpace(cfg.Redis.Address) == "" {
		return fmt.Errorf("redis address must not be empty")
	}

	if len(cfg.Auth.JWTSecret) < 16 {
		return fmt.Errorf("jwt secret length must be at least 16 characters for security")
	}

	if strings.TrimSpace(cfg.Kubernetes.Endpoint) == "" {
		return fmt.Errorf("kubernetes endpoint must not be empty")
	}

	if strings.TrimSpace(cfg.ArgoCD.Endpoint) == "" {
		return fmt.Errorf("argocd endpoint must not be empty")
	}

	envLower := strings.ToLower(strings.TrimSpace(cfg.Environment))
	if (envLower == "production" || envLower == "staging") &&
		(strings.TrimSpace(cfg.API.Page.CursorSecret) == "" || cfg.API.Page.CursorSecret == defaultPageCursorSecret) {
		return fmt.Errorf("api.page.cursor_secret must be overridden via API_PAGE_CURSOR_SECRET in %s", envLower)
	}

	return nil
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
