package config

type RoutingConfig struct {
	Enabled                      bool     `yaml:"enabled"`
	RetryMaxAttempts             int      `yaml:"retry_max_attempts"`
	RequestTimeoutSeconds        int      `yaml:"request_timeout_seconds"`
	MaxResponseBytes             int      `yaml:"max_response_bytes"`
	ApprovalRequiredEnvironments []string `yaml:"approval_required_environments"`
	GitOpsToken                  string   `yaml:"gitops_token"`
}
