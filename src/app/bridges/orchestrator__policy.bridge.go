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
	fallback := deploymentorchestrator.PolicyGateResult{Allowed: false, BlockReason: "policy-as-code bridge unavailable"}
	spec := bridgeCallSpec{
		spanName: "bridge.orchestrator_policy.check", integrationID: orchestratorPolicyIntegrationID,
		operation: "check_workload_policy", hopTimeout: b.hopTimeout, disabled: &b.disabled,
		providerNil: b.provider == nil, providerName: "policy-as-code",
		attrs: []attribute.KeyValue{attribute.String("tenant.id", req.TenantID), attribute.String("workload.name", req.WorkloadName)},
	}
	return runBridgeCall(ctx, spec, fallback, func(callCtx context.Context) (deploymentorchestrator.PolicyGateResult, error) {
		verdict, callErr := b.provider.EvaluateWorkloadAdmission(callCtx, policyascode.WorkloadAdmissionInput{
			TenantID: req.TenantID, Namespace: req.Namespace, WorkloadName: req.WorkloadName, ResourceJSON: req.ResourceJSON,
		})
		if callErr != nil {
			return fallback, callErr
		}
		out := deploymentorchestrator.PolicyGateResult{Allowed: verdict.Allowed, BlockReason: verdict.DenialReason}
		if !verdict.ExceptionApplied {
			return out, nil
		}
		exc, callErr := b.provider.GetActiveExceptionForWorkload(callCtx, req.TenantID, req.Namespace, req.WorkloadName)
		if callErr != nil {
			return fallback, callErr
		}
		if exc != nil {
			out.ExceptionID = exc.PublicID
		}
		return out, nil
	})
}
