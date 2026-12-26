package config

type RoutingConfig struct {
	Enabled                      bool     `yaml:"enabled"`
	RetryMaxAttempts             int      `yaml:"retry_max_attempts"`
	RequestTimeoutSeconds        int      `yaml:"request_timeout_seconds"`
	MaxResponseBytes             int      `yaml:"max_response_bytes"`
	ChangeExpirySeconds          int      `yaml:"change_expiry_seconds"`
	ApprovalRequiredEnvironments []string `yaml:"approval_required_environments"`
	GitOpsRepositoryURL          string   `yaml:"gitops_repository_url"`
	GitOpsRef                    string   `yaml:"gitops_ref"`
	ManifestPath                 string   `yaml:"manifest_path"`
	ArgoApplicationName          string   `yaml:"argo_application_name"`
	SyncTimeoutSeconds           int      `yaml:"sync_timeout_seconds"`
	VerifyTimeoutSeconds         int      `yaml:"verify_timeout_seconds"`
	MaxErrorRatio                float64  `yaml:"max_error_ratio"`
	MaxP99LatencyMs              int      `yaml:"max_p99_latency_ms"`
	ApplyLeaseSeconds            int      `yaml:"apply_lease_seconds"`
}
