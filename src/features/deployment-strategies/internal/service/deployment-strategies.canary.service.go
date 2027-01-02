/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CANARY PREPARATION AND STEP DRIVER

  - Prepare creates the canary objects and the 100/0 split; a failure leaves the execution ABORTED with its reason.
  - The driver waits each step's pause, then runs the next progression until the rollout ends or is paused.
  - shortcut: the driver is in-process; after a restart the operator resumes the rollout. Move to a durable workflow when restarts must be survived.
*/
package service

import (
	"context"
	"time"

	"internal-developer-platform/src/features/deployment-strategies/internal/contracts"
	"internal-developer-platform/src/features/deployment-strategies/internal/domain/rules"
	"internal-developer-platform/src/features/deployment-strategies/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/errors"
)

func (s *DeploymentStrategiesService) SetCanaryProvisioner(canary ports.CanaryProvisionerPort, subsets ports.SubsetTrafficPort) {
	s.canary, s.subsets = canary, subsets
}

// StopActiveRollout ends the rollout still running for a workload, so it cannot promote over a rollback.
func (s *DeploymentStrategiesService) StopActiveRollout(ctx context.Context, tenantID, namespace, workloadID, reason string) error {
	active, err := s.repo.GetActiveExecutionForWorkload(ctx, tenantID, workloadID)
	if err != nil || active == nil || (active.Namespace != "" && active.Namespace != namespace) {
		return err
	}
	// Removing canary pods needs metrics proving them idle, and without metrics that never happens. A deploy
	// rollback only moves all traffic back, as an operator abort does.
	// shortcut: canary pods stay until the next rollout; remove them here once drain can be proven without metrics.
	if active.Status == contracts.RolloutStatusInitializing || active.Status == contracts.RolloutStatusAborting {
		return s.workflow.Rollback(ctx, active, reason)
	}
	return s.abortRollout(ctx, contracts.AbortRolloutInput{TenantID: tenantID, ExecutionID: active.ID, Reason: reason})
}

// StartDeployRollout is StartRollout for a caller that must learn of a failed start.
func (s *DeploymentStrategiesService) StartDeployRollout(ctx context.Context, input contracts.StartRolloutInput) error {
	if s.canary == nil {
		return instrument.FromExternal(errors.NewDownstreamUnavailableError("canary provisioning unavailable: fail-closed"))
	}
	plan, active, err := s.validateAndCheckActive(ctx, input)
	if err != nil || active != nil {
		return err
	}
	execution := buildNewExecution(input, plan.ID)
	if err := s.repo.CreateExecution(ctx, execution); err != nil {
		return err
	}
	if err := s.prepareAndStep(ctx, plan, execution, input.Manifest); err != nil {
		return err
	}
	s.launchDriver(ctx, execution)
	return nil
}

func (s *DeploymentStrategiesService) launchRollout(ctx context.Context, plan *contracts.RolloutPlan, execution contracts.RolloutExecution, manifest string) {
	instrument.Launch(context.WithoutCancel(ctx), func(ctx context.Context) {
		if err := s.prepareAndStep(ctx, plan, execution, manifest); err != nil {
			rolloutObserver{}.Recovered(ctx, "rollout.start", err)
			return
		}
		s.drive(ctx, execution.TenantID, execution.ID)
	})
}

func (s *DeploymentStrategiesService) launchDriver(ctx context.Context, execution contracts.RolloutExecution) {
	instrument.Launch(context.WithoutCancel(ctx), func(ctx context.Context) {
		s.drive(ctx, execution.TenantID, execution.ID)
	})
}

func (s *DeploymentStrategiesService) prepareAndStep(ctx context.Context, plan *contracts.RolloutPlan, execution contracts.RolloutExecution, manifest string) error {
	err := s.prepare(ctx, plan, execution, manifest)
	if err != nil {
		if saveErr := s.repo.UpdateExecutionStatus(context.WithoutCancel(ctx), contracts.ExecutionStatusUpdate{
			TenantID: execution.TenantID, ExecutionID: execution.ID, Status: contracts.RolloutStatusAborted,
			ErrorMsg: err.Error(), ExpectedVersion: execution.Version,
		}); saveErr != nil {
			rolloutObserver{}.Recovered(ctx, "rollout.persist_failed_start", saveErr)
		}
		return err
	}
	return s.progressRollout(ctx, execution.TenantID, execution.ID)
}

func (s *DeploymentStrategiesService) prepare(ctx context.Context, plan *contracts.RolloutPlan, execution contracts.RolloutExecution, manifest string) error {
	if len(plan.Steps) == 0 {
		return instrument.FromExternal(errors.NewRuleViolationError(contracts.RuleIDDestinations, "rollout plan declares no steps"))
	}
	target := ports.RolloutTarget{TenantID: execution.TenantID, ClusterID: execution.ClusterID, Namespace: execution.Scope(), WorkloadID: execution.WorkloadID}
	// WHY: reading the split runs the namespace ownership guard before anything is created.
	if _, err := s.subsets.GetDestinationWeights(ctx, target); err != nil {
		return err
	}
	if err := s.canary.EnsureCanary(ctx, target, execution.TargetImage, plan.Replicas, manifest); err != nil {
		return err
	}
	return s.subsets.SetDestinationWeights(ctx, target, startSplit())
}

func (s *DeploymentStrategiesService) drive(ctx context.Context, tenantID, executionID string) {
	for {
		wait, active, err := s.nextStepWait(ctx, tenantID, executionID)
		if err == nil && active {
			select {
			case <-ctx.Done():
				return
			case <-time.After(wait):
			}
			_, active, err = s.nextStepWait(ctx, tenantID, executionID)
		}
		if err == nil && active {
			err = s.progressRollout(ctx, tenantID, executionID)
		}
		if err != nil {
			rolloutObserver{}.Recovered(ctx, "rollout.progression", err)
		}
		if err != nil || !active {
			return
		}
	}
}

// nextStepWait reports how long the current step still holds and whether the rollout is still running.
func (s *DeploymentStrategiesService) nextStepWait(ctx context.Context, tenantID, executionID string) (time.Duration, bool, error) {
	exec, err := s.repo.GetExecution(ctx, tenantID, executionID)
	if err != nil {
		return 0, false, err
	}
	if !rules.RolloutProgressing(*exec) {
		return 0, false, nil
	}
	plan, err := s.repo.GetPlan(ctx, tenantID, exec.PlanID)
	if err != nil {
		return 0, false, err
	}
	return rules.StepHold(*exec, *plan), true, nil
}
