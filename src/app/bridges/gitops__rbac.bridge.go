/*
ALGORITHM & ARCHITECTURE BLUEPRINT: GITOPS <-> RBAC BRIDGE (X-03, GO-INT-001, I-04, I-06, I-15, I-120)

 1. Role:
    - Implements gitopsreconciliation.TaskLeaseBridge using rbac.RBACBridgeProvider via root index imports only.
 2. Invariants:
    - Fail-closed when RBAC provider is nil, erroring, or kill-switched (I-06, I-15).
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

	gitopsreconciliation "internal-developer-platform/src/features/gitops-reconciliation"
	rbac "internal-developer-platform/src/features/role-based-access-control"
)

const (
	gitopsRBACBridgeIntegrationID = "gitops-reconciliation-rbac-task-lease"
	defaultGitopsRBACHopTimeout   = 2 * time.Second
)

type GitopsRBACBridge struct {
	rbac       rbac.RBACBridgeProvider
	hopTimeout time.Duration
	disabled   atomic.Bool
}

func NewGitopsRBACBridge(rbacProvider rbac.RBACBridgeProvider) *GitopsRBACBridge {
	return &GitopsRBACBridge{
		rbac:       rbacProvider,
		hopTimeout: defaultGitopsRBACHopTimeout,
	}
}

func (b *GitopsRBACBridge) SetDisabled(disabled bool) {
	b.disabled.Store(disabled)
}

func (b *GitopsRBACBridge) EvaluateTaskLease(ctx context.Context, req gitopsreconciliation.TaskLeaseRequest) (gitopsreconciliation.TaskLeaseResult, error) {
	fallback := gitopsreconciliation.TaskLeaseResult{Granted: false, Reason: "rbac bridge unavailable", Directive: "DENY"}
	spec := bridgeCallSpec{
		spanName: "bridge.gitops_rbac.evaluate_task_lease", integrationID: gitopsRBACBridgeIntegrationID,
		operation: "evaluate_task_lease", hopTimeout: b.hopTimeout, disabled: &b.disabled,
		providerNil: b.rbac == nil, providerName: "rbac",
		attrs: []attribute.KeyValue{attribute.String("tenant.id", req.TenantID)},
	}
	return runBridgeCall(ctx, spec, fallback, func(callCtx context.Context) (gitopsreconciliation.TaskLeaseResult, error) {
		result, callErr := b.rbac.EvaluateTaskLease(callCtx, rbac.TaskLeaseEvalRequest{
			TokenExpired: req.TokenExpired, HasSignedTaskLease: req.LeaseToken != "",
			LeaseExpired: req.LeaseExpired, RefreshSucceeded: !req.TokenExpired,
		})
		return gitopsreconciliation.TaskLeaseResult{Granted: callErr == nil && result.Granted, Reason: result.Reason, Directive: result.Directive}, callErr
	})
}
