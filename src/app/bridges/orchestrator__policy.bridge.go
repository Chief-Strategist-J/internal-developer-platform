/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ORCHESTRATOR <-> POLICY AS CODE BRIDGE (X-03, I-04, I-06, I-15)

 1. Role:
    - Bridges deployment-orchestrator policy admission gate to policyascode.PolicyBridgeProvider.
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
	policyascode "internal-developer-platform/src/features/policy-as-code"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/shared/errors"
)

const orchestratorPolicyIntegrationID = "deployment-orchestrator-policy-as-code"

type OrchestratorPolicyBridge struct {
	provider   policyascode.PolicyBridgeProvider
	hopTimeout time.Duration
	disabled   atomic.Bool
}

func NewOrchestratorPolicyBridge(provider policyascode.PolicyBridgeProvider) *OrchestratorPolicyBridge {
	return &OrchestratorPolicyBridge{
		provider:   provider,
		hopTimeout: defaultOrchestratorGateTimeout,
	}
}

func (b *OrchestratorPolicyBridge) SetDisabled(disabled bool) {
	b.disabled.Store(disabled)
}

func (b *OrchestratorPolicyBridge) CheckWorkloadPolicy(ctx context.Context, req deploymentorchestrator.PolicyGateRequest) (deploymentorchestrator.PolicyGateResult, error) {
	start := time.Now()
	out := deploymentorchestrator.PolicyGateResult{Allowed: false, BlockReason: "policy-as-code bridge unavailable"}
	err := observability.WithClientSpan(ctx, "bridge.orchestrator_policy.check", func(spanCtx context.Context) error {
		if b.disabled.Load() {
			return errors.NewDownstreamUnavailableError("policy-as-code bridge disabled by runtime kill switch: fail-closed")
		}
		if b.provider == nil {
			return errors.NewDownstreamUnavailableError("policy-as-code bridge provider unavailable: fail-closed")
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
		exc, callErr := b.provider.GetActiveExceptionForWorkload(callCtx, req.TenantID, req.Namespace, req.WorkloadName)
		if callErr != nil {
			return callErr
		}
		out = deploymentorchestrator.PolicyGateResult{Allowed: true}
		if exc != nil {
			out.ExceptionID = exc.PublicID
		}
		return nil
	},
		attribute.String("integration.id", orchestratorPolicyIntegrationID),
		attribute.String("tenant.id", req.TenantID),
		attribute.String("workload.name", req.WorkloadName),
	)
	if err != nil {
		observability.RecordIntegrationCall(orchestratorPolicyIntegrationID, "check_workload_policy", "error", "unavailable", time.Since(start))
		return out, err
	}
	observability.RecordIntegrationCall(orchestratorPolicyIntegrationID, "check_workload_policy", "success", "", time.Since(start))
	return out, nil
}
