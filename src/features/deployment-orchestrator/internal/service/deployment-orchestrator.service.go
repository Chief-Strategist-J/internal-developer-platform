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
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/domain/rules"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel"
	"internal-developer-platform/src/shared/kernel/orchestration"
)

type ProcessExecutor interface {
	ExecuteAndAwait(ctx context.Context, req orchestration.StartProcessRequest, out any) (orchestration.InstanceRef, error)
}

type DeploymentOrchestratorService struct {
	repo            ports.OrchestratorRepositoryPort
	gates           ports.GateRunnerPort
	ecosystem       ports.EcosystemGovernancePort
	images          ports.ImageStorePort
	operationAudit  ports.OperationAuditPort
	rollout         ports.RolloutExecutorPort
	inventory       ports.WorkloadInventoryPort
	engine          ProcessExecutor
	hasIdentityGate bool
	hasPostDeploy   bool
	finalizeTimeout time.Duration
	recoveryWindow  time.Duration
	recoveryBatch   int
	activityPolicy  *contracts.WorkflowActivityPolicy
	build           buildDeps
	plans           ports.StrategyPlanPort
	appRepo         ports.AppCatalogRepositoryPort
	dockerRuntime   ports.DockerRuntimePort
	appSource       ports.AppSourceControlPort
	regLookup       ports.RegistryLookupPort
	appAudit        ports.AppAuditPort
	appCfg          config.DeploymentOrchestratorConfig
	allowImageTags  bool
	ownClusters     []string
	execRepo        ports.AppExecutionRepositoryPort
	network         ports.AppNetworkPort
	workloads       ports.AppWorkloadPort
	execLimits      contracts.AppExecutionLimits
	exposure        contracts.ExposureSettings
	autoscaler      ports.AutoscalerPort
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

func (s *DeploymentOrchestratorService) WithProcessEngine(engine ProcessExecutor, hasIdentityGate, hasPostDeploy bool) *DeploymentOrchestratorService {
	s.engine = engine
	s.hasIdentityGate = hasIdentityGate
	s.hasPostDeploy = hasPostDeploy
	return s
}

func (s *DeploymentOrchestratorService) WithActivityPolicy(policy contracts.WorkflowActivityPolicy) *DeploymentOrchestratorService {
	p := policy
	s.activityPolicy = &p
	return s
}

func (s *DeploymentOrchestratorService) WithInventory(inventory ports.WorkloadInventoryPort) *DeploymentOrchestratorService {
	s.inventory = inventory
	return s
}

func (s *DeploymentOrchestratorService) ListWorkloads(ctx context.Context, tenantID string) (contracts.WorkloadInventory, error) {
	return instrument.SpanResult(ctx, "deployment-orchestrator.list_workloads.service", func(ctx context.Context) (contracts.WorkloadInventory, error) {
		if s.inventory == nil && s.dockerRuntime == nil {
			return contracts.WorkloadInventory{}, sharedErrors.NewDownstreamUnavailableError("workload inventory is disabled")
		}
		var out contracts.WorkloadInventory
		if s.inventory != nil {
			k8sInv, err := s.inventory.ListWorkloads(ctx, tenantID)
			if err != nil && s.dockerRuntime == nil {
				return contracts.WorkloadInventory{}, err
			}
			recovered(ctx, "cluster_inventory_omitted", err)
			out = k8sInv
		}
		if s.dockerRuntime != nil {
			out.Workloads = appendDockerWorkloads(ctx, s.dockerRuntime, tenantID, out.Workloads)
		}
		if out.ScannedAt.IsZero() {
			out.ScannedAt = time.Now().UTC()
		}
		return out, nil
	})
}

func appendDockerWorkloads(ctx context.Context, dr ports.DockerRuntimePort, tenantID string, base []contracts.Workload) []contracts.Workload {
	items, err := dr.ListAllDockerWorkloads(ctx, tenantID)
	if err != nil {
		recovered(ctx, "docker_inventory_omitted", err)
		return base
	}
	for _, c := range items {
		ready := int32(0)
		if strings.EqualFold(c.State, "running") {
			ready = 1
		}
		base = append(base, contracts.Workload{
			Namespace: "docker/" + c.HostID, Name: c.Name, Image: c.Image, Desired: 1, Ready: ready, Managed: c.AppID != "" || c.ComposeProjID != "",
		})
	}
	return base
}

func (s *DeploymentOrchestratorService) invalidateInventory(ctx context.Context, tenantID string) {
	if saved, ok := s.inventory.(interface{ Invalidate(context.Context, string) }); ok {
		saved.Invalidate(ctx, tenantID)
	}
}

func (s *DeploymentOrchestratorService) WithFinalizeTimeout(d time.Duration) *DeploymentOrchestratorService {
	s.finalizeTimeout = d
	return s
}

func (s *DeploymentOrchestratorService) persistTerminalRun(ctx context.Context, run contracts.DeploymentRun) error {
	fctx, cancel := s.finalizeCtx(ctx)
	defer cancel()
	return s.repo.UpdateRun(fctx, run)
}

func (s *DeploymentOrchestratorService) finalizeCtx(ctx context.Context) (context.Context, context.CancelFunc) {
	detached := context.WithoutCancel(ctx)
	if s.finalizeTimeout <= 0 {
		return detached, func() {}
	}
	return context.WithTimeout(detached, s.finalizeTimeout)
}

func newInitialRun(req contracts.DeployRequest) contracts.DeploymentRun {
	now := time.Now().UTC()
	return contracts.DeploymentRun{
		ID: generateRunID(), TenantID: req.TenantID, ServiceName: req.ServiceName,
		Namespace: req.Namespace, Environment: req.Environment,
		ImageRepository: req.ImageRepository, ImageDigest: req.ImageDigest,
		Port: req.Port, Replicas: req.Replicas, Strategy: req.Strategy,
		DockerfilePath: req.DockerfilePath, BuildMode: req.BuildMode,
		RepositoryID: req.RepositoryID, RepositoryOwner: req.RepositoryOwner, RepositoryName: req.RepositoryName,
		Ref: req.Ref, CommitSHA: req.CommitSHA, ContextDir: req.ContextDir, RepositoryURL: req.RepositoryURL,
		CommitMessage: req.CommitMessage, CommitAuthor: req.CommitAuthor, BuildDurationMs: req.BuildDurationMs,
		StrategyID: req.StrategyID, RolledBackFromRunID: req.RolledBackFromRunID, RollbackReason: req.RollbackReason,
		TriggeredBy: req.TriggeredBy, ComposeFile: req.ComposeFile, ComposeService: req.ComposeService, BuildTarget: req.BuildTarget,
		Status: contracts.RunStatusPending, Stages: make([]contracts.StageResult, 0, 14),
		CreatedAt: now, UpdatedAt: now,
	}
}

func (s *DeploymentOrchestratorService) failRun(ctx context.Context, run *contracts.DeploymentRun, status contracts.RunStatus, reason string, err error) (contracts.DeploymentRun, error) {
	if transErr := transition(ctx, run, status); transErr != nil {
		return *run, fmt.Errorf("%w (transition failed: %v)", err, transErr)
	}
	run.FailureReason = reason
	run.UpdatedAt = time.Now().UTC()
	if saveErr := s.persistTerminalRun(ctx, *run); saveErr != nil {
		return *run, fmt.Errorf("%w (persist failed: %v)", err, saveErr)
	}
	return *run, err
}

func (s *DeploymentOrchestratorService) WithImageTags(allowed bool) *DeploymentOrchestratorService {
	s.allowImageTags = allowed
	return s
}

func (s *DeploymentOrchestratorService) WithOwnClusters(ids []string) *DeploymentOrchestratorService {
	s.ownClusters = ids
	return s
}

func (s *DeploymentOrchestratorService) requireOwnCluster(clusterID, pointer string) error {
	if clusterID == "" || slices.Contains(s.ownClusters, clusterID) {
		return nil
	}
	return sharedErrors.NewValidationError(contracts.MsgClusterNotOwn, sharedErrors.ProblemFieldError{Pointer: pointer, Detail: contracts.MsgClusterNotOwn, Rule: contracts.RuleForeignCluster})
}

func (s *DeploymentOrchestratorService) StartDeployment(ctx context.Context, rawReq contracts.DeployRequest) (contracts.DeploymentRun, error) {
	return s.startDeployment(ctx, rawReq, s.allowImageTags, false)
}

func (s *DeploymentOrchestratorService) CanBackground() bool { return s.engine != nil }

func (s *DeploymentOrchestratorService) SubmitDeployment(ctx context.Context, rawReq contracts.DeployRequest) (contracts.DeploymentRun, error) {
	return s.startDeployment(ctx, rawReq, s.allowImageTags, true)
}

func (s *DeploymentOrchestratorService) startDeployment(ctx context.Context, rawReq contracts.DeployRequest, tagAllowed, background bool) (contracts.DeploymentRun, error) {
	defer s.invalidateInventory(ctx, rawReq.TenantID)
	return instrument.SpanResult(ctx, "deployment-orchestrator.start_deployment", func(ctx context.Context) (contracts.DeploymentRun, error) {
		rawReq, linkErr := s.resolveStrategy(ctx, rawReq)
		if linkErr != nil {
			return contracts.DeploymentRun{}, linkErr
		}
		req, err := s.validateRequest(ctx, rawReq, tagAllowed)
		if err != nil {
			return contracts.DeploymentRun{}, err
		}
		run := newInitialRun(req)
		req.RunID = run.ID
		if err := s.prepareBuildRun(&run, req); err != nil {
			return contracts.DeploymentRun{}, sharedErrors.NewInternalError(err.Error())
		}
		instrument.SetAttrs(ctx,
			attribute.String("tenant.id", run.TenantID),
			attribute.String("service.name", run.ServiceName),
			attribute.String("deployment.run_id", run.ID),
		)
		return s.saveAndDispatch(ctx, run, req, background)
	})
}

func (s *DeploymentOrchestratorService) validateRequest(ctx context.Context, raw contracts.DeployRequest, tagAllowed bool) (contracts.DeployRequest, error) {
	if err := s.requireOwnCluster(strings.TrimSpace(raw.ClusterID), contracts.PointerClusterID); err != nil {
		return contracts.DeployRequest{}, err
	}
	mode := strings.ToLower(strings.TrimSpace(raw.BuildMode))
	policy := s.buildPolicy(ctx, strings.TrimSpace(raw.TenantID), mode)
	allowed, err := s.tagPermitted(ctx, raw, tagAllowed)
	if err != nil {
		return contracts.DeployRequest{}, err
	}
	policy.TagAllowed = allowed
	return applyRequestRules(ctx, raw, policy)
}

func (s *DeploymentOrchestratorService) tagPermitted(ctx context.Context, req contracts.DeployRequest, allowed bool) (bool, error) {
	tenant, repository := strings.TrimSpace(req.TenantID), strings.TrimSpace(req.ImageRepository)
	if allowed || tenant == "" || !contracts.HasImageTag(repository) {
		return allowed, nil
	}
	return s.repo.HasReadyPlatformBuild(ctx, tenant, strings.TrimSpace(req.ServiceName), repository, strings.ToLower(strings.TrimSpace(req.ImageDigest)))
}

func (s *DeploymentOrchestratorService) saveAndDispatch(ctx context.Context, run contracts.DeploymentRun, req contracts.DeployRequest, background bool) (contracts.DeploymentRun, error) {
	if err := s.repo.SaveRun(ctx, run); err != nil {
		return contracts.DeploymentRun{}, err
	}
	if rules.IsPlatformBuilt(run.BuildMode) {
		return run, nil
	}
	ctx = context.WithoutCancel(ctx)
	if background {
		pending := run
		pending.Stages = slices.Clone(run.Stages)
		instrument.Launch(ctx, func(ctx context.Context) {
			defer s.invalidateInventory(ctx, pending.TenantID)
			_, err := s.dispatch(ctx, pending, req)
			recovered(ctx, "background_deployment_failed", err)
		})
		return run, nil
	}
	return s.dispatch(ctx, run, req)
}

func (s *DeploymentOrchestratorService) dispatch(ctx context.Context, run contracts.DeploymentRun, req contracts.DeployRequest) (contracts.DeploymentRun, error) {
	if s.engine != nil {
		return s.executeViaProcessEngine(ctx, run, req)
	}
	return s.executeDeploymentPipeline(ctx, run, req)
}

func (s *DeploymentOrchestratorService) executeViaProcessEngine(ctx context.Context, run contracts.DeploymentRun, req contracts.DeployRequest) (contracts.DeploymentRun, error) {
	wfIn := contracts.DeployWorkflowInput{
		Run: run, Request: req, HasIdentityGate: s.hasIdentityGate,
		HasPostDeploy: s.hasPostDeploy, ProcessID: rules.ProcessIDDeployWorkload,
		Actor: "workload:idp-deployment-orchestrator", Subject: req.DelegatingSubject,
		Policy: s.activityPolicy,
	}
	payload, err := json.Marshal(wfIn)
	if err != nil {
		return s.failRun(ctx, &run, contracts.RunStatusFailed, err.Error(), err)
	}
	startReq := orchestration.StartProcessRequest{
		ProcessID: rules.ProcessIDDeployWorkload, BusinessKey: run.ID,
		TenantID: run.TenantID, Principal: kernel.Principal{Subject: wfIn.Subject, TenantID: run.TenantID},
		Priority: orchestration.PriorityCritical, Input: payload,
	}
	var rawOut []byte
	if ref, execErr := s.engine.ExecuteAndAwait(ctx, startReq, &rawOut); execErr != nil {
		if ref.InstanceID != "" && ctx.Err() != nil {
			return run, execErr
		}
		return s.failRun(ctx, &run, contracts.RunStatusFailed, execErr.Error(), execErr)
	}
	wfOut := decodeWorkflowOutput(ctx, rawOut)
	if wfOut.Run.ID == "" {
		return s.failRun(ctx, &run, contracts.RunStatusFailed, "empty orchestration workflow output", sharedErrors.NewInternalError("empty workflow output"))
	}
	return wfOut.Run, mapWorkflowOutputError(wfOut)
}

func decodeWorkflowOutput(ctx context.Context, raw []byte) contracts.DeployWorkflowOutput {
	var out contracts.DeployWorkflowOutput
	if len(raw) == 0 {
		return out
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		recovered(ctx, "workflow_output_unreadable", instrument.FromExternal(err))
		return contracts.DeployWorkflowOutput{}
	}
	return out
}

func mapWorkflowOutputError(out contracts.DeployWorkflowOutput) error {
	if out.Run.Status == contracts.RunStatusReady {
		return nil
	}
	if out.Run.Status == contracts.RunStatusBlocked || out.ErrKind == "rejected" {
		return sharedErrors.NewForbiddenError(out.Reason)
	}
	switch out.ErrKind {
	case "transient", "unavailable":
		return sharedErrors.NewDownstreamUnavailableError(out.Reason)
	case "conflict":
		return sharedErrors.NewConflictError(out.Reason)
	case "notFound":
		return sharedErrors.NewNotFoundError(out.Reason)
	case "credential":
		return sharedErrors.NewUnauthorizedError(out.Reason)
	default:
		return sharedErrors.NewInternalError(out.Reason)
	}
}

func (s *DeploymentOrchestratorService) executeDeploymentPipeline(ctx context.Context, run contracts.DeploymentRun, req contracts.DeployRequest) (contracts.DeploymentRun, error) {
	if err := transition(ctx, &run, contracts.RunStatusCheckingGates); err != nil {
		return contracts.DeploymentRun{}, err
	}
	gateStages, blockedReason, gateErr := s.gates.RunPreDeployGates(ctx, run.ID, req)
	run.Stages = append(run.Stages, gateStages...)
	if gateErr != nil {
		return s.failRun(ctx, &run, contracts.RunStatusFailed, gateErr.Error(), gateErr)
	}
	if blockedReason != "" {
		return s.failRun(ctx, &run, contracts.RunStatusBlocked, blockedReason, sharedErrors.NewForbiddenError(blockedReason))
	}
	if err := transitionToDeploying(ctx, &run); err != nil {
		return run, err
	}
	return s.executeRolloutAndFinalize(ctx, run, req)
}

func transitionToDeploying(ctx context.Context, run *contracts.DeploymentRun) error {
	if err := transition(ctx, run, contracts.RunStatusProvisioning); err != nil {
		return err
	}
	return transition(ctx, run, contracts.RunStatusDeploying)
}

func (s *DeploymentOrchestratorService) executeRolloutAndFinalize(ctx context.Context, run contracts.DeploymentRun, req contracts.DeployRequest) (contracts.DeploymentRun, error) {
	rolloutStart := time.Now()
	endpointURL, deployErr := s.rollout.ProvisionAndDeploy(ctx, req)
	var exposed []contracts.StageResult
	if deployErr == nil {
		if endpointURL, exposed, deployErr = s.FinishRollout(ctx, req, run.TriggeredBy, endpointURL); deployErr != nil {
			s.compensateRollout(ctx, &run, req)
		}
	}
	rolloutDuration := time.Since(rolloutStart).Milliseconds()
	if deployErr != nil {
		run.Stages = append(run.Stages, contracts.StageResult{Stage: "provision-and-rollout", Status: contracts.StageStatusFailed, Message: deployErr.Error(), DurationMs: rolloutDuration})
		return s.failRun(ctx, &run, contracts.RunStatusFailed, deployErr.Error(), deployErr)
	}
	run.Stages = append(run.Stages, contracts.StageResult{Stage: "provision-and-rollout", Status: contracts.StageStatusPassed, Message: "kubernetes namespace, deployment, and service reconciled", DurationMs: rolloutDuration})
	run.Stages = append(run.Stages, exposed...)
	if s.ecosystem != nil {
		postStages, postErr := s.ecosystem.RunPostDeployChecks(ctx, run.ID, req)
		recovered(ctx, "post_deploy_checks_skipped", postErr)
		run.Stages = append(run.Stages, postStages...)
	}
	if transErr := transition(ctx, &run, contracts.RunStatusReady); transErr != nil {
		return run, transErr
	}
	run.EndpointURL = endpointURL
	run.UpdatedAt = time.Now().UTC()
	return run, s.persistTerminalRun(ctx, run)
}

func (s *DeploymentOrchestratorService) compensateRollout(ctx context.Context, run *contracts.DeploymentRun, req contracts.DeployRequest) {
	lifecycle, ok := s.rollout.(ports.WorkloadLifecyclePort)
	if !ok {
		return
	}
	fctx, cancel := s.finalizeCtx(ctx)
	defer cancel()
	stage := exposureStage("compensate-workload", contracts.StageStatusPassed, "workload resources created by this run removed; pre-existing resources kept")
	if err := lifecycle.CompensateWorkload(fctx, req); err != nil {
		stage = exposureStage(stage.Stage, contracts.StageStatusFailed, err.Error())
	}
	run.Stages = append(run.Stages, stage)
}

func (s *DeploymentOrchestratorService) awaitRollout(ctx context.Context, req contracts.DeployRequest) error {
	if s.workloads == nil || s.build.settings.RolloutPollInterval <= 0 {
		return nil
	}
	return s.workloads.AwaitRollout(ctx, req, s.build.settings.RolloutPollInterval)
}

func (s *DeploymentOrchestratorService) DescribeRun(ctx context.Context, tenantID, runID string) (*contracts.DeploymentRun, error) {
	run, err := s.GetRun(ctx, tenantID, runID)
	if err != nil {
		return nil, err
	}
	s.linkRun(ctx, run)
	return run, nil
}

func (s *DeploymentOrchestratorService) linkRun(ctx context.Context, run *contracts.DeploymentRun) {
	if s.appRepo != nil {
		appID, _, err := s.appRepo.FindAppIDByName(ctx, run.TenantID, run.ServiceName)
		if err != nil {
			instrument.AddEvent(ctx, "deployment.app_link.unavailable")
		}
		run.AppID = appID
	}
	if s.workloads == nil || run.Namespace == "" {
		return
	}
	pods, err := s.workloads.ListWorkloadPods(ctx, contracts.DeployRequest{
		TenantID: run.TenantID, ServiceName: run.ServiceName, Namespace: run.Namespace, RunID: run.ID,
	})
	run.Pods, run.PodsUnavailable = pods, err != nil
}

func (s *DeploymentOrchestratorService) GetRun(ctx context.Context, tenantID string, runID string) (*contracts.DeploymentRun, error) {
	return instrument.SpanResult(ctx, "deployment-orchestrator.get_run.service", func(ctx context.Context) (*contracts.DeploymentRun, error) {
		if strings.TrimSpace(tenantID) == "" {
			return nil, sharedErrors.NewValidationError("tenant_id is required")
		}
		run, err := s.repo.GetRunByID(ctx, tenantID, runID)
		if err != nil {
			return nil, err
		}
		if run == nil {
			return nil, sharedErrors.NewNotFoundError("deployment run not found")
		}
		return run, nil
	})
}

func (s *DeploymentOrchestratorService) ListRuns(ctx context.Context, tenantID, afterID string, limit int) ([]contracts.DeploymentRun, error) {
	return instrument.SpanResult(ctx, "deployment-orchestrator.list_runs.service", func(ctx context.Context) ([]contracts.DeploymentRun, error) {
		if strings.TrimSpace(tenantID) == "" {
			return nil, sharedErrors.NewValidationError("tenant_id is required")
		}
		return s.repo.ListRuns(ctx, tenantID, afterID, limit)
	})
}

func generateRunID() string {
	var buf [13]byte
	_, _ = rand.Read(buf[:])
	return "drun_" + hex.EncodeToString(buf[:])
}
