/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVICE TEMPLATES ADAPTER SSRF & RESILIENCE HELPERS (I-15, I-42, I-147)

 1. Role:
    - Validates outbound HTTP/HTTPS target URLs against scheme and optional host allowlists.
    - Constructs ResilienceExecutor instances wired with kill-switch keys and bounded resilience defaults.
 2. Invariants:
    - Zero inline comments below package declaration; <= 30 non-blank lines and <= 5 params per function.
*/
package adapters

import (
	"net/url"
	"strings"

	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/kernel"
)

func newAdapterExecutor(integrationID string, cfg resilience.ResilienceConfig) *resilience.ResilienceExecutor {
	if cfg.MaxConcurrentRequests <= 0 {
		cfg = resilience.DefaultResilienceConfig()
	}
	if cfg.IntegrationID == "" {
		cfg.IntegrationID = integrationID
	}
	if cfg.KillSwitchKey == "" {
		cfg.KillSwitchKey = integrationID
	}
	return resilience.NewResilienceExecutor(cfg)
}

func validateAdapterURL(rawURL string, allowedHosts []string) error {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || parsed.Host == "" || (parsed.Scheme != "https" && parsed.Scheme != "http") {
		return instrument.FromExternal(&kernel.PortError{Kind: kernel.PortErrorRejected, Message: "invalid outbound adapter URL"})
	}
	if parsed.User != nil {
		return instrument.FromExternal(&kernel.PortError{Kind: kernel.PortErrorRejected, Message: "userinfo forbidden in outbound URL"})
	}
	if len(allowedHosts) == 0 {
		return nil
	}
	host := parsed.Hostname()
	for _, allowed := range allowedHosts {
		if strings.EqualFold(strings.TrimSpace(allowed), host) {
			return nil
		}
	}
	return instrument.FromExternal(&kernel.PortError{Kind: kernel.PortErrorRejected, Message: "outbound host is not in allowed_hosts"})
}
