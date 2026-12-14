/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL INTEGRATION CONFIG AND CATALOGUE (V.3 role 04, P0-01)

 1. Role:
    - Tunables with their defaults and the provider / CI catalogue that drives behaviour. Adding a provider is a catalogue entry plus one adapter.
 2. Invariants:
    - Every number lives in config/default.yaml section source_control_integration; the defaults named here only apply when a value is unset and are provisional.
    - Zero inline comments below this header.
*/
package contracts

import (
	"fmt"
	"slices"
	"strings"
)

type ProviderSpec struct {
	Type                   string
	DisplayName            string
	DefaultBaseURL         string
	CloudHosts             []string
	WebHosts               []string
	AuthSchemes            []string
	AuthCredentialKeys     map[string][]string
	WebhookScheme          string
	WebhookSignatureHeader string
	WebhookDeliveryHeader  string
	WebhookEventHeader     string
	WebhookBasicUser       string
	APIVersion             string
	Capabilities           []string
	DefaultCapabilities    []string
	ScopeCapabilities      map[string][]string
	ScopeHeader            string
	CISystems              []string
	Endpoints              map[string]string
}

type CISpec struct {
	ID                     string
	Kind                   string
	Provider               string
	Endpoints              map[string]string
	WebhookScheme          string
	WebhookSignatureHeader string
	WebhookDeliveryHeader  string
	WebhookEventHeader     string
}

type LegacyGit struct {
	TenantID      string
	Provider      string
	BaseURL       string
	Owner         string
	Repo          string
	BaseBranch    string
	CredentialRef string
}

type Config struct {
	Enabled                      bool
	KillSwitch                   bool
	OAuthTokenURL                string
	OAuthClientID                string
	OAuthClientSecret            string
	VerifyTimeoutSeconds         int
	CommitTimeoutSeconds         int
	CITimeoutSeconds             int
	MaxConnectionsPerTenant      int
	MaxRepositoriesPerConnection int
	MaxCIBindingsPerRepository   int
	MaxListLimit                 int
	WebhookMaxBodyBytes          int
	WebhookReplayWindowSeconds   int
	WebhookSecretOverlapSeconds  int
	WebhookRatePerMinute         int
	WebhookDeadlineSeconds       int
	InboxRetentionDays           int
	RelayIntervalSeconds         int
	RelayBatchSize               int
	OutboxRetentionDays          int
	CIPollIntervalSeconds        int
	CIPollBatchSize              int
	RetryMaxAttempts             int
	RetryBaseBackoffMillis       int
	RetryMaxBackoffSeconds       int
	MaxRetryAfterSeconds         int
	MaxResponseBytes             int
	MaxDiffBytes                 int
	MaxLogBytes                  int
	MaxLogArchiveBytes           int
	MaxLogArchiveEntries         int
	MaxLogUncompressedBytes      int
	LogDownloadAllowedHosts      []string
	RequestsPerSecond            int
	LocalWorkspaceRoot           string
	MaxWorkspaceBytes            int64
	LocalJobTimeoutSeconds       int
	LocalLogMaxBytes             int
	LocalGitPollIntervalSeconds  int
	LocalGitPollBatchSize        int
	AllowInsecureLoopback        bool
	ProtectedBranches            []string
	ChangeBranchPrefix           string
	PublicBaseURL                string
	TenantAllowedHosts           map[string][]string
	Providers                    map[string]ProviderSpec
	CISystems                    map[string]CISpec
	Legacy                       LegacyGit
}

type requiredValue struct {
	name  string
	value int
}

