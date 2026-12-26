/*
ALGORITHM & ARCHITECTURE BLUEPRINT: OPERATOR DRIVEN ROLLOUT STEPS

  - Promote checks canary readiness first; rollback drains and verifies zero canary traffic before scale down.
*/
package workflows

import (
	"context"

	"internal-developer-platform/src/features/deployment-strategies/internal/contracts"
	"internal-developer-platform/src/features/deployment-strategies/internal/domain/rules"
)

func (w *CanaryRolloutWorkflow) Promote(ctx context.Context, exec *contracts.RolloutExecution) error {
	health, err := w.orchestrator.GetCanaryHealth(ctx, exec.Scope(), exec.WorkloadID)
	if err != nil {
		return err
	}
	if err := w.observer.Rule(ctx, "canary_readiness", func() error { return rules.ValidateCanaryReadiness(health) }); err != nil {
		return err
	}
	return w.observer.Step(ctx, "promote", func(ctx context.Context) error {
		return w.promoteRollout(ctx, exec.TenantID, exec)
	})
}

func (w *CanaryRolloutWorkflow) Rollback(ctx context.Context, exec *contracts.RolloutExecution, reason string) error {
	return w.observer.Step(ctx, "rollback", func(ctx context.Context) error {
		return w.teardown(ctx, exec.TenantID, exec, reason)
	})
}
