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
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/shared/errors"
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
	start := time.Now()
	out := deploymentorchestrator.IdentityGateResult{Allowed: false, DenyReason: "identity bridge unavailable"}
	err := observability.WithClientSpan(ctx, "bridge.orchestrator_identity.verify", func(spanCtx context.Context) error {
		if b.disabled.Load() {
			return errors.NewDownstreamUnavailableError("identity bridge disabled by runtime kill switch: fail-closed")
		}
		if b.provider == nil {
			return errors.NewDownstreamUnavailableError("identity bridge provider unavailable: fail-closed")
		}
		if err := resilience.ValidateDeadlineBudget(spanCtx, 50*time.Millisecond, 100*time.Millisecond); err != nil {
			return err
		}
		callCtx := spanCtx
		if _, hasDeadline := spanCtx.Deadline(); !hasDeadline {
			var cancel context.CancelFunc
			callCtx, cancel = context.WithTimeout(spanCtx, b.hopTimeout)
			defer cancel()
		}
		res, callErr := b.provider.VerifyCallerAuthorization(callCtx, identityintegration.CallerAuthCheckRequest{
			TenantID:          req.TenantID,
			SessionID:         req.SessionID,
			Environment:       req.Environment,
			ServiceName:       req.ServiceName,
			RepositoryID:      req.RepositoryID,
			Ref:               req.Ref,
			AgentID:           req.AgentID,
			DelegatingSubject: req.DelegatingSubject,
		})
		out = deploymentorchestrator.IdentityGateResult{
			Allowed:    res.Allowed,
			DenyReason: res.DenyReason,
		}
		return callErr
	},
		attribute.String("integration.id", orchestratorIdentityIntegrationID),
		attribute.String("tenant.id", req.TenantID),
		attribute.String("service.name", req.ServiceName),
	)
	if err != nil {
		observability.RecordIntegrationCall(orchestratorIdentityIntegrationID, "verify_caller", "error", "unavailable", time.Since(start))
		return out, err
	}
	observability.RecordIntegrationCall(orchestratorIdentityIntegrationID, "verify_caller", "success", "", time.Since(start))
	return out, nil
}
