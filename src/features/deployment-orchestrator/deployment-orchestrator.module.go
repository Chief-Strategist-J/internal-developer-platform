/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR MODULE (V.3 role 15, X-05, H-79)

 1. Role:
    - Assembles DeploymentOrchestratorService with Postgres/memory store, security/policy/identity
    bridge adapters, live Kubernetes rollout adapter, M-04 step handlers, Temporal process
    engine/workers, and REST router, satisfying kernel.Module and OrchestrationModule.
 2. Invariants:
    - Zero goroutines or tickers in constructors (G-11); every function <= 30 non-blank lines.
    - Zero inline comments below this header.
*/
package deploymentorchestrator

import (
	"context"
	"database/sql"
	"fmt"
	"internal-developer-platform/src/infra/db"
	"net/http"
	"strings"
	"time"

	restv1 "internal-developer-platform/src/features/deployment-orchestrator/internal/api/rest/v1"
	stepsv1 "internal-developer-platform/src/features/deployment-orchestrator/internal/api/steps/v1"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/infrastructure/lifecycle"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/infrastructure/ports"
	featOrch "internal-developer-platform/src/features/deployment-orchestrator/internal/orchestration"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/service"
	k8sclient "internal-developer-platform/src/infra/clients/kubernetes"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/middleware"
	infraorch "internal-developer-platform/src/infra/orchestration"
	"internal-developer-platform/src/shared/kernel"
	kernelorch "internal-developer-platform/src/shared/kernel/orchestration"
)

type ProcessEngine interface {
	kernelorch.ProcessControl
	ExecuteAndAwait(ctx context.Context, req kernelorch.StartProcessRequest, out any) (kernelorch.InstanceRef, error)
}

type ModuleDeps struct {
	DB                    *sql.DB
	Config                *config.AppConfig
	ResilienceCfg         resilience.ResilienceConfig
	KubeClient            *k8sclient.KubernetesClient
	SecurityGate          SecurityGateBridge
	PolicyGate            PolicyGateBridge
	IdentityGate          IdentityGateBridge
	Ecosystem             EcosystemBridge
	RolloutExecutor       ports.RolloutExecutorPort
	RBACMiddleware        *middleware.RBACMiddleware
	IdempotencyMiddleware *middleware.IdempotencyMiddleware
	ProcessEngine         ProcessEngine
	ImageBuilder          ImageBuilderBridge
	CIBuild               CIBuildBridge
	BuildEntitlement      BuildEntitlementBridge
	ImageGate             ImageGateBridge
	StrategyPlans         StrategyPlanBridge
}

type DeploymentOrchestratorModule struct {
	svc        *service.DeploymentOrchestratorService
	router     *restv1.DeploymentOrchestratorRouter
	routes     []kernel.Route
	steps      []kernelorch.StepBinding
	processes  []kernelorch.ProcessBinding
	lifecycles []kernel.Lifecycle
	chainErr   error
}

func BuildModule(deps ModuleDeps) *DeploymentOrchestratorModule {
	tcfg := resolveTemporalConfig(deps.Config)
	repo := resolveOrchestratorRepo(deps, tcfg)
	secBridge := adapters.NewSecurityGateBridgeAdapter(buildSecurityGateFn(deps.SecurityGate))
	polBridge := adapters.NewPolicyGateBridgeAdapter(buildPolicyGateFn(deps.PolicyGate))
	rollout := resolveRolloutExecutor(deps)
	preFn, postFn := buildEcosystemHookFns(deps.Ecosystem)
	ecoAdapter := adapters.NewEcosystemBridgeAdapter(preFn, postFn)
	gateRunner := adapters.NewParallelGateRunnerAdapter(secBridge, polBridge, ecoAdapter)
	idBridge := buildIdentityBridge(deps.IdentityGate, gateRunner)
	stepDeps := buildStepDeps(stepDepsInput{repo: repo, sec: secBridge, pol: polBridge, id: idBridge, eco: ecoAdapter, rollout: rollout})
	rt := buildOrchestrationRuntime(deps, stepDeps)
	svc := service.NewDeploymentOrchestratorService(repo, gateRunner, ecoAdapter, rollout).WithProcessEngine(rt.engine, deps.IdentityGate != nil, deps.Ecosystem != nil).
		WithActivityPolicy(buildActivityPolicy(tcfg, deps.ResilienceCfg)).
		WithFinalizeTimeout(time.Duration(tcfg.FinalizeTimeoutSeconds)*time.Second).
		WithOutcomeRecovery(time.Duration(tcfg.OutcomeRecoveryWindowSeconds)*time.Second, tcfg.OutcomeReaperBatchSize)
	if inventory := resolveInventory(deps); inventory != nil {
		svc.WithInventory(inventory)
	}
	wireBuild(svc, deps)
	wireStrategyPlans(svc, deps)
	router := restv1.NewDeploymentOrchestratorRouter(restv1.NewDeploymentOrchestratorHandler(svc), deps.RBACMiddleware, deps.IdempotencyMiddleware)
	return &DeploymentOrchestratorModule{svc: svc, router: router, routes: router.KernelRoutes(), steps: rt.steps, processes: rt.processes, lifecycles: append([]kernel.Lifecycle{rt.workers, lifecycle.NewOutcomeReaperLifecycle(svc, time.Duration(tcfg.OutcomeReaperIntervalSeconds)*time.Second, time.Duration(tcfg.FinalizeTimeoutSeconds)*time.Second)}, buildWorkerLifecycles(svc, deps)...), chainErr: rt.chainErr}
}

