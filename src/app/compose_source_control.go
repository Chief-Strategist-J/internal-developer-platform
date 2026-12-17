/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL COMPOSITION ROOT HELPER (L-02, L-03)

 1. Role:
    - Maps AppConfig.SourceControlIntegrationConfig to sourcecontrolintegration.Config and constructs SourceControlModule with the Secrets bridge.
 2. Invariants:
    - Every function <= 30 non-blank lines, <= 5 parameters; zero inline comments below header.
*/
package app

import (
	"database/sql"
	"strings"
	"time"

	"internal-developer-platform/src/app/bridges"
	infrastructureascode "internal-developer-platform/src/features/infrastructure-as-code"
	sourcecontrolintegration "internal-developer-platform/src/features/source-control-integration"
	"internal-developer-platform/src/infra/config"
)

func buildSourceControlModule(db *sql.DB, cfg *config.AppConfig, mw sharedMiddleware, out *PlatformServices) error {
	mod, err := sourcecontrolintegration.BuildModule(sourcecontrolintegration.ModuleDeps{
		DB:                    db,
		Config:                sourceControlConfig(cfg.SourceControl),
		Secrets:               bridges.NewSourceControlSecretsBridge(out.SecretsModule.Secrets(), time.Duration(max(1, cfg.SourceControl.VerifyTimeoutSeconds))*time.Second),
		Publisher:             sourceControlEvents(mw.broker),
		RBACMiddleware:        mw.rbacMW,
		IdempotencyMiddleware: mw.idempMW,
		SnapshotMaxAge:        time.Duration(cfg.Snapshot.MaxAgeSeconds) * time.Second,
	})
	if err != nil {
		return err
	}
	out.SourceControlModule = mod
	return nil
}

func iacSCMTargets(cfg *config.AppConfig, out *PlatformServices) infrastructureascode.SCMTargetPort {
	if out.SourceControlModule == nil || out.SecretsModule == nil {
		return nil
	}
	hop := time.Duration(max(1, cfg.SourceControl.VerifyTimeoutSeconds)) * time.Second
	secrets := bridges.NewSourceControlSecretsBridge(out.SecretsModule.Secrets(), hop)
	return bridges.NewIaCSourceControlBridge(out.SourceControlModule.SourceControl(), secrets, hop)
}

func sourceControlConfig(c config.SourceControlIntegrationConfig) sourcecontrolintegration.Config {
	out := sourceControlBaseConfig(c)
	out.ProtectedBranches = splitCommaList(c.ProtectedBranches)
	out.TenantAllowedHosts = parseTenantAllowedHosts(c.TenantAllowedHosts)
	out.LogDownloadAllowedHosts = splitCommaList(c.LogDownloadAllowedHosts)
	out.Providers = mapSourceControlProviders(c.Providers)
	out.CISystems = mapSourceControlCISystems(c.CISystems)
	out.Legacy = sourcecontrolintegration.LegacyGit{
		TenantID: c.LegacyImportTenantID, CredentialRef: c.LegacyCredentialRef,
	}
	return out
}

