/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ORCHESTRATOR <-> IDENTITY BRIDGE (X-03, I-04, I-06, I-15)

 1. Role:
    - Bridges deployment-orchestrator caller verification gate to identityintegration.IdentityBridgeProvider.
 2. Invariants:
    - Fail-closed when provider is nil, erroring, or kill-switched; zero inline comments below header.
*/
package bridges

import (
	"context"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/attribute"

	deploymentorchestrator "internal-developer-platform/src/features/deployment-orchestrator"
	identityintegration "internal-developer-platform/src/features/identity-integration"
)

const (
	orchestratorIdentityIntegrationID = "orchestrator-identity-bridge"
	defaultOrchestratorIDTimeout      = 5 * time.Second
)

type OrchestratorIdentityBridge struct {
	provider   identityintegration.IdentityBridgeProvider
	hopTimeout time.Duration
	disabled   atomic.Bool
}

func NewOrchestratorIdentityBridge(provider identityintegration.IdentityBridgeProvider) *OrchestratorIdentityBridge {
	return &OrchestratorIdentityBridge{
		provider:   provider,
		hopTimeout: defaultOrchestratorIDTimeout,
	}
}

func (b *OrchestratorIdentityBridge) SetDisabled(disabled bool) {
	b.disabled.Store(disabled)
}

func (b *OrchestratorIdentityBridge) VerifyCallerAuthorization(ctx context.Context, req deploymentorchestrator.IdentityGateRequest) (deploymentorchestrator.IdentityGateResult, error) {
	fallback := deploymentorchestrator.IdentityGateResult{Allowed: false, DenyReason: "identity bridge unavailable"}
	spec := bridgeCallSpec{
		spanName: "bridge.orchestrator_identity.verify", integrationID: orchestratorIdentityIntegrationID,
		operation: "verify_caller", hopTimeout: b.hopTimeout, disabled: &b.disabled,
		providerNil: b.provider == nil, providerName: "identity",
		attrs: []attribute.KeyValue{attribute.String("tenant.id", req.TenantID), attribute.String("service.name", req.ServiceName)},
	}
	return runBridgeCall(ctx, spec, fallback, func(callCtx context.Context) (deploymentorchestrator.IdentityGateResult, error) {
		res, callErr := b.provider.VerifyCallerAuthorization(callCtx, identityintegration.CallerAuthCheckRequest{
			TenantID: req.TenantID, SessionID: req.SessionID, Environment: req.Environment,
			ServiceName: req.ServiceName, RepositoryID: req.RepositoryID, Ref: req.Ref,
			AgentID: req.AgentID, DelegatingSubject: req.DelegatingSubject,
		})
		return deploymentorchestrator.IdentityGateResult{Allowed: res.Allowed, DenyReason: res.DenyReason}, callErr
	})
}
