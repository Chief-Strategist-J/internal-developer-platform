/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR APP EXECUTION SERVICE (V.3 role 07)

 1. Role:
    - Leases each unfinished Kubernetes application deployment and advances it one step:
    PENDING (gates, apply), HEALTH_CHECKING (observe), then SUCCEEDED, FAILED or CANCELLED.
 2. Invariants:
    - Transient errors are retried until the process deadline; only rule rejections are final at once.
    - Zero goroutines; zero inline comments below this header.
*/
package service

import (
	"context"
	"errors"
	"net/http"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/domain/rules"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

const deadlineMessage = "the deployment did not finish within the platform process deadline"

func (s *DeploymentOrchestratorService) WithAppExecution(repo ports.AppExecutionRepositoryPort, workloads ports.AppWorkloadPort, limits contracts.AppExecutionLimits) *DeploymentOrchestratorService {
	s.execRepo, s.workloads, s.execLimits = repo, workloads, limits
	return s
}

func (s *DeploymentOrchestratorService) AdvanceAppDeployments(ctx context.Context) (int, error) {
	return instrument.SpanResult(ctx, "deployment-orchestrator.advance_app_deployments.service", func(ctx context.Context) (int, error) {
		items, err := s.execRepo.ListExecutableAppDeployments(ctx, s.execLimits.DeadlineSeconds, s.execLimits.BatchSize)
		if err != nil {
			return 0, err
		}
		var failed []error
		for _, item := range items {
			failed = append(failed, s.advanceAppDeployment(ctx, item))
		}
		return len(items), errors.Join(failed...)
	})
}

func (s *DeploymentOrchestratorService) advanceAppDeployment(ctx context.Context, item ports.ExecutableDeployment) error {
	claimed, err := s.execRepo.ClaimAppDeployment(ctx, item.TenantID, item.ID, s.execLimits.LeaseSeconds)
	if err != nil || !claimed {
		return err
	}
	dep, err := s.appRepo.GetAppDeploymentByID(ctx, item.TenantID, item.ID)
	if err != nil {
		return err
	}
	if item.Superseded {
		return s.finishDeployment(ctx, dep, contracts.DeploymentCancelled, rules.DeploymentFailureFor(contracts.FailureCancelled, contracts.PhaseValidate, "a newer deployment of this environment replaced this one"))
	}
	if item.Expired && dep.Status == contracts.DeploymentPending {
		return s.failDeployment(ctx, dep, rules.DeploymentFailureFor(contracts.FailureTimeout, contracts.PhaseValidate, deadlineMessage))
	}
	err = s.stepAppDeployment(ctx, &dep)
	if item.Expired && dep.Status == contracts.DeploymentHealthChecking {
		return errors.Join(err, s.failDeployment(ctx, dep, rules.DeploymentFailureFor(contracts.FailureTimeout, contracts.PhaseHealthCheck, timeoutMessage(dep.Failure))))
	}
	return err
}

func timeoutMessage(last *contracts.DeploymentFailure) string {
	if last == nil || last.Message == "" {
		return deadlineMessage
	}
	return deadlineMessage + ": " + last.Message
}

func (s *DeploymentOrchestratorService) stepAppDeployment(ctx context.Context, dep *contracts.ApplicationDeployment) error {
	name, found, err := s.appRepo.ResolveAppName(ctx, dep.TenantID, dep.AppID)
	if err != nil {
		return err
	}
	if !found {
		return s.settle(ctx, dep, rules.DeploymentFailureFor(contracts.FailureUnknown, contracts.PhaseValidate, "the application no longer exists"))
	}
	req, err := rules.AppDeployRequest(*dep, name, s.appPolicy())
	if err != nil {
		return s.settleRejection(ctx, dep, err)
	}
	if dep.Status == contracts.DeploymentPending {
		return s.applyAppDeployment(ctx, dep, req)
	}
	return s.observeAppDeployment(ctx, dep, req)
}

func (s *DeploymentOrchestratorService) appPolicy() rules.BuildPolicy {
	return rules.BuildPolicy{TagAllowed: s.allowImageTags, ProtectedNamespaces: s.appCfg.ProtectedNamespaces}
}

func (s *DeploymentOrchestratorService) applyAppDeployment(ctx context.Context, dep *contracts.ApplicationDeployment, req contracts.DeployRequest) error {
	_, applied, err := s.workloads.LookupWorkload(ctx, req)
	if err != nil {
		return err
	}
	if !applied {
		_, blocked, gateErr := s.gates.RunPreDeployGates(ctx, dep.ID, req)
		if gateErr != nil {
			return s.settleRejection(ctx, dep, gateErr)
		}
		if blocked != "" {
			return s.settle(ctx, dep, rules.DeploymentFailureFor(contracts.FailurePolicyRejected, contracts.PhaseValidate, blocked))
		}
		if err := s.workloads.ApplyAppWorkload(ctx, req); err != nil {
			return s.settleRejection(ctx, dep, err)
		}
	}
	dep.Status = contracts.DeploymentHealthChecking
	dep.Phases = []contracts.DeploymentPhase{{Name: contracts.PhaseValidate, Status: contracts.PhaseSucceeded}, {Name: contracts.PhaseStart, Status: contracts.PhaseSucceeded}, {Name: contracts.PhaseHealthCheck, Status: contracts.PhaseRunning}}
	return s.execRepo.SaveAppDeploymentProgress(ctx, *dep, ports.OutboxEvent{})
}

func (s *DeploymentOrchestratorService) observeAppDeployment(ctx context.Context, dep *contracts.ApplicationDeployment, req contracts.DeployRequest) error {
	done, failure, err := s.workloads.ObserveRollout(ctx, req)
	if err != nil {
		return err
	}
	if !done {
		dep.Failure = &contracts.DeploymentFailure{Message: failure}
		return nil
	}
	if failure != "" {
		return s.settle(ctx, dep, rules.ClassifyRolloutFailure(failure))
	}
	dep.Status = contracts.DeploymentSucceeded
	if err := s.publishNetwork(ctx, dep, req); err != nil {
		return err
	}
	return s.finishDeployment(ctx, *dep, contracts.DeploymentSucceeded, contracts.DeploymentFailure{Phase: contracts.PhaseHealthCheck})
}

func (s *DeploymentOrchestratorService) settleRejection(ctx context.Context, dep *contracts.ApplicationDeployment, cause error) error {
	appErr, ok := sharedErrors.AsApplicationError(cause)
	if !ok || (appErr.StatusCode != http.StatusBadRequest && appErr.StatusCode != http.StatusForbidden && appErr.StatusCode != http.StatusUnprocessableEntity) {
		return cause
	}
	return s.settle(ctx, dep, rules.DeploymentFailureFor(contracts.FailurePolicyRejected, contracts.PhaseValidate, appErr.Message))
}

func (s *DeploymentOrchestratorService) settle(ctx context.Context, dep *contracts.ApplicationDeployment, failure contracts.DeploymentFailure) error {
	err := s.failDeployment(ctx, *dep, failure)
	dep.Status = contracts.DeploymentFailed
	return err
}

func (s *DeploymentOrchestratorService) failDeployment(ctx context.Context, dep contracts.ApplicationDeployment, failure contracts.DeploymentFailure) error {
	return s.finishDeployment(ctx, dep, contracts.DeploymentFailed, failure)
}

func (s *DeploymentOrchestratorService) finishDeployment(ctx context.Context, dep contracts.ApplicationDeployment, status string, failure contracts.DeploymentFailure) error {
	dep.Status = status
	last := contracts.DeploymentPhase{Name: failure.Phase, Status: contracts.PhaseSucceeded, Message: failure.Message}
	eventType := contracts.EventAppDeploymentSucceeded
	if status != contracts.DeploymentSucceeded {
		last.Status, dep.Failure = contracts.PhaseFailed, &failure
		eventType = contracts.EventAppDeploymentFailed
	}
	if status == contracts.DeploymentCancelled {
		eventType = contracts.EventAppDeploymentCancelled
	}
	dep.Phases = append(finishedPhases(dep.Phases, failure.Phase), last)
	evt := ports.OutboxEvent{ID: newAppHexID("evt"), AggregateID: dep.ID, EventType: eventType, Payload: map[string]any{"deploymentId": dep.ID, "appId": dep.AppID, "status": status}}
	return s.execRepo.SaveAppDeploymentProgress(ctx, dep, evt)
}

func finishedPhases(phases []contracts.DeploymentPhase, current string) []contracts.DeploymentPhase {
	out := make([]contracts.DeploymentPhase, 0, len(phases)+1)
	for _, p := range phases {
		if p.Name == contracts.PhaseNetwork || (p.Name != current && p.Status == contracts.PhaseSucceeded) {
			out = append(out, p)
		}
	}
	return out
}
