/*
ALGORITHM & ARCHITECTURE BLUEPRINT: WORKLOAD <-> POLICY-AS-CODE BRIDGE (X-03, GO-INT-001, I-04, I-06, I-15, I-120)

 1. Role:
    - Implements kubernetes-workload-provisioning's PolicyExceptionBridge using policy-as-code's
      PolicyBridgeProvider via root index imports only.
 2. Invariants:
    - Fail-closed when policy provider is nil, erroring, or kill-switched (I-06, I-15).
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

	kubernetesworkloadprovisioning "internal-developer-platform/src/features/kubernetes-workload-provisioning"
	policyascode "internal-developer-platform/src/features/policy-as-code"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/shared/errors"
)

const (
	workloadPolicyBridgeIntegrationID = "kubernetes-workload-provisioning-policy-exceptions"
	defaultWorkloadPolicyHopTimeout   = 2 * time.Second
)

type WorkloadPolicyBridge struct {
	policy     policyascode.PolicyBridgeProvider
	hopTimeout time.Duration
	disabled   atomic.Bool
}

func NewWorkloadPolicyBridge(policy policyascode.PolicyBridgeProvider) *WorkloadPolicyBridge {
	return &WorkloadPolicyBridge{
		policy:     policy,
		hopTimeout: defaultWorkloadPolicyHopTimeout,
	}
}

func (b *WorkloadPolicyBridge) SetDisabled(disabled bool) {
	b.disabled.Store(disabled)
}

func (b *WorkloadPolicyBridge) GetActiveExceptionForWorkload(ctx context.Context, tenantID string, namespace string, workloadName string) (*kubernetesworkloadprovisioning.ActivePolicyException, error) {
	start := time.Now()
	var mapped *kubernetesworkloadprovisioning.ActivePolicyException
	err := observability.WithClientSpan(ctx, "bridge.workload_policy.get_active_exception", func(spanCtx context.Context) error {
		if b.disabled.Load() {
			return errors.NewDownstreamUnavailableError("workload policy bridge disabled by runtime kill switch: fail-closed")
		}
		if b.policy == nil {
			return errors.NewDownstreamUnavailableError("policy bridge provider unavailable: fail-closed")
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
		exc, callErr := b.policy.GetActiveExceptionForWorkload(callCtx, tenantID, namespace, workloadName)
		if callErr != nil || exc == nil {
			return callErr
		}
		mapped = &kubernetesworkloadprovisioning.ActivePolicyException{
			PublicID:   exc.PublicID,
			ApproverID: exc.ApproverID,
		}
		return nil
	},
		attribute.String("integration.id", workloadPolicyBridgeIntegrationID),
		attribute.String("tenant.id", tenantID),
		attribute.String("workload.name", workloadName),
	)
	if err != nil {
		observability.RecordIntegrationCall(workloadPolicyBridgeIntegrationID, "get_active_exception", "error", "unavailable", time.Since(start))
		return nil, err
	}
	observability.RecordIntegrationCall(workloadPolicyBridgeIntegrationID, "get_active_exception", "success", "", time.Since(start))
	return mapped, nil
}
