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
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/shared/errors"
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
	start := time.Now()
	out := gitopsreconciliation.TaskLeaseResult{Granted: false, Reason: "rbac bridge unavailable", Directive: "DENY"}
	err := observability.WithClientSpan(ctx, "bridge.gitops_rbac.evaluate_task_lease", func(spanCtx context.Context) error {
		if b.disabled.Load() {
			return errors.NewDownstreamUnavailableError("gitops rbac bridge disabled by runtime kill switch: fail-closed")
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
		result, callErr := b.rbac.EvaluateTaskLease(callCtx, rbac.TaskLeaseEvalRequest{
			TokenExpired:          req.TokenExpired,
			HasSignedTaskLease:    req.LeaseToken != "",
			LeaseExpired:          req.LeaseExpired,
			IsIdempotentBatchStep: false,
			RefreshSucceeded:      !req.TokenExpired,
		})
		out = gitopsreconciliation.TaskLeaseResult{
			Granted:   callErr == nil && result.Granted,
			Reason:    result.Reason,
			Directive: result.Directive,
		}
		return callErr
	},
		attribute.String("integration.id", gitopsRBACBridgeIntegrationID),
		attribute.String("tenant.id", req.TenantID),
	)
	if err != nil {
		observability.RecordIntegrationCall(gitopsRBACBridgeIntegrationID, "evaluate_task_lease", "error", "unavailable", time.Since(start))
		return out, err
	}
	observability.RecordIntegrationCall(gitopsRBACBridgeIntegrationID, "evaluate_task_lease", "success", "", time.Since(start))
	return out, nil
}
