/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR SERVICE (V.3 role 07)

 1. Role:
    - Coordinates single-command deployment runs: normalizes input, invokes pre-deploy
      gate runner, provisions & rolls out via live Kubernetes, and runs Day-2 hooks.
 2. Invariants:
    - Zero raw goroutines in service layer (G-11); zero inline comments below header.
*/
package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/domain/machines"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/domain/rules"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

type DeploymentOrchestratorService struct {
	repo      ports.OrchestratorRepositoryPort
	gates     ports.GateRunnerPort
	ecosystem ports.EcosystemGovernancePort
	rollout   ports.RolloutExecutorPort
}

func NewDeploymentOrchestratorService(
	repo ports.OrchestratorRepositoryPort,
	gates ports.GateRunnerPort,
	ecosystem ports.EcosystemGovernancePort,
	rollout ports.RolloutExecutorPort,
) *DeploymentOrchestratorService {
	return &DeploymentOrchestratorService{
		repo:      repo,
		gates:     gates,
		ecosystem: ecosystem,
		rollout:   rollout,
	}
}

func (s *DeploymentOrchestratorService) StartDeployment(ctx context.Context, rawReq contracts.DeployRequest) (contracts.DeploymentRun, error) {
	return instrument.SpanResult(ctx, "deployment-orchestrator.start_deployment", func(ctx context.Context) (contracts.DeploymentRun, error) {
		req, err := rules.NormalizeAndValidate(rawReq)
		if err != nil {
			return contracts.DeploymentRun{}, err
		}

		now := time.Now().UTC()
		run := contracts.DeploymentRun{
			ID:              generateRunID(),
			TenantID:        req.TenantID,
			ServiceName:     req.ServiceName,
			Namespace:       req.Namespace,
			Environment:     req.Environment,
			ImageRepository: req.ImageRepository,
			ImageDigest:     req.ImageDigest,
			Port:            req.Port,
			Replicas:        req.Replicas,
			Strategy:        req.Strategy,
			Status:          contracts.RunStatusPending,
			Stages:          make([]contracts.StageResult, 0, 14),
			CreatedAt:       now,
			UpdatedAt:       now,
		}

		instrument.SetAttrs(ctx,
			attribute.String("tenant.id", run.TenantID),
			attribute.String("service.name", run.ServiceName),
			attribute.String("deployment.run_id", run.ID),
		)

		if err := s.repo.SaveRun(ctx, run); err != nil {
			return contracts.DeploymentRun{}, err
		}

		if err := machines.Transition(&run, contracts.RunStatusCheckingGates); err != nil {
			return contracts.DeploymentRun{}, err
		}

		gateStages, blockedReason, gateErr := s.gates.RunPreDeployGates(ctx, run.ID, req)
		run.Stages = append(run.Stages, gateStages...)
		if gateErr != nil {
			_ = machines.Transition(&run, contracts.RunStatusFailed)
			run.FailureReason = gateErr.Error()
			run.UpdatedAt = time.Now().UTC()
			_ = s.repo.UpdateRun(ctx, run)
			return run, gateErr
		}
		if blockedReason != "" {
			_ = machines.Transition(&run, contracts.RunStatusBlocked)
			run.FailureReason = blockedReason
			run.UpdatedAt = time.Now().UTC()
			_ = s.repo.UpdateRun(ctx, run)
			return run, sharedErrors.NewForbiddenError(blockedReason)
		}

		if err := machines.Transition(&run, contracts.RunStatusProvisioning); err != nil {
			return run, err
		}
		if err := machines.Transition(&run, contracts.RunStatusDeploying); err != nil {
			return run, err
		}

		rolloutStart := time.Now()
		endpointURL, deployErr := s.rollout.ProvisionAndDeploy(ctx, req)
		rolloutDuration := time.Since(rolloutStart).Milliseconds()
		if deployErr != nil {
			run.Stages = append(run.Stages, contracts.StageResult{
				Stage:      "provision-and-rollout",
				Status:     contracts.StageStatusFailed,
				Message:    deployErr.Error(),
				DurationMs: rolloutDuration,
			})
			_ = machines.Transition(&run, contracts.RunStatusFailed)
			run.FailureReason = deployErr.Error()
			run.UpdatedAt = time.Now().UTC()
			_ = s.repo.UpdateRun(ctx, run)
			return run, deployErr
		}

		run.Stages = append(run.Stages, contracts.StageResult{
			Stage:      "provision-and-rollout",
			Status:     contracts.StageStatusPassed,
			Message:    "kubernetes namespace, deployment, and service reconciled",
			DurationMs: rolloutDuration,
		})

		if s.ecosystem != nil {
			postStages, _ := s.ecosystem.RunPostDeployChecks(ctx, run.ID, req)
			run.Stages = append(run.Stages, postStages...)
		}

		_ = machines.Transition(&run, contracts.RunStatusReady)
		run.EndpointURL = endpointURL
		run.UpdatedAt = time.Now().UTC()
		if err := s.repo.UpdateRun(ctx, run); err != nil {
			return run, err
		}
		return run, nil
	})
}

func (s *DeploymentOrchestratorService) GetRun(ctx context.Context, tenantID string, runID string) (*contracts.DeploymentRun, error) {
	if tenantID == "" {
		tenantID = "default"
	}
	run, err := s.repo.GetRunByID(ctx, tenantID, runID)
	if err != nil {
		return nil, err
	}
	if run == nil {
		return nil, sharedErrors.NewNotFoundError("deployment run not found")
	}
	return run, nil
}

func (s *DeploymentOrchestratorService) ListRuns(ctx context.Context, tenantID string) ([]contracts.DeploymentRun, error) {
	if tenantID == "" {
		tenantID = "default"
	}
	return s.repo.ListRuns(ctx, tenantID)
}

func generateRunID() string {
	var buf [13]byte
	_, _ = rand.Read(buf[:])
	return "drun_" + hex.EncodeToString(buf[:])
}
