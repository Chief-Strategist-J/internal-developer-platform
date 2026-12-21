/*
ALGORITHM & ARCHITECTURE BLUEPRINT: AUTOMATED ROLLBACK ADAPTER RESILIENCE & SSRF GUARD (I-15, I-42, I-147)

 1. Role:
    - Shared ResilienceExecutor factory with kill-switch keys and SSRF URL validator for outbound HTTP adapters.
 2. Invariants:
    - Zero inline comments below package declaration; <= 30 non-blank lines and <= 5 params per function.
*/
package adapters

import (
	"net/url"
	"strings"

	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/observability/instrument"
	sharederrors "internal-developer-platform/src/shared/errors"
)

func newAdapterExecutor(integrationID string) *resilience.ResilienceExecutor {
	cfg := resilience.DefaultResilienceConfig()
	cfg.IntegrationID = integrationID
	cfg.KillSwitchKey = integrationID
	return resilience.NewResilienceExecutor(cfg)
}

func validateOutboundURL(rawURL string, allowedHosts ...string) error {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || parsed.Host == "" || (parsed.Scheme != "https" && parsed.Scheme != "http") {
		return instrument.FromExternal(sharederrors.NewDownstreamUnavailableError("invalid outbound URL"))
	}
	if parsed.User != nil {
		return instrument.FromExternal(sharederrors.NewDownstreamUnavailableError("userinfo forbidden in outbound URL"))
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
	return instrument.FromExternal(sharederrors.NewDownstreamUnavailableError("outbound host not allowlisted"))
}