func (c Config) required() []requiredValue {
	return []requiredValue{
		{"verify_timeout_seconds", c.VerifyTimeoutSeconds}, {"commit_timeout_seconds", c.CommitTimeoutSeconds},
		{"ci_timeout_seconds", c.CITimeoutSeconds}, {"max_connections_per_tenant", c.MaxConnectionsPerTenant},
		{"max_repositories_per_connection", c.MaxRepositoriesPerConnection}, {"max_ci_bindings_per_repository", c.MaxCIBindingsPerRepository},
		{"max_list_limit", c.MaxListLimit}, {"webhook_max_body_bytes", c.WebhookMaxBodyBytes},
		{"webhook_replay_window_seconds", c.WebhookReplayWindowSeconds}, {"webhook_secret_overlap_seconds", c.WebhookSecretOverlapSeconds},
		{"webhook_rate_per_minute", c.WebhookRatePerMinute}, {"webhook_deadline_seconds", c.WebhookDeadlineSeconds},
		{"relay_interval_seconds", c.RelayIntervalSeconds}, {"relay_batch_size", c.RelayBatchSize},
		{"outbox_retention_days", c.OutboxRetentionDays}, {"inbox_retention_days", c.InboxRetentionDays},
		{"ci_poll_interval_seconds", c.CIPollIntervalSeconds}, {"ci_poll_batch_size", c.CIPollBatchSize},
		{"retry_max_attempts", c.RetryMaxAttempts}, {"retry_base_backoff_millis", c.RetryBaseBackoffMillis},
		{"retry_max_backoff_seconds", c.RetryMaxBackoffSeconds}, {"max_retry_after_seconds", c.MaxRetryAfterSeconds},
		{"max_response_bytes", c.MaxResponseBytes}, {"max_diff_bytes", c.MaxDiffBytes},
		{"max_log_bytes", c.MaxLogBytes}, {"max_log_archive_bytes", c.MaxLogArchiveBytes},
		{"max_log_archive_entries", c.MaxLogArchiveEntries}, {"max_log_uncompressed_bytes", c.MaxLogUncompressedBytes},
		{"requests_per_second", c.RequestsPerSecond},
		{"local_job_timeout_seconds", c.LocalJobTimeoutSeconds}, {"local_log_max_bytes", c.LocalLogMaxBytes},
		{"local_git_poll_interval_seconds", c.LocalGitPollIntervalSeconds}, {"local_git_poll_batch_size", c.LocalGitPollBatchSize},
	}
}

func (c Config) Validate() error {
	if !c.Enabled {
		return nil
	}
	var missing []string
	for _, item := range c.required() {
		if item.value <= 0 {
			missing = append(missing, item.name)
		}
	}
	if c.ChangeBranchPrefix == "" {
		missing = append(missing, "change_branch_prefix")
	}
	if c.LocalWorkspaceRoot == "" {
		missing = append(missing, "local_workspace_root")
	}
	if c.MaxWorkspaceBytes <= 0 {
		missing = append(missing, "max_workspace_bytes")
	}
	if len(c.ProtectedBranches) == 0 {
		missing = append(missing, "protected_branches")
	}
	if len(missing) > 0 {
		return fmt.Errorf("source_control_integration requires owner-supplied values for: %s", strings.Join(missing, ", "))
	}
	return nil
}

func (c Config) Provider(kind string) (ProviderSpec, bool) {
	spec, ok := c.Providers[kind]
	spec.Type = kind
	return spec, ok
}

func (c Config) CI(id string) (CISpec, bool) {
	spec, ok := c.CISystems[id]
	spec.ID = id
	return spec, ok
}

func (c Config) ProviderTypes() []string {
	out := make([]string, 0, len(c.Providers))
	for kind := range c.Providers {
		out = append(out, kind)
	}
	slices.Sort(out)
	return out
}

func (c Config) CISystemIDs() []string {
	out := make([]string, 0, len(c.CISystems))
	for id := range c.CISystems {
		out = append(out, id)
	}
	slices.Sort(out)
	return out
}

func (c Config) HostsFor(tenantID string) []string {
	return slices.Clone(c.TenantAllowedHosts[tenantID])
}

func (p ProviderSpec) Supports(capability string) bool {
	return slices.Contains(p.Capabilities, capability)
}

func (p ProviderSpec) HasAuthScheme(scheme string) bool {
	return slices.Contains(p.AuthSchemes, scheme)
}

func (p ProviderSpec) Path(key string) string { return p.Endpoints[key] }
