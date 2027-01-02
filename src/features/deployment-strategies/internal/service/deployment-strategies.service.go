/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT STRATEGIES SERVICE (V.3 role 07)

1. Purpose:
   - Primary domain service implementing progressive delivery orchestration.
   - Enforces request validation, plan verification, idempotency, and workflow step execution.
2. Invariants:
   - Zero inline comments below header.
*/

package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/deployment-strategies/internal/contracts"
	"internal-developer-platform/src/features/deployment-strategies/internal/domain/machines"
	"internal-developer-platform/src/features/deployment-strategies/internal/domain/rules"
	"internal-developer-platform/src/features/deployment-strategies/internal/domain/workflows"
	"internal-developer-platform/src/features/deployment-strategies/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/ids"
)

type DeploymentStrategiesService struct {
	repo     ports.RepositoryPort
	traffic  ports.TrafficPort
	workflow *workflows.CanaryRolloutWorkflow
	runs     ports.DeployRunLookupPort
	nowFunc  func() time.Time
	canary   ports.CanaryProvisionerPort
	subsets  ports.SubsetTrafficPort
}

func (s *DeploymentStrategiesService) SetDeployRunLookup(runs ports.DeployRunLookupPort) {
	s.runs = runs
}

func (s *DeploymentStrategiesService) applyDeployRun(ctx context.Context, input contracts.StartRolloutInput) (contracts.StartRolloutInput, error) {
	if strings.TrimSpace(input.DeployRunID) == "" {
		return input, nil
	}
	var runID string
	err := checkSchema(ctx, "deploy_run_id", func() (vErr error) {
		runID, vErr = contracts.ValidateDeployRunID(input.DeployRunID)
		return vErr
	})
	if err != nil {
		return input, err
	}
	if s.runs == nil {
		return input, instrument.FromExternal(errors.NewDownstreamUnavailableError(contracts.MsgDeployRunBridgeDown))
	}
	run, found, err := s.runs.GetRunSummary(ctx, input.TenantID, runID)
	if err != nil {
		return input, err
	}
	if !found {
		return input, instrument.FromExternal(errors.NewRuleViolationError(contracts.RuleIDDS01, contracts.MsgDeployRunNotFound))
	}
	err = checkSchema(ctx, "apply_deploy_run", func() (vErr error) {
		input, vErr = contracts.ApplyRunToStart(input, run)
		return vErr
	})
	return input, err
}

func NewDeploymentStrategiesService(
	repo ports.RepositoryPort,
	traffic ports.TrafficPort,
	orchestrator ports.OrchestratorPort,
	analysis ports.AnalysisPort,
	drGuard ports.DRGuardPort,
) *DeploymentStrategiesService {
	workflow := workflows.NewCanaryRolloutWorkflow(traffic, orchestrator, analysis, repo, drGuard, rolloutObserver{})
	return &DeploymentStrategiesService{
		repo:     repo,
		traffic:  traffic,
		workflow: workflow,
		nowFunc:  func() time.Time { return time.Now().UTC() },
	}
}

func (s *DeploymentStrategiesService) SetClock(nowFunc func() time.Time) {
	s.nowFunc = nowFunc
}

func (s *DeploymentStrategiesService) now() time.Time {
	if s.nowFunc == nil {
		return time.Now().UTC()
	}
	return s.nowFunc().UTC()
}

func (s *DeploymentStrategiesService) SetCanaryPolicy(policy contracts.CanaryPolicyConfig) {
	s.workflow.SetPolicy(policy)
}

func (s *DeploymentStrategiesService) CreatePlan(ctx context.Context, plan *contracts.RolloutPlan) error {
	return instrument.Span(ctx, contracts.SpanServicePrefix+"create_plan", func(ctx context.Context) error {
		return s.createPlan(ctx, plan)
	})
}

func (s *DeploymentStrategiesService) createPlan(ctx context.Context, plan *contracts.RolloutPlan) error {
	if err := checkSchema(ctx, "rollout_plan", func() error {
		if err := contracts.ValidateRolloutPlan(*plan); err != nil {
			return errors.NewValidationError(err.Error())
		}
		return nil
	}); err != nil {
		return err
	}
	if err := s.defaultPlanReplicas(ctx, plan); err != nil {
		return err
	}
	if plan.ID == "" {
		plan.ID = fmt.Sprintf("plan-%s", ids.Hex(13))
	}
	if plan.PublicID == "" {
		plan.PublicID = fmt.Sprintf("dplan_%s", ids.Hex(13))
	}
	if plan.Version == 0 {
		plan.Version = 1
	}
	return s.repo.CreatePlan(ctx, *plan)
}

