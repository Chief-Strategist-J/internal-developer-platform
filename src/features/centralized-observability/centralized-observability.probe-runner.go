/*
ALGORITHM & ARCHITECTURE BLUEPRINT: PROBE RUNNER ASSEMBLY (V.3 role 15, BR-REG-02)

 1. Role:
    - Builds the regional runner handler with guarded transports.
 2. Invariants:
    - Every value comes from the operator. Zero inline comments below this header.
*/
package centralizedobservability

import (
	"net/http"
	"time"

	restv1 "internal-developer-platform/src/features/centralized-observability/internal/api/rest/v1"
	"internal-developer-platform/src/infra/clients/resilience"
)

func NewProbeRunner(secret string, maxTimeout time.Duration, allowedPrivateCIDRs []string) http.Handler {
	return restv1.ProbeRunner{
		Secret: secret, MaxTimeout: maxTimeout,
		Client: resilience.NewGuardedHTTPClient(maxTimeout, allowedPrivateCIDRs),
		Dialer: resilience.NewGuardedDialer(allowedPrivateCIDRs),
	}
}