func buildIdentityBridge(gate IdentityGateBridge, gateRunner *adapters.ParallelGateRunnerAdapter) ports.IdentityGatePort {
	idFn := buildIdentityGateFn(gate)
	if idFn == nil {
		return nil
	}
	idBridge := adapters.NewIdentityGateBridgeAdapter(idFn)
	gateRunner.WithIdentityGate(idBridge)
	return idBridge
}

type stepDepsInput struct {
	repo    ports.OrchestratorRepositoryPort
	sec     ports.SecurityGatePort
	pol     ports.PolicyGatePort
	id      ports.IdentityGatePort
	eco     ports.EcosystemGovernancePort
	rollout ports.RolloutExecutorPort
}

func buildStepDeps(in stepDepsInput) stepsv1.StepHandlerDeps {
	durability, _ := in.repo.(ports.OrchestrationDurabilityPort)
	lifecycle, _ := in.rollout.(ports.WorkloadLifecyclePort)
	return stepsv1.StepHandlerDeps{
		Repo: in.repo, Durability: durability, Security: in.sec, Policy: in.pol,
		Identity: in.id, Ecosystem: in.eco, Rollout: in.rollout, Lifecycle: lifecycle,
	}
}

type orchestrationRuntime struct {
	engine    ProcessEngine
	workers   *infraorch.WorkerManager
	steps     []kernelorch.StepBinding
	processes []kernelorch.ProcessBinding
	chainErr  error
}

type failClosedProcessEngine struct {
	err error
}

func (e *failClosedProcessEngine) Start(_ context.Context, _ kernelorch.StartProcessRequest) (kernelorch.InstanceRef, error) {
	return kernelorch.InstanceRef{}, fmt.Errorf("m-04 step chain verification failed: %w", e.err)
}

func (e *failClosedProcessEngine) ExecuteAndAwait(_ context.Context, _ kernelorch.StartProcessRequest, _ any) (kernelorch.InstanceRef, error) {
	return kernelorch.InstanceRef{}, fmt.Errorf("m-04 step chain verification failed: %w", e.err)
}

func (e *failClosedProcessEngine) Signal(_ context.Context, _ kernelorch.SignalProcessRequest) error {
	return fmt.Errorf("m-04 step chain verification failed: %w", e.err)
}

func (e *failClosedProcessEngine) Query(_ context.Context, _ kernelorch.QueryProcessRequest) (kernelorch.InstanceStatus, error) {
	return kernelorch.InstanceStatus{}, fmt.Errorf("m-04 step chain verification failed: %w", e.err)
}

func (e *failClosedProcessEngine) Cancel(_ context.Context, _ kernelorch.InstanceRef, _ string) error {
	return fmt.Errorf("m-04 step chain verification failed: %w", e.err)
}

func (e *failClosedProcessEngine) Pause(_ context.Context, _ kernelorch.InstanceRef, _ string) error {
	return fmt.Errorf("m-04 step chain verification failed: %w", e.err)
}

func (e *failClosedProcessEngine) Resume(_ context.Context, _ kernelorch.InstanceRef) error {
	return fmt.Errorf("m-04 step chain verification failed: %w", e.err)
}

func buildActivityPolicy(tcfg config.TemporalConfig, resCfg resilience.ResilienceConfig) contracts.WorkflowActivityPolicy {
	return contracts.WorkflowActivityPolicy{
		StepDeadline:    time.Duration(tcfg.StepDeadlineSecs) * time.Second,
		ProcessDeadline: time.Duration(tcfg.ProcessDeadlineSecs) * time.Second,
		MaxAttempts:     int32(tcfg.MaxAttempts),
		InitialInterval: resCfg.BackoffBase,
	}
}