func (s *DeploymentStrategiesService) GetPlan(ctx context.Context, tenantID, planID string) (*contracts.RolloutPlan, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"get_plan", func(ctx context.Context) (*contracts.RolloutPlan, error) {
		return s.repo.GetPlan(ctx, tenantID, planID)
	})
}

type pagedStrategiesRepo interface {
	ListPlansPage(ctx context.Context, tenantID, cursor string, limit int) ([]contracts.RolloutPlan, error)
	ListExecutionsPage(ctx context.Context, tenantID, cursor string, limit int) ([]contracts.RolloutExecution, error)
}

func (s *DeploymentStrategiesService) ListPlans(ctx context.Context, tenantID string) ([]contracts.RolloutPlan, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"list_plans", func(ctx context.Context) ([]contracts.RolloutPlan, error) {
		return s.repo.ListPlans(ctx, tenantID)
	})
}

func (s *DeploymentStrategiesService) ListPlansPage(ctx context.Context, tenantID, cursor string, limit int) ([]contracts.RolloutPlan, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"list_plans_page", func(ctx context.Context) ([]contracts.RolloutPlan, error) {
		if p, ok := s.repo.(pagedStrategiesRepo); ok {
			return p.ListPlansPage(ctx, tenantID, cursor, limit)
		}
		return s.repo.ListPlans(ctx, tenantID)
	})
}

func (s *DeploymentStrategiesService) StartRollout(ctx context.Context, input contracts.StartRolloutInput) (*contracts.RolloutExecution, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"start_rollout", func(ctx context.Context) (*contracts.RolloutExecution, error) {
		return s.startRollout(ctx, input)
	})
}

func (s *DeploymentStrategiesService) startRollout(ctx context.Context, input contracts.StartRolloutInput) (*contracts.RolloutExecution, error) {
	input, err := s.applyDeployRun(ctx, input)
	if err != nil {
		return nil, err
	}
	plan, active, err := s.validateAndCheckActive(ctx, input)
	if err != nil {
		return nil, err
	}
	if active != nil {
		return active, nil
	}
	execution := buildNewExecution(input, plan.ID)
	if err := s.repo.CreateExecution(ctx, execution); err != nil {
		return nil, err
	}
	if s.canary != nil {
		s.launchRollout(ctx, plan, execution, input.Manifest)
		return &execution, nil
	}
	if err := s.progressRollout(ctx, input.TenantID, execution.ID); err != nil {
		rolloutObserver{}.Recovered(ctx, "rollout.progression", err)
	}
	return s.repo.GetExecution(ctx, input.TenantID, execution.ID)
}

func (s *DeploymentStrategiesService) validateAndCheckActive(ctx context.Context, input contracts.StartRolloutInput) (*contracts.RolloutPlan, *contracts.RolloutExecution, error) {
	if err := checkSchema(ctx, "start_rollout_input", func() error {
		if err := contracts.ValidateStartRolloutInput(input); err != nil {
			return errors.NewValidationError(err.Error())
		}
		return nil
	}); err != nil {
		return nil, nil, err
	}
	if err := checkMigration(ctx, input.MigrationMetadata); err != nil {
		return nil, nil, err
	}
	if s.canary == nil {
		if err := s.traffic.CheckMeshHealth(ctx, input.Scope(), input.WorkloadID); err != nil {
			return nil, nil, err
		}
	}
	plan, err := s.repo.GetPlan(ctx, input.TenantID, input.PlanID)
	if err != nil {
		return nil, nil, err
	}
	active, err := s.repo.GetActiveExecutionForWorkload(ctx, input.TenantID, input.WorkloadID)
	if err != nil {
		return nil, nil, err
	}
	if active != nil {
		if active.PlanID == input.PlanID && active.TargetImage == input.TargetImage {
			return plan, active, nil
		}
		return nil, nil, instrument.FromExternal(errors.NewConflictError(fmt.Sprintf("rollout execution %s already active for workload %s", active.ID, input.WorkloadID)))
	}
	return plan, nil, nil
}

