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
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/shared/errors"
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
	start := time.Now()
	out := kubernetesworkloadprovisioning.AsyncJobDriftResult{Revoked: true, Granted: false, Reason: "rbac bridge unavailable", Directive: "DISCARD"}
	err := observability.WithClientSpan(ctx, "bridge.workload_rbac.evaluate_async_job_drift", func(spanCtx context.Context) error {
		if b.disabled.Load() {
			return errors.NewDownstreamUnavailableError("workload rbac bridge disabled by runtime kill switch: fail-closed")
		}
		if b.rbac == nil {
			return errors.NewDownstreamUnavailableError("rbac bridge provider unavailable: fail-closed")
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
		result, callErr := b.rbac.EvaluateAsyncJobDrift(callCtx, req.SubjectID, req.JTI, req.QueueLatency)
		out = kubernetesworkloadprovisioning.AsyncJobDriftResult{
			Revoked:   callErr != nil || !result.Granted,
			Granted:   callErr == nil && result.Granted,
			Reason:    result.Reason,
			Directive: result.Directive,
		}
		return callErr
	},
		attribute.String("integration.id", workloadRBACBridgeIntegrationID),
		attribute.String("subject.id", req.SubjectID),
	)
	if err != nil {
		observability.RecordIntegrationCall(workloadRBACBridgeIntegrationID, "evaluate_async_job_drift", "error", "unavailable", time.Since(start))
		return out, err
	}
	observability.RecordIntegrationCall(workloadRBACBridgeIntegrationID, "evaluate_async_job_drift", "success", "", time.Since(start))
	return out, nil
}
