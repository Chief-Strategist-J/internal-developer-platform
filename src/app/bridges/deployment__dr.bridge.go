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
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/shared/errors"
)

const (
	drBridgeIntegrationID    = "deployment-strategies-disaster-recovery-fencing"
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
	start := time.Now()
	var fenced bool
	err := observability.WithClientSpan(ctx, "bridge.deployment_dr.is_workload_fenced", func(spanCtx context.Context) error {
		if b.disabled.Load() {
			fenced = true
			return errors.NewDownstreamUnavailableError("dr fencing bridge disabled by runtime kill switch: fail-closed")
		}
		if b.dr == nil {
			fenced = true
			return errors.NewDownstreamUnavailableError("dr fencing bridge provider unavailable: fail-closed")
		}
		if err := resilience.ValidateDeadlineBudget(spanCtx, 50*time.Millisecond, 100*time.Millisecond); err != nil {
			fenced = true
			return err
		}
		callCtx := spanCtx
		if _, hasDeadline := spanCtx.Deadline(); !hasDeadline {
			var cancel context.CancelFunc
			callCtx, cancel = context.WithTimeout(spanCtx, b.hopTimeout)
			defer cancel()
		}
		res, callErr := b.dr.IsWorkloadFenced(callCtx, tenantID, workloadID)
		if callErr != nil {
			fenced = true
			return callErr
		}
		fenced = res
		return nil
	},
		attribute.String("integration.id", drBridgeIntegrationID),
		attribute.String("tenant.id", tenantID),
		attribute.String("workload.id", workloadID),
	)
	if err != nil {
		observability.RecordIntegrationCall(drBridgeIntegrationID, "is_workload_fenced", "error", "unavailable", time.Since(start))
		return true, err
	}
	observability.RecordIntegrationCall(drBridgeIntegrationID, "is_workload_fenced", "success", "", time.Since(start))
	return fenced, nil
}

var _ deploymentstrategies.DRGuardBridge = (*DeploymentDRBridge)(nil)