func buildOrchestrationRuntime(deps ModuleDeps, stepDeps stepsv1.StepHandlerDeps) orchestrationRuntime {
	cfg := resolveTemporalConfig(deps.Config)
	leaseTTL := time.Duration(cfg.LeaseTTLSeconds) * time.Second
	stepChain := middleware.NewStepChain(resolveLeaseStore(deps.DB, leaseTTL), stepDeps.Durability).WithLeaseTTL(leaseTTL)
	stepsHandler := stepsv1.NewDeploymentStepsHandler(stepDeps)
	stepBindings := stepsHandler.StepBindings(stepChain)
	chainErr := stepChain.VerifyOrder()
	ap := buildActivityPolicy(cfg, deps.ResilienceCfg)
	procBindings := []kernelorch.ProcessBinding{featOrch.DeployWorkloadProcessBinding(cfg.CriticalTaskQueue, featOrch.ActivityPolicy(ap))}
	if chainErr != nil {
		_, workers := resolveEngineClient(nil, cfg)
		return orchestrationRuntime{engine: &failClosedProcessEngine{err: chainErr}, workers: workers, chainErr: chainErr}
	}
	engine, workers := resolveEngineClient(deps.ProcessEngine, cfg)
	for _, pb := range procBindings {
		workers.RegisterProcess(pb)
	}
	for _, sb := range stepBindings {
		workers.RegisterStep(sb)
	}
	return orchestrationRuntime{engine: engine, workers: workers, steps: stepBindings, processes: procBindings}
}

func resolveLeaseStore(db *sql.DB, leaseTTL time.Duration) infraorch.LeaseStore {
	if db == nil {
		return infraorch.NewUnconfiguredLeaseStore()
	}
	return infraorch.NewPostgresLeaseStore(db, leaseTTL)
}

func resolveTemporalConfig(appCfg *config.AppConfig) config.TemporalConfig {
	if appCfg == nil {
		cfg := config.TemporalConfig{Enabled: true, Namespace: "default", DefaultTaskQueue: "idp-orchestration-normal", CriticalTaskQueue: "idp-orchestration-critical", BackgroundTaskQueue: "idp-orchestration-background", LeaseTTLSeconds: 30, ProcessDeadlineSecs: 600, StepDeadlineSecs: 60, MaxAttempts: 3}
		config.ApplyTemporalRecoveryDefaults(&cfg)
		return cfg
	}
	cfg := appCfg.Temporal
	if !cfg.Enabled && strings.TrimSpace(cfg.HostPort) == "" && cfg.DefaultTaskQueue == "" {
		cfg.Enabled = true
	}
	config.ApplyTemporalRecoveryDefaults(&cfg)
	return cfg
}

type workerProvider interface {
	Workers() *infraorch.WorkerManager
}

func resolveEngineClient(existing ProcessEngine, cfg config.TemporalConfig) (ProcessEngine, *infraorch.WorkerManager) {
	if existing != nil {
		if wp, ok := existing.(workerProvider); ok && wp.Workers() != nil {
			return existing, wp.Workers()
		}
		return existing, infraorch.NewWorkerManager(cfg, nil, nil)
	}
	if !cfg.Enabled || strings.TrimSpace(cfg.HostPort) == "" {
		return nil, infraorch.NewWorkerManager(cfg, nil, nil)
	}
	rawClient, _ := infraorch.DialTemporalClient(cfg)
	workers := infraorch.NewWorkerManager(cfg, rawClient, nil)
	return infraorch.NewTemporalEngineClient(cfg, rawClient, workers), workers
}

func resolveOrchestratorRepo(deps ModuleDeps, cfg config.TemporalConfig) ports.OrchestratorRepositoryPort {
	return adapters.NewPostgresOrchestratorRepository(deps.DB).WithStepResultRetention(time.Duration(cfg.StepResultRetentionHours) * time.Hour)
}

func buildSecurityGateFn(gate SecurityGateBridge) adapters.SecurityCheckFunc {
	if gate == nil {
		return nil
	}
	return func(ctx context.Context, req contracts.DeployRequest) (bool, string, error) {
		res, err := gate.AssessWorkloadImage(ctx, SecurityGateRequest{
			TenantID: req.TenantID, Namespace: req.Namespace,
			ImageRepository: req.ImageRepository, ImageDigest: req.ImageDigest,
		})
		return res.Admitted, res.BlockReason, err
	}
}

func buildPolicyGateFn(gate PolicyGateBridge) adapters.PolicyCheckFunc {
	if gate == nil {
		return nil
	}
	return func(ctx context.Context, req contracts.DeployRequest) (bool, string, error) {
		res, err := gate.CheckWorkloadPolicy(ctx, PolicyGateRequest{
			TenantID: req.TenantID, Namespace: req.Namespace, WorkloadName: req.ServiceName,
		})
		return res.Allowed, res.BlockReason, err
	}
}

