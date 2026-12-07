/*
ALGORITHM & ARCHITECTURE BLUEPRINT: WORKLOAD <-> RBAC BRIDGE (X-03, GO-INT-001, I-04, I-06, I-15, I-120)

 1. Role:
    - Implements kubernetes-workload-provisioning's AsyncDriftBridge using rbac.RBACBridgeProvider via root index imports only.
 2. Invariants:
    - Fail-closed: RBAC unavailability, error, or kill switch marks async job revoked (I-06, I-15).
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
	rbac "internal-developer-platform/src/features/role-based-access-control"
)

const (
	workloadRBACBridgeIntegrationID = "kubernetes-workload-provisioning-rbac-async-drift"
	defaultWorkloadRBACHopTimeout   = 2 * time.Second
)

type WorkloadRBACBridge struct {
	rbac       rbac.RBACBridgeProvider
	hopTimeout time.Duration
	disabled   atomic.Bool
}

func NewWorkloadRBACBridge(rbacProvider rbac.RBACBridgeProvider) *WorkloadRBACBridge {
	return &WorkloadRBACBridge{
		rbac:       rbacProvider,
		hopTimeout: defaultWorkloadRBACHopTimeout,
	}
}

func (b *WorkloadRBACBridge) SetDisabled(disabled bool) {
	b.disabled.Store(disabled)
}

func (b *WorkloadRBACBridge) EvaluateAsyncJobDrift(ctx context.Context, req kubernetesworkloadprovisioning.AsyncJobDriftRequest) (kubernetesworkloadprovisioning.AsyncJobDriftResult, error) {
	fallback := kubernetesworkloadprovisioning.AsyncJobDriftResult{Revoked: true, Granted: false, Reason: "rbac bridge unavailable", Directive: "DISCARD"}
	spec := bridgeCallSpec{
		spanName: "bridge.workload_rbac.evaluate_async_job_drift", integrationID: workloadRBACBridgeIntegrationID,
		operation: "evaluate_async_job_drift", hopTimeout: b.hopTimeout, disabled: &b.disabled,
		providerNil: b.rbac == nil, providerName: "rbac",
		attrs: []attribute.KeyValue{attribute.String("subject.id", req.SubjectID)},
	}
	return runBridgeCall(ctx, spec, fallback, func(callCtx context.Context) (kubernetesworkloadprovisioning.AsyncJobDriftResult, error) {
		result, callErr := b.rbac.EvaluateAsyncJobDrift(callCtx, req.SubjectID, req.JTI, req.QueueLatency)
		return kubernetesworkloadprovisioning.AsyncJobDriftResult{
			Revoked: callErr != nil || !result.Granted, Granted: callErr == nil && result.Granted,
			Reason: result.Reason, Directive: result.Directive,
		}, callErr
	})
}
