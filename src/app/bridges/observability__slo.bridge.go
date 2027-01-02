/*
ALGORITHM & ARCHITECTURE BLUEPRINT: OBSERVABILITY <-> SLO MANAGEMENT BRIDGE (X-03, BR-SVC-01)

 1. Role:
    - Gives the service status rollup the SLO latency threshold of a service.
 2. Invariants:
    - Root index imports only (X-05); a missing provider is an error, never "no threshold" (I-06); zero retries (X-06).
    - Zero inline comments below header.
*/
package bridges

import (
	"context"
	"time"

	slomanagement "internal-developer-platform/src/features/slo-management"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

type ObservabilitySLOBridge struct {
	provider func() *slomanagement.SLOManagementModule
	timeout  time.Duration
}

func NewObservabilitySLOBridge(provider func() *slomanagement.SLOManagementModule, timeout time.Duration) *ObservabilitySLOBridge {
	return &ObservabilitySLOBridge{provider: provider, timeout: timeout}
}

func (b *ObservabilitySLOBridge) LatencyThresholdMs(ctx context.Context, tenantID, serviceName string) (int, error) {
	module := b.provider()
	if module == nil {
		return 0, sharedErrors.NewDownstreamUnavailableError("slo management is not available")
	}
	callCtx, cancel := context.WithTimeout(ctx, b.timeout)
	defer cancel()
	return module.LatencyThresholdMs(callCtx, tenantID, serviceName)
}