func buildNewExecution(input contracts.StartRolloutInput, planID string) contracts.RolloutExecution {
	now := time.Now().UTC()
	return contracts.RolloutExecution{
		ID:            fmt.Sprintf("exec-%s", ids.Hex(13)),
		PublicID:      fmt.Sprintf("dexec_%s", ids.Hex(13)),
		TenantID:      input.TenantID,
		PlanID:        planID,
		DeployRunID:   input.DeployRunID,
		WorkloadID:    input.WorkloadID,
		TargetImage:   input.TargetImage,
		Status:        contracts.RolloutStatusInitializing,
		AppID:         input.AppID,
		Environment:   input.Environment,
		Namespace:     input.Namespace,
		ClusterID:     input.ClusterID,
		CorrelationID: input.CorrelationID,
		Version:       1,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
}

func (s *DeploymentStrategiesService) AdvanceRolloutStep(ctx context.Context, tenantID, executionID string) error {
	return instrument.Span(ctx, contracts.SpanServicePrefix+"advance_rollout_step", func(ctx context.Context) error {
		return s.progressRollout(ctx, tenantID, executionID)
	})
}

func (s *DeploymentStrategiesService) progressRollout(ctx context.Context, tenantID, executionID string) error {
	return instrument.SpanWithDepth(ctx, contracts.SpanWorkflowProgression, instrument.D2, func(ctx context.Context) error {
		return s.workflow.ExecuteStepProgression(ctx, tenantID, executionID, s.now())
	})
}

func (s *DeploymentStrategiesService) AbortRollout(ctx context.Context, input contracts.AbortRolloutInput) error {
	return instrument.Span(ctx, contracts.SpanServicePrefix+"abort_rollout", func(ctx context.Context) error {
		return s.abortRollout(ctx, input)
	})
}

func (s *DeploymentStrategiesService) abortRollout(ctx context.Context, input contracts.AbortRolloutInput) error {
	exec, err := s.repo.GetExecution(ctx, input.TenantID, input.ExecutionID)
	if err != nil {
		return err
	}
	if err := checkTransition(ctx, exec.Status, contracts.RolloutStatusAborting); err != nil {
		return err
	}
	if err := s.traffic.SetTrafficWeight(ctx, exec.Scope(), exec.WorkloadID, 0); err != nil {
		return err
	}
	return s.repo.UpdateExecutionStatus(ctx, contracts.ExecutionStatusUpdate{
		TenantID:        input.TenantID,
		ExecutionID:     exec.ID,
		Status:          contracts.RolloutStatusAborted,
		StepIndex:       exec.CurrentStepIndex,
		WeightPct:       0,
		ErrorMsg:        input.Reason,
		ExpectedVersion: exec.Version,
	})
}

func (s *DeploymentStrategiesService) ListExecutions(ctx context.Context, tenantID string) ([]contracts.RolloutExecution, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"list_executions", func(ctx context.Context) ([]contracts.RolloutExecution, error) {
		return s.repo.ListExecutions(ctx, tenantID)
	})
}

func (s *DeploymentStrategiesService) ListExecutionsPage(ctx context.Context, tenantID, cursor string, limit int) ([]contracts.RolloutExecution, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"list_executions_page", func(ctx context.Context) ([]contracts.RolloutExecution, error) {
		if p, ok := s.repo.(pagedStrategiesRepo); ok {
			return p.ListExecutionsPage(ctx, tenantID, cursor, limit)
		}
		return s.repo.ListExecutions(ctx, tenantID)
	})
}

func (s *DeploymentStrategiesService) GetExecution(ctx context.Context, tenantID, executionID string) (*contracts.RolloutExecution, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"get_execution", func(ctx context.Context) (*contracts.RolloutExecution, error) {
		return s.repo.GetExecution(ctx, tenantID, executionID)
	})
}

func checkMigration(ctx context.Context, metadata string) error {
	spec := instrument.RoleSpanSpec{Feature: contracts.FeatureName, Role: contracts.RoleRules, Op: contracts.OpExpandContractMigration, MinDepth: instrument.D2}
	return instrument.WrapRole(ctx, spec, func(ctx context.Context) error {
		if err := rules.ValidateExpandContractMigration(metadata); err != nil {
			return instrument.FromExternal(errors.NewValidationError(err.Error()))
		}
		return nil
	})
}

func checkTransition(ctx context.Context, from, to contracts.RolloutStatus) error {
	spec := instrument.RoleSpanSpec{Feature: contracts.FeatureName, Role: contracts.RoleMachine, Op: contracts.OpMachineTransition, MinDepth: instrument.D2}
	return instrument.WrapRole(ctx, spec, func(ctx context.Context) error {
		instrument.AddEvent(ctx, "state.transition",
			attribute.String("from", string(from)), attribute.String("to", string(to)))
		return instrument.FromExternal(machines.ValidateTransition(from, to))
	})
}

func checkSchema(ctx context.Context, op string, fn func() error) error {
	spec := instrument.RoleSpanSpec{Feature: contracts.FeatureName, Role: contracts.RoleSchema, Op: op, MinDepth: instrument.D2}
	return instrument.WrapRole(ctx, spec, func(ctx context.Context) error {
		err := instrument.FromExternal(fn())
		instrument.AddEvent(ctx, "validation.result", attribute.Bool("valid", err == nil))
		return err
	})
}
