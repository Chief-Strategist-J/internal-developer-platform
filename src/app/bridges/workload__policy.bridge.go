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
	spec := bridgeCallSpec{
		spanName: "bridge.workload_policy.get_active_exception", integrationID: workloadPolicyBridgeIntegrationID,
		operation: "get_active_exception", hopTimeout: b.hopTimeout, disabled: &b.disabled,
		providerNil: b.policy == nil, providerName: "policy",
		attrs: []attribute.KeyValue{attribute.String("tenant.id", tenantID), attribute.String("workload.name", workloadName)},
	}
	return runBridgeCall(ctx, spec, (*kubernetesworkloadprovisioning.ActivePolicyException)(nil), func(callCtx context.Context) (*kubernetesworkloadprovisioning.ActivePolicyException, error) {
		exc, callErr := b.policy.GetActiveExceptionForWorkload(callCtx, tenantID, namespace, workloadName)
		if callErr != nil || exc == nil {
			return nil, callErr
		}
		return &kubernetesworkloadprovisioning.ActivePolicyException{PublicID: exc.PublicID, ApproverID: exc.ApproverID}, nil
	})
}
