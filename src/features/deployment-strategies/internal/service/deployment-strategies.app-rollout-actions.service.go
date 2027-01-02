/*
ALGORITHM & ARCHITECTURE BLUEPRINT: APP ROLLOUT OPERATOR ACTIONS

  - Every action is gated by the state table before the engine or the mesh is touched.
*/
package service

import (
	"context"

	"internal-developer-platform/src/features/deployment-strategies/internal/contracts"
	"internal-developer-platform/src/features/deployment-strategies/internal/domain/rules"
	"internal-developer-platform/src/features/deployment-strategies/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/errors"
)

type ActionCommand struct {
	Key    ports.RolloutKey
	Action rules.RolloutAction
	Reason string
}

func (s *AppRolloutService) allowed(ctx context.Context, key ports.RolloutKey, action rules.RolloutAction) (*contracts.RolloutExecution, error) {
	if _, err := s.repo.GetAppRollout(ctx, key); err != nil {
		return nil, err
	}
	exec, err := s.core.repo.GetExecution(ctx, key.TenantID, key.RolloutID)
	if err != nil {
		return nil, err
	}
	if err := rules.AllowAction(action, exec.Status); err != nil {
		return nil, instrument.FromExternal(errors.NewConflictError(err.Error()))
	}
	return exec, nil
}

func (s *AppRolloutService) Act(ctx context.Context, cmd ActionCommand) (contracts.RolloutView, error) {
	exec, err := s.allowed(ctx, cmd.Key, cmd.Action)
	if err != nil {
		return contracts.RolloutView{}, err
	}
	switch cmd.Action {
	case rules.ActionPause:
		err = s.moveTo(ctx, exec, contracts.RolloutStatusPaused)
	case rules.ActionResume:
		err = s.resume(ctx, exec)
	case rules.ActionPromote:
		err = s.core.workflow.Promote(ctx, exec)
	case rules.ActionAbort:
		err = s.core.AbortRollout(ctx, contracts.AbortRolloutInput{TenantID: exec.TenantID, ExecutionID: exec.ID, Reason: cmd.Reason})
	case rules.ActionRollback:
		err = s.core.workflow.Rollback(ctx, exec, cmd.Reason)
	}
	if err != nil {
		return contracts.RolloutView{}, err
	}
	return s.repo.GetAppRollout(ctx, cmd.Key)
}

func (s *AppRolloutService) moveTo(ctx context.Context, exec *contracts.RolloutExecution, status contracts.RolloutStatus) error {
	if err := checkTransition(ctx, exec.Status, status); err != nil {
		return err
	}
	return s.core.repo.UpdateExecutionStatus(ctx, contracts.ExecutionStatusUpdate{
		TenantID: exec.TenantID, ExecutionID: exec.ID, Status: status,
		StepIndex: exec.CurrentStepIndex, WeightPct: exec.CurrentWeightPct, ExpectedVersion: exec.Version,
	})
}

func (s *AppRolloutService) resume(ctx context.Context, exec *contracts.RolloutExecution) error {
	if exec.Status == contracts.RolloutStatusPaused {
		if err := s.moveTo(ctx, exec, contracts.RolloutStatusRoutingStep); err != nil {
			return err
		}
	}
	stepErr := s.core.AdvanceRolloutStep(ctx, exec.TenantID, exec.ID)
	if stepErr == nil {
		if s.core.canary != nil {
			s.core.launchDriver(ctx, *exec)
		}
		return nil
	}
	after, err := s.core.repo.GetExecution(ctx, exec.TenantID, exec.ID)
	if err != nil || after.Status != contracts.RolloutStatusAborted {
		return stepErr
	}
	rolloutObserver{}.Recovered(ctx, "rollout.progression", stepErr)
	return nil
}

type TrafficCommand struct {
	Key          ports.RolloutKey
	Version      int64
	Destinations []contracts.WeightedDestination
}

func (s *AppRolloutService) SetTraffic(ctx context.Context, cmd TrafficCommand) (contracts.RolloutStatusView, error) {
	if err := rules.ValidateDestinations(cmd.Destinations); err != nil {
		return contracts.RolloutStatusView{}, instrument.FromExternal(errors.NewRuleViolationError(contracts.RuleIDDestinations, err.Error()))
	}
	exec, err := s.allowed(ctx, cmd.Key, rules.ActionTraffic)
	if err != nil {
		return contracts.RolloutStatusView{}, err
	}
	if exec.Version != cmd.Version {
		return contracts.RolloutStatusView{}, instrument.FromExternal(errors.NewPreconditionFailedError("If-Match does not match the current version"))
	}
	if err := s.applyTraffic(ctx, exec, cmd.Destinations); err != nil {
		return contracts.RolloutStatusView{}, err
	}
	return s.Status(ctx, cmd.Key)
}

func (s *AppRolloutService) applyTraffic(ctx context.Context, exec *contracts.RolloutExecution, destinations []contracts.WeightedDestination) error {
	update := contracts.ExecutionStatusUpdate{
		TenantID: exec.TenantID, ExecutionID: exec.ID, Status: exec.Status,
		StepIndex: exec.CurrentStepIndex, WeightPct: exec.CurrentWeightPct, ExpectedVersion: exec.Version,
	}
	if err := s.core.repo.UpdateExecutionStatus(ctx, update); err != nil {
		return err
	}
	target := ports.RolloutTarget{TenantID: exec.TenantID, ClusterID: exec.ClusterID, Namespace: exec.Namespace, WorkloadID: exec.WorkloadID}
	if err := s.subsets.SetDestinationWeights(ctx, target, destinations); err != nil {
		return err
	}
	update.WeightPct, update.ExpectedVersion = rules.CanaryWeight(destinations), exec.Version+1
	return s.core.repo.UpdateExecutionStatus(ctx, update)
}
