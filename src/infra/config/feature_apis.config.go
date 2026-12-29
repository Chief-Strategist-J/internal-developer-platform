/*
ALGORITHM & ARCHITECTURE BLUEPRINT: FEATURE API CONFIGURATION TYPES (I-19a, AP-12)

 1. Role:
    - Holds strongly typed YAML configuration structs for the new feature API endpoints across
    deployment-orchestrator, image-security extensions, service-catalog, environment-management
    app env extensions, centralized-observability app/host metrics, cost-allocation cloud costs,
    self-service-provisioning cloud discovery, and AWS cloud clients.
 2. Invariants:
    - Zero hardcoded operational numbers or URLs in feature code; every bound comes from config/default.yaml.
    - Zero inline comments below this header.
*/
package config

type DeploymentOrchestratorConfig struct {
	Enabled                  bool `yaml:"enabled"`
	DockerExecuteTimeoutSec  int  `yaml:"docker_execute_timeout_seconds"`
	ComposeValidateMaxBytes  int  `yaml:"compose_validate_max_bytes"`
	ComposeConfigMaxBytes    int  `yaml:"compose_config_max_bytes"`
	StreamHeartbeatSeconds   int  `yaml:"stream_heartbeat_seconds"`
	StreamMaxDurationSeconds int  `yaml:"stream_max_duration_seconds"`
	OperationTTLSeconds      int  `yaml:"operation_ttl_seconds"`
	MaxBuildArgs             int  `yaml:"max_build_args"`
	MaxBuildTags             int  `yaml:"max_build_tags"`
	MaxAppEnvironments       int  `yaml:"max_app_environments"`

	ProtectedNamespaces      []string `yaml:"protected_namespaces"`
	DefaultEnvironmentName   string   `yaml:"default_environment_name"`
	DefaultLogTail           int      `yaml:"default_log_tail"`
	MaxLogTail               int      `yaml:"max_log_tail"`
	AsyncOperationPathPrefix string   `yaml:"async_operation_path_prefix"`

	Expose      DeployExposeConfig      `yaml:"expose"`
	Autoscaling DeployAutoscalingConfig `yaml:"autoscaling"`
	Workload    DeployWorkloadConfig    `yaml:"workload"`
}

type DeployExposeConfig struct {
	ClusterID   string `yaml:"cluster_id"`
	HostPattern string `yaml:"host_pattern"`
	URLScheme   string `yaml:"url_scheme"`
	PublicPort  int    `yaml:"public_port"`
	GatewayPort int    `yaml:"gateway_port"`
}

type DeployAutoscalingConfig struct {
	MaxReplicas      int `yaml:"max_replicas"`
	TargetCPUPercent int `yaml:"target_cpu_percent"`
}

type DeployWorkloadConfig struct {
	CPURequest          string `yaml:"cpu_request"`
	MemoryRequest       string `yaml:"memory_request"`
	CPULimit            string `yaml:"cpu_limit"`
	MemoryLimit         string `yaml:"memory_limit"`
	RunAsNonRoot        bool   `yaml:"run_as_non_root"`
	DropAllCapabilities bool   `yaml:"drop_all_capabilities"`
}

type ServiceCatalogDNSConfig struct {
	Enabled               bool   `yaml:"enabled"`
	RetryMaxAttempts      int    `yaml:"retry_max_attempts"`
	RequestTimeoutSeconds int    `yaml:"request_timeout_seconds"`
	MaxResponseBytes      int    `yaml:"max_response_bytes"`
	CloudDNSBaseURL       string `yaml:"cloud_dns_base_url"`
	Route53BaseURL        string `yaml:"route53_base_url"`
	ReconcileTickSeconds  int    `yaml:"reconcile_tick_seconds"`
}

type ServiceCatalogConfig struct {
	DNS                      ServiceCatalogDNSConfig `yaml:"dns"`
	Enabled                  bool                    `yaml:"enabled"`
	DNSVerifyTimeoutSeconds  int                     `yaml:"dns_verify_timeout_seconds"`
	DNSRecordPrefix          string                  `yaml:"dns_record_prefix"`
	ACMEIssuerURL            string                  `yaml:"acme_issuer_url"`
	ACMEIssuerTimeoutSeconds int                     `yaml:"acme_issuer_timeout_seconds"`
	CertRenewalWindowDays    int                     `yaml:"cert_renewal_window_days"`
	MaxDomainsPerApp         int                     `yaml:"max_domains_per_app"`
	AsyncOperationPathPrefix string                  `yaml:"async_operation_path_prefix"`
}

type SelfServiceConfig struct {
	Enabled                  bool     `yaml:"enabled"`
	DiscoveryTimeoutSeconds  int      `yaml:"discovery_timeout_seconds"`
	OperationTimeoutSeconds  int      `yaml:"operation_timeout_seconds"`
	MaxResponseBytes         int64    `yaml:"max_response_bytes"`
	AllowedCloudRegions      []string `yaml:"allowed_cloud_regions"`
	AsyncOperationPathPrefix string   `yaml:"async_operation_path_prefix"`
}

type AWSConfig struct {
	STSEndpoint          string   `yaml:"sts_endpoint"`
	AllowedRegions       []string `yaml:"allowed_regions"`
	SessionMaxSeconds    int      `yaml:"session_max_seconds"`
	RequestTimeoutSecond int      `yaml:"request_timeout_seconds"`
	AllowedAPIBaseURLs   []string `yaml:"allowed_api_base_urls"`
	CostExplorerEndpoint string   `yaml:"cost_explorer_endpoint"`
	BudgetsEndpoint      string   `yaml:"budgets_endpoint"`
}

type ImageSecurityRegistryConfig struct {
	RegistryTestTimeoutSeconds int      `yaml:"registry_test_timeout_seconds"`
	RegistryMaxResponseBytes   int64    `yaml:"registry_max_response_bytes"`
	MaxRegistriesPerTenant     int      `yaml:"max_registries_per_tenant"`
	AllowedRegistryHosts       []string `yaml:"allowed_registry_hosts"`
	AllowInsecureLoopback      bool     `yaml:"allow_insecure_loopback"`
	SecretPathPrefix           string   `yaml:"secret_path_prefix"`
}
