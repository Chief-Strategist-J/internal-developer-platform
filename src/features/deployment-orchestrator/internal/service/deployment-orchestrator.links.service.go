/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR LINKS SERVICE (V.3 role 07)

 1. Role:
    - Resolves strategy_id through the strategy plan bridge, serves run lookups for the strategies and
    rollback bridges, and performs the real rollback to the previous READY run of the same service and environment.
 2. Invariants:
    - Rollback is idempotent per source run; zero inline comments below this header.
*/
package service

import (
	"context"
	"strings"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/infrastructure/ports"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func (s *DeploymentOrchestratorService) WithStrategyPlans(plans ports.StrategyPlanPort) *DeploymentOrchestratorService {
	s.plans = plans
	return s
}

func (s *DeploymentOrchestratorService) resolveStrategy(ctx context.Context, req contracts.DeployRequest) (contracts.DeployRequest, error) {
	id := req.StrategyID
	if strings.TrimSpace(id) == "" {
		req.StrategyID = ""
		return req, nil
	}
	if err := contracts.ValidateStrategyID(id); err != nil {
		return req, err
	}
	if s.plans == nil {
		return req, sharedErrors.NewDownstreamUnavailableError(contracts.MsgStrategyBridgeDown)
	}
	plan, found, err := s.plans.GetPlan(ctx, strings.TrimSpace(req.TenantID), id)
	if err != nil {
		return req, err
	}
	if !found {
		return req, sharedErrors.NewRuleViolationError(contracts.RuleStrategyLink, contracts.MsgStrategyNotFound)
	}
	return applyPlanToRequest(req, plan)
}

func applyPlanToRequest(req contracts.DeployRequest, plan contracts.StrategyPlanRef) (contracts.DeployRequest, error) {
	kind := plan.Strategy
	if kind == "" {
		kind = contracts.StrategyFromPlanType(plan.StrategyType)
	}
	if req.Replicas == 0 {
		req.Replicas = plan.Replicas
	}
	if typed := strings.ToLower(strings.TrimSpace(req.Strategy)); typed != "" && typed != kind {
		return req, sharedErrors.NewRuleViolationError(contracts.RuleStrategyLink, contracts.MsgStrategyMismatch)
	}
	req.Strategy = kind
	return req, nil
}

func (s *DeploymentOrchestratorService) PreviousReadyRun(ctx context.Context, tenantID, runID string) (*contracts.DeploymentRun, error) {
	if strings.TrimSpace(tenantID) == "" || !contracts.ValidRunID(runID) {
		return nil, nil
	}
	return s.repo.GetPreviousReadyRun(ctx, tenantID, runID)
}

func (s *DeploymentOrchestratorService) LookupRun(ctx context.Context, tenantID, runID string) (*contracts.DeploymentRun, error) {
	if strings.TrimSpace(tenantID) == "" || !contracts.ValidRunID(runID) {
		return nil, nil
	}
	return s.repo.GetRunByID(ctx, tenantID, runID)
}

func (s *DeploymentOrchestratorService) RollbackDeployment(ctx context.Context, tenantID, runID, actor string, in contracts.RollbackDeploymentRequest) (contracts.DeploymentRun, bool, error) {
	reason, err := contracts.ValidateRollbackReason(in.Reason)
	if err != nil {
		return contracts.DeploymentRun{}, false, err
	}
	current, err := s.GetRun(ctx, tenantID, runID)
	if err != nil {
		return contracts.DeploymentRun{}, false, err
	}
	if existing, exErr := s.repo.GetRollbackRunFor(ctx, tenantID, current.ID); exErr != nil || existing != nil {
		return derefRun(existing), false, exErr
	}
	prev, err := s.repo.GetPreviousReadyRun(ctx, tenantID, current.ID)
	if err != nil {
		return contracts.DeploymentRun{}, false, err
	}
	if prev == nil {
		return contracts.DeploymentRun{}, false, sharedErrors.NewRuleViolationError(contracts.RuleRollbackNoTarget, contracts.MsgRollbackNoTarget)
	}
	req := contracts.RollbackRequestFrom(*prev, current.ID, reason)
	req.TriggeredBy = actor
	run, startErr := s.StartDeployment(ctx, req)
	return run, true, startErr
}

func derefRun(run *contracts.DeploymentRun) contracts.DeploymentRun {
	if run == nil {
		return contracts.DeploymentRun{}
	}
	return *run
}
