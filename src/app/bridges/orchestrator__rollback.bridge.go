/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ORCHESTRATOR <-> AUTOMATED ROLLBACK BRIDGE (X-03, I-04, I-06, I-15)

1. Role:
   - Enforces RB-05 (rolled-back SHA freeze) and RB-06 (repeat-rollback breaker) across features
     before deployment-orchestrator promotes or starts a release.
2. Invariants:
   - Root index imports only (X-05); zero internal/ imports.
   - Fail-closed when provider is nil, erroring, or kill-switched (I-06).
   - Zero inline comments below header.
*/

package bridges

import (
	"context"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/attribute"

	automatedrollback "internal-developer-platform/src/features/automated-rollback"
)

const (
	rollbackBridgeIntegrationID = "deployment-orchestrator-automated-rollback-freeze-gate"
	defaultRollbackHopTimeout   = 2 * time.Second
)

type RollbackReleaseDecision struct {
	Allowed bool
	Reason  string
}

type OrchestratorRollbackBridge struct {
	provider   automatedrollback.RollbackBridgeProvider
	hopTimeout time.Duration
	disabled   atomic.Bool
}

func NewOrchestratorRollbackBridge(provider automatedrollback.RollbackBridgeProvider) *OrchestratorRollbackBridge {
	return &OrchestratorRollbackBridge{provider: provider, hopTimeout: defaultRollbackHopTimeout}
}

func (b *OrchestratorRollbackBridge) SetDisabled(disabled bool) {
	b.disabled.Store(disabled)
}

func (b *OrchestratorRollbackBridge) CheckReleaseAllowed(ctx context.Context, tenantID, serviceName, targetSHA string) (RollbackReleaseDecision, error) {
	spec := bridgeCallSpec{
		spanName: "bridge.orchestrator_rollback.check_release_allowed", integrationID: rollbackBridgeIntegrationID,
		operation: "check_release_allowed", hopTimeout: b.hopTimeout, disabled: &b.disabled,
		providerNil: b.provider == nil, providerName: "automated rollback freeze",
		attrs: []attribute.KeyValue{attribute.String("tenant.id", tenantID), attribute.String("service.name", serviceName)},
	}
	return runBridgeCall(ctx, spec, RollbackReleaseDecision{Allowed: false, Reason: "automated-rollback bridge fail-closed"}, func(callCtx context.Context) (RollbackReleaseDecision, error) {
		allowed, reason, err := b.provider.CheckReleaseAllowed(callCtx, tenantID, serviceName, targetSHA)
		return RollbackReleaseDecision{Allowed: allowed, Reason: reason}, err
	})
}