func sourceControlBaseConfig(c config.SourceControlIntegrationConfig) sourcecontrolintegration.Config {
	return sourcecontrolintegration.Config{
		Enabled: c.FeatureEnabled(), KillSwitch: c.OutboundKillSwitch,
		VerifyTimeoutSeconds: c.VerifyTimeoutSeconds, CommitTimeoutSeconds: c.CommitTimeoutSeconds,
		CITimeoutSeconds: c.CITimeoutSeconds, MaxConnectionsPerTenant: c.MaxConnectionsPerTenant,
		MaxRepositoriesPerConnection: c.MaxRepositoriesPerConnection, MaxCIBindingsPerRepository: c.MaxCIBindingsPerRepository,
		MaxListLimit: c.MaxListLimit, WebhookMaxBodyBytes: c.WebhookMaxBodyBytes,
		WebhookReplayWindowSeconds: c.WebhookReplayWindowSeconds, WebhookSecretOverlapSeconds: c.WebhookSecretOverlapSeconds,
		WebhookRatePerMinute: c.WebhookRatePerMinute, WebhookDeadlineSeconds: c.WebhookDeadlineSeconds,
		InboxRetentionDays: c.InboxRetentionDays, RelayIntervalSeconds: c.RelayIntervalSeconds,
		RelayBatchSize: c.RelayBatchSize, OutboxRetentionDays: c.OutboxRetentionDays,
		CIPollIntervalSeconds: c.CIPollIntervalSeconds, CIPollBatchSize: c.CIPollBatchSize,
		RetryMaxAttempts: c.RetryMaxAttempts, RetryBaseBackoffMillis: c.RetryBaseBackoffMillis,
		RetryMaxBackoffSeconds: c.RetryMaxBackoffSeconds, MaxRetryAfterSeconds: c.MaxRetryAfterSeconds,
		MaxResponseBytes: c.MaxResponseBytes, MaxDiffBytes: c.MaxDiffBytes,
		MaxLogBytes: c.MaxLogBytes, MaxLogArchiveBytes: c.MaxLogArchiveBytes,
		MaxLogArchiveEntries: c.MaxLogArchiveEntries, MaxLogUncompressedBytes: c.MaxLogUncompressedBytes,
		RequestsPerSecond:  c.RequestsPerSecond,
		LocalWorkspaceRoot: c.LocalWorkspaceRoot, MaxWorkspaceBytes: c.MaxWorkspaceBytes,
		LocalJobTimeoutSeconds: c.LocalJobTimeoutSeconds, LocalLogMaxBytes: c.LocalLogMaxBytes,
		LocalGitPollIntervalSeconds: c.LocalGitPollIntervalSeconds, LocalGitPollBatchSize: c.LocalGitPollBatchSize,
		AllowInsecureLoopback: c.AllowInsecureLoopback, ChangeBranchPrefix: c.ChangeBranchPrefix,
		PublicBaseURL: c.PublicBaseURL,
	}
}

func splitCommaList(raw string) []string {
	var out []string
	for _, item := range strings.Split(raw, ",") {
		if trimmed := strings.TrimSpace(item); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func parseTenantAllowedHosts(raw string) map[string][]string {
	out := make(map[string][]string)
	for _, entry := range strings.Split(raw, ";") {
		tenant, hosts, ok := strings.Cut(strings.TrimSpace(entry), "=")
		if !ok || strings.TrimSpace(tenant) == "" {
			continue
		}
		for _, host := range strings.Split(hosts, "|") {
			if h := strings.TrimSpace(host); h != "" {
				out[strings.TrimSpace(tenant)] = append(out[strings.TrimSpace(tenant)], h)
			}
		}
	}
	return out
}

func mapSourceControlProviders(in map[string]config.SourceControlProviderConfig) map[string]sourcecontrolintegration.ProviderSpec {
	out := make(map[string]sourcecontrolintegration.ProviderSpec, len(in))
	for kind, p := range in {
		out[kind] = sourcecontrolintegration.ProviderSpec{
			Type: kind, DisplayName: p.DisplayName, DefaultBaseURL: p.DefaultBaseURL,
			CloudHosts: p.CloudHosts, WebHosts: p.WebHosts, AuthSchemes: p.AuthSchemes,
			AuthCredentialKeys: p.AuthCredentialKeys, WebhookScheme: p.WebhookScheme,
			WebhookSignatureHeader: p.WebhookSignatureHeader, WebhookDeliveryHeader: p.WebhookDeliveryHeader,
			WebhookEventHeader: p.WebhookEventHeader, WebhookBasicUser: p.WebhookBasicUser,
			APIVersion: p.APIVersion, Capabilities: p.Capabilities, DefaultCapabilities: p.DefaultCapabilities,
			ScopeCapabilities: p.ScopeCapabilities, ScopeHeader: p.ScopeHeader, CISystems: p.CISystems, Endpoints: p.Endpoints,
		}
	}
	return out
}

func mapSourceControlCISystems(in map[string]config.SourceControlCIConfig) map[string]sourcecontrolintegration.CISpec {
	out := make(map[string]sourcecontrolintegration.CISpec, len(in))
	for id, ci := range in {
		out[id] = sourcecontrolintegration.CISpec{
			ID: id, Kind: ci.Kind, Provider: ci.Provider, Endpoints: ci.Endpoints,
			WebhookScheme: ci.WebhookScheme, WebhookSignatureHeader: ci.WebhookSignatureHeader,
			WebhookDeliveryHeader: ci.WebhookDeliveryHeader, WebhookEventHeader: ci.WebhookEventHeader,
		}
	}
	return out
}
