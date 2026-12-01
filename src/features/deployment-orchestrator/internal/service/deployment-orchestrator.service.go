/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR SERVICE (V.3 role 07)

 1. Role:
    - Coordinates single-command deployment runs: normalizes input, runs parallel security
      and policy gates, provisions & rolls out workloads, and records async Day-2 stages.
 2. Invariants:
    - Parallel gate execution with fail-closed semantics; zero inline comments below header.
*/
package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"sync"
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
	repo     ports.OrchestratorRepositoryPort
	security ports.SecurityGatePort
	policy   ports.PolicyGatePort
	rollout  ports.RolloutExecutorPort
}

func NewDeploymentOrchestratorService(
	repo ports.OrchestratorRepositoryPort,
	security ports.SecurityGatePort,
	policy ports.PolicyGatePort,
	rollout ports.RolloutExecutorPort,
) *DeploymentOrchestratorService {
	return &DeploymentOrchestratorService{
		repo:     repo,
		security: security,
		policy:   policy,
		rollout:  rollout,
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
			Stages:          make([]contracts.StageResult, 0, 5),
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

		gateStages, blockedReason, gateErr := s.runParallelGates(ctx, req)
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

		run.Stages = append(run.Stages,
			contracts.StageResult{
				Stage:      "provision-and-rollout",
				Status:     contracts.StageStatusPassed,
				Message:    "workload provisioned and health check passed",
				DurationMs: rolloutDuration,
			},
			contracts.StageResult{
				Stage:      "day2-async-governance",
				Status:     contracts.StageStatusQueued,
				Message:    "autoscaling, cost-allocation, and disaster-recovery baselines queued",
				DurationMs: 0,
			},
		)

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

func (s *DeploymentOrchestratorService) runParallelGates(ctx context.Context, req contracts.DeployRequest) ([]contracts.StageResult, string, error) {
	var wg sync.WaitGroup
	var secAllowed, polAllowed bool
	var secReason, polReason string
	var secErr, polErr error
	var secDur, polDur int64

	wg.Add(2)
	go func() {
		defer wg.Done()
		start := time.Now()
		secAllowed, secReason, secErr = s.security.CheckImageAdmission(ctx, req)
		secDur = time.Since(start).Milliseconds()
	}()
	go func() {
		defer wg.Done()
		start := time.Now()
		polAllowed, polReason, polErr = s.policy.CheckPolicyAdmission(ctx, req)
		polDur = time.Since(start).Milliseconds()
	}()
	wg.Wait()

	stages := make([]contracts.StageResult, 0, 2)
	if secErr != nil {
		stages = append(stages, contracts.StageResult{Stage: "image-security", Status: contracts.StageStatusFailed, Message: secErr.Error(), DurationMs: secDur})
	} else if !secAllowed {
		stages = append(stages, contracts.StageResult{Stage: "image-security", Status: contracts.StageStatusBlocked, Message: secReason, DurationMs: secDur})
	} else {
		stages = append(stages, contracts.StageResult{Stage: "image-security", Status: contracts.StageStatusPassed, Message: "image digest admitted", DurationMs: secDur})
	}

	if polErr != nil {
		stages = append(stages, contracts.StageResult{Stage: "policy-as-code", Status: contracts.StageStatusFailed, Message: polErr.Error(), DurationMs: polDur})
	} else if !polAllowed {
		stages = append(stages, contracts.StageResult{Stage: "policy-as-code", Status: contracts.StageStatusBlocked, Message: polReason, DurationMs: polDur})
	} else {
		stages = append(stages, contracts.StageResult{Stage: "policy-as-code", Status: contracts.StageStatusPassed, Message: "policy admission passed", DurationMs: polDur})
	}

	if secErr != nil {
		return stages, "", secErr
	}
	if polErr != nil {
		return stages, "", polErr
	}
	if !secAllowed {
		return stages, secReason, nil
	}
	if !polAllowed {
		return stages, polReason, nil
	}
	return stages, "", nil
}

func generateRunID() string {
	var buf [13]byte
	_, _ = rand.Read(buf[:])
	return "drun_" + hex.EncodeToString(buf[:])
}