func resolveInventory(deps ModuleDeps) ports.WorkloadInventoryPort {
	if deps.Config == nil || !deps.Config.Kubernetes.InventoryEnabled {
		return nil
	}
	cfg := deps.Config.Kubernetes
	live := adapters.NewKubernetesInventoryAdapter(resolveKubeClient(deps), time.Duration(cfg.InventoryTimeoutSeconds)*time.Second, cfg.InventoryMaxItems)
	return adapters.NewCachedInventoryAdapter(live, db.NewSnapshotStore(deps.DB), time.Duration(deps.Config.Snapshot.MaxAgeSeconds)*time.Second)
}

func resolveRolloutExecutor(deps ModuleDeps) ports.RolloutExecutorPort {
	if deps.RolloutExecutor != nil {
		return deps.RolloutExecutor
	}
	return adapters.NewLiveKubernetesRolloutAdapter(resolveKubeClient(deps))
}

func resolveKubeClient(deps ModuleDeps) *k8sclient.KubernetesClient {
	kubeClient := deps.KubeClient
	if kubeClient == nil && deps.Config != nil {
		masterURL := deps.Config.Kubernetes.Endpoint
		if deps.Config.Kubernetes.KubeconfigPath != "" ||
			masterURL == "https://k8s-api.internal:6443" ||
			masterURL == "https://kubernetes.default.svc:443" {
			masterURL = ""
		}
		if realClient, err := k8sclient.NewKubernetesClientFromConfig(deps.Config.Kubernetes.KubeconfigPath, masterURL, deps.ResilienceCfg); err == nil {
			kubeClient = realClient
		}
	}
	return kubeClient
}

func buildEcosystemHookFns(eco EcosystemBridge) (adapters.PreDeployHookFunc, adapters.PostDeployHookFunc) {
	if eco == nil {
		return nil, nil
	}
	pre := func(ctx context.Context, runID string, req contracts.DeployRequest) ([]contracts.StageResult, string, error) {
		reports, reason, err := eco.EvaluatePreDeployGovernance(ctx, toEcosystemReq(runID, req))
		return mapReportsToStages(reports), reason, err
	}
	post := func(ctx context.Context, runID string, req contracts.DeployRequest) ([]contracts.StageResult, error) {
		reports, err := eco.EvaluatePostDeployGovernance(ctx, toEcosystemReq(runID, req))
		return mapReportsToStages(reports), err
	}
	return pre, post
}

func toEcosystemReq(runID string, req contracts.DeployRequest) EcosystemRequest {
	return EcosystemRequest{
		TenantID: req.TenantID, Namespace: req.Namespace, ServiceName: req.ServiceName,
		Environment: req.Environment, Replicas: int32(req.Replicas), RunID: runID,
		TargetSHA: strings.TrimPrefix(req.ImageDigest, "sha256:"),
	}
}

func buildIdentityGateFn(gate IdentityGateBridge) adapters.IdentityCheckFunc {
	if gate == nil {
		return nil
	}
	return func(ctx context.Context, req contracts.DeployRequest) (bool, string, error) {
		res, err := gate.VerifyCallerAuthorization(ctx, IdentityGateRequest{
			TenantID: req.TenantID, SessionID: req.SessionID, Environment: req.Environment,
			ServiceName: req.ServiceName, RepositoryID: req.RepositoryID, Ref: req.Ref,
			AgentID: req.AgentID, DelegatingSubject: req.DelegatingSubject,
		})
		return res.Allowed, res.DenyReason, err
	}
}

func (m *DeploymentOrchestratorModule) Name() string                         { return "deployment-orchestrator" }
func (m *DeploymentOrchestratorModule) Routes() []kernel.Route               { return m.routes }
func (m *DeploymentOrchestratorModule) EventHandlers() []kernel.EventHandler { return nil }
func (m *DeploymentOrchestratorModule) Lifecycles() []kernel.Lifecycle       { return m.lifecycles }
func (m *DeploymentOrchestratorModule) Provides() []string {
	return []string{"deployment-orchestrator"}
}
func (m *DeploymentOrchestratorModule) Steps() []kernelorch.StepBinding        { return m.steps }
func (m *DeploymentOrchestratorModule) Processes() []kernelorch.ProcessBinding { return m.processes }
func (m *DeploymentOrchestratorModule) VerifyChainOrder() error                { return m.chainErr }

func (m *DeploymentOrchestratorModule) RegisterRoutes(mux *http.ServeMux) {
	m.router.RegisterRoutes(mux)
}

func mapReportsToStages(reports []EcosystemStageReport) []contracts.StageResult {
	out := make([]contracts.StageResult, 0, len(reports))
	for _, r := range reports {
		status := contracts.StageStatusPassed
		switch r.Status {
		case "BLOCKED":
			status = contracts.StageStatusBlocked
		case "FAILED":
			status = contracts.StageStatusFailed
		case "QUEUED":
			status = contracts.StageStatusQueued
		}
		out = append(out, contracts.StageResult{
			Stage:   r.Module,
			Status:  status,
			Message: r.Message,
		})
	}
	return out
}
