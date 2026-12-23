/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT <-> DISASTER RECOVERY BRIDGE (X-03, GO-INT-001, I-04, I-06, I-15, I-120)

 1. Role:
    - Implements deploymentstrategies.DRGuardBridge using disasterrecovery.DRBridgeProvider.
 2. Invariants:
    - Root index imports only; zero internal/ imports.
    - Fail-closed when DR provider is nil, erroring, or kill-switched (I-06, P0-12).
    - Enforces caller deadline budget / derived hop timeout (I-04).
    - Emits OTel client spans (I-10) and standard integration telemetry (I-120).
    - Zero inline comments below header.
*/
package bridges

import (
	"context"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/attribute"

	deploymentstrategies "internal-developer-platform/src/features/deployment-strategies"
	disasterrecovery "internal-developer-platform/src/features/disaster-recovery"
)

const (
	drBridgeIntegrationID     = "deployment-strategies-disaster-recovery-fencing"
	defaultDRBridgeHopTimeout = 2 * time.Second
)

type DeploymentDRBridge struct {
	dr         disasterrecovery.DRBridgeProvider
	hopTimeout time.Duration
	disabled   atomic.Bool
}

func NewDeploymentDRBridge(dr disasterrecovery.DRBridgeProvider) *DeploymentDRBridge {
	return &DeploymentDRBridge{
		dr:         dr,
		hopTimeout: defaultDRBridgeHopTimeout,
	}
}

func NewDeploymentDRBridgeWithTimeout(dr disasterrecovery.DRBridgeProvider, hopTimeout time.Duration) *DeploymentDRBridge {
	if hopTimeout <= 0 {
		hopTimeout = defaultDRBridgeHopTimeout
	}
	return &DeploymentDRBridge{
		dr:         dr,
		hopTimeout: hopTimeout,
	}
}

func (b *DeploymentDRBridge) SetDisabled(disabled bool) {
	b.disabled.Store(disabled)
}

func (b *DeploymentDRBridge) IsWorkloadFenced(ctx context.Context, tenantID, workloadID string) (bool, error) {
	spec := bridgeCallSpec{
		spanName: "bridge.deployment_dr.is_workload_fenced", integrationID: drBridgeIntegrationID,
		operation: "is_workload_fenced", hopTimeout: b.hopTimeout, disabled: &b.disabled,
		providerNil: b.dr == nil, providerName: "dr fencing",
		attrs: []attribute.KeyValue{attribute.String("tenant.id", tenantID), attribute.String("workload.id", workloadID)},
	}
	return runBridgeCall(ctx, spec, true, func(callCtx context.Context) (bool, error) {
		return b.dr.IsWorkloadFenced(callCtx, tenantID, workloadID)
	})
}

var _ deploymentstrategies.DRGuardBridge = (*DeploymentDRBridge)(nil)
