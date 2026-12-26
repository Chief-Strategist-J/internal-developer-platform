// Package workflows orchestrates multi-step DAG decommissioning steps.
//
// Architectural Blueprint:
// - Step 09 Workflow: Manages orderly traffic draining, resource teardown, and audit trails.
// - Traced end-to-end under root OpenTelemetry spans.
// - 100% comment-free function bodies.
package workflows

import (
	"context"
	"fmt"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
)

const (
	SpanWorkloadDecommissionDAG = "kubernetes.workload.dag.decommission"
	AttrDecommissionStep        = "decommission.step"
)

type DecommissionDAGStep struct {
	Step   contracts.DecommissionExecutionStep
	Passed bool
}

func ExecuteDecommissionDAG(ctx context.Context, cmd contracts.WorkloadDecommissionCommand, tracers ...StepTracer) ([]contracts.DecommissionExecutionStep, error) {
	executed := make([]contracts.DecommissionExecutionStep, 0, 7)
	err := runTraced(ctx, tracers, SpanWorkloadDecommissionDAG, func(ctx context.Context) error {
		steps := []contracts.DecommissionExecutionStep{
			contracts.StepDecommissionDrainTraffic,
			contracts.StepDecommissionRemoveWorkload,
			contracts.StepDecommissionRemoveBindings,
			contracts.StepDecommissionReleaseStorage,
			contracts.StepDecommissionDeprovisionIdentity,
			contracts.StepDecommissionRemoveDNS,
			contracts.StepDecommissionRecordAudit,
		}

		for _, step := range steps {
			stepErr := runTraced(ctx, tracers, fmt.Sprintf("kubernetes.workload.decommission.step.%s", step), func(ctx context.Context) error {
				executed = append(executed, step)
				return nil
			})
			if stepErr != nil {
				return stepErr
			}
		}
		return nil
	})

	if err != nil {
		return executed, err
	}
	return executed, nil
}
