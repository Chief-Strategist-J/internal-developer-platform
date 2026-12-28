/*
ALGORITHM & ARCHITECTURE BLUEPRINT: APPLICATION DEPLOYMENT APPROVAL SERVICE (V.3 role 07)

 1. Role:
    - Lists deployments awaiting approval and approves or rejects one at the version the approver saw.
 2. Invariants:
    - A Docker target is started only after the approval is committed; zero inline comments below this header.
*/
package service

import (
	"context"
	"errors"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/domain/rules"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability/instrument"
)

func (s *DeploymentOrchestratorService) ListAwaitingApproval(ctx context.Context, tenantID, lastID string, limit int) ([]contracts.ApplicationDeployment, error) {
	return instrument.SpanResult(ctx, "deployment-orchestrator.list_awaiting_approval.service", func(ctx context.Context) ([]contracts.ApplicationDeployment, error) {
		if err := s.requireAppRepo(); err != nil {
			return nil, err
		}
		return s.appRepo.ListAwaitingApproval(ctx, tenantID, lastID, limit)
	})
}

func (s *DeploymentOrchestratorService) GetAppDeployment(ctx context.Context, tenantID, depID string) (contracts.ApplicationDeployment, error) {
	return instrument.SpanResult(ctx, "deployment-orchestrator.get_app_deployment.service", func(ctx context.Context) (contracts.ApplicationDeployment, error) {
		if err := s.requireAppRepo(); err != nil {
			return contracts.ApplicationDeployment{}, err
		}
		return s.appRepo.GetAppDeploymentByID(ctx, tenantID, depID)
	})
}

func (s *DeploymentOrchestratorService) DecideAppDeployment(ctx context.Context, dep contracts.ApplicationDeployment, decision contracts.ApprovalDecision) (contracts.ApplicationDeployment, error) {
	return instrument.SpanResult(ctx, "deployment-orchestrator.decide_app_deployment.service", func(ctx context.Context) (contracts.ApplicationDeployment, error) {
		next, err := rules.DecideAppDeployment(dep, decision)
		if err != nil {
			return dep, err
		}
		if err := s.appRepo.DecideAppDeployment(ctx, next, decision.ActorID, approvalEvent(next, decision.ActorID)); err != nil {
			return dep, err
		}
		next.Version++
		return next, s.startApproved(ctx, next)
	})
}

func approvalEvent(dep contracts.ApplicationDeployment, actorID string) ports.OutboxEvent {
	eventType := contracts.EventAppDeploymentApproved
	if dep.Status == contracts.DeploymentRejected {
		eventType = contracts.EventAppDeploymentRejected
	}
	return ports.OutboxEvent{ID: newAppHexID("evt"), AggregateID: dep.ID, EventType: eventType, Payload: map[string]any{"deploymentId": dep.ID, "appId": dep.AppID, "environment": dep.Environment, "actorId": actorID}}
}

func (s *DeploymentOrchestratorService) startApproved(ctx context.Context, dep contracts.ApplicationDeployment) error {
	if dep.Status != contracts.DeploymentPending || dep.Target.Type != "DOCKER" || s.dockerRuntime == nil {
		return nil
	}
	err := s.dockerRuntime.DeployAppToDocker(ctx, dep.TenantID, dep)
	if err == nil {
		return nil
	}
	return errors.Join(err, s.failDeployment(ctx, dep, rules.DeploymentFailureFor(contracts.FailureContainerStart, contracts.PhaseValidate, err.Error())))
}
