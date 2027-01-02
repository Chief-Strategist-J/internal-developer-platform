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
	"internal-developer-platform/src/features/deployment-orchestrator/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/messaging"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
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
	sharedErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel"
	kernelorch "internal-developer-platform/src/shared/kernel/orchestration"
	"internal-developer-platform/src/shared/types"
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
	DockerRuntime         DockerRuntimeBridge
	AppSource             AppSourceBridge
	Broker                *messaging.Publisher
	RegistryLookup        RegistryLookupBridge
	AppAudit              AppAuditBridge
	OperationAudit        ports.OperationAuditPort
	AllowImageTags        bool
	Members               MemberDirectoryBridge
}

type DeploymentOrchestratorModule struct {
	svc        *service.DeploymentOrchestratorService
	router     *restv1.DeploymentOrchestratorRouter
	steps      []kernelorch.StepBinding
	processes  []kernelorch.ProcessBinding
	lifecycles []kernel.Lifecycle
	chainErr   error
	rollout    ports.RolloutExecutorPort
}

func bindFinishSteps(steps *stepsv1.StepHandlerDeps, svc **service.DeploymentOrchestratorService) {
	steps.Finish = func(ctx context.Context, req contracts.DeployRequest, actorID, internalURL string) (string, []contracts.StageResult, error) {
		return (*svc).FinishRollout(ctx, req, actorID, internalURL)
	}
	steps.Retract = func(ctx context.Context, req contracts.DeployRequest, actorID string) error {
		return (*svc).RetractRollout(ctx, req, actorID)
	}
}

func wireService(svc *service.DeploymentOrchestratorService, repo ports.OrchestratorRepositoryPort, rollout ports.RolloutExecutorPort, deps ModuleDeps) {
	if inventory := resolveInventory(deps); inventory != nil {
		svc.WithInventory(inventory)
	}
	wireBuild(svc, deps)
	svc.WithOperationAudit(deps.OperationAudit)
	if store, ok := deps.ImageBuilder.(ports.ImageStorePort); ok {
		svc.WithImageStore(store)
	}
	if deps.Config != nil {
		svc.WithOwnClusters(deps.Config.Mesh.ClusterIDs)
	}
	autoscaler, _ := rollout.(ports.AutoscalerPort)
	svc.WithExposure(exposureSettings(deps.Config), autoscaler)
	wireStrategyPlans(svc, deps)
	wireAppCatalog(svc, repo, deps)
}

func BuildModule(deps ModuleDeps) *DeploymentOrchestratorModule {
	tcfg := resolveTemporalConfig(deps.Config)
	repo := resolveOrchestratorRepo(deps, tcfg)
	secBridge := adapters.NewSecurityGateBridgeAdapter(buildSecurityGateFn(deps.SecurityGate))
	polBridge := adapters.NewPolicyGateBridgeAdapter(buildPolicyGateFn(deps.PolicyGate, workloadSettings(deps.Config)))
	rollout := resolveRolloutExecutor(deps)
	preFn, postFn := buildEcosystemHookFns(deps.Ecosystem)
	ecoAdapter := adapters.NewEcosystemBridgeAdapter(preFn, postFn)
	gateRunner := adapters.NewParallelGateRunnerAdapter(secBridge, polBridge, ecoAdapter)
	idBridge := buildIdentityBridge(deps.IdentityGate, gateRunner)
	stepDeps := buildStepDeps(stepDepsInput{repo: repo, sec: secBridge, pol: polBridge, id: idBridge, eco: ecoAdapter, rollout: rollout})
	var svc *service.DeploymentOrchestratorService
	bindFinishSteps(&stepDeps, &svc)
	rt := buildOrchestrationRuntime(deps, stepDeps)
	svc = service.NewDeploymentOrchestratorService(repo, gateRunner, ecoAdapter, rollout).WithProcessEngine(rt.engine, deps.IdentityGate != nil, deps.Ecosystem != nil).
		WithActivityPolicy(buildActivityPolicy(tcfg, deps.ResilienceCfg)).
		WithFinalizeTimeout(time.Duration(tcfg.FinalizeTimeoutSeconds)*time.Second).
		WithOutcomeRecovery(time.Duration(tcfg.OutcomeRecoveryWindowSeconds)*time.Second, tcfg.OutcomeReaperBatchSize).
		WithImageTags(deps.AllowImageTags)
	wireService(svc, repo, rollout, deps)
	router := restv1.NewDeploymentOrchestratorRouter(restv1.NewDeploymentOrchestratorHandler(svc), deps.RBACMiddleware, deps.IdempotencyMiddleware)
	wireDecisions(router, repo, deps)
	return &DeploymentOrchestratorModule{rollout: rollout, svc: svc, router: router, steps: rt.steps, processes: rt.processes, lifecycles: append([]kernel.Lifecycle{rt.workers, outcomeReaper(svc, deps, tcfg)}, append(append(buildWorkerLifecycles(svc, deps), appExecutorLifecycles(svc, repo, deps, tcfg)...), relayLifecycles(deps)...)...), chainErr: rt.chainErr}
}

func wireDecisions(router *restv1.DeploymentOrchestratorRouter, repo ports.OrchestratorRepositoryPort, deps ModuleDeps) {
	if decisions, ok := repo.(ports.DecisionRecordRepositoryPort); ok {
		router.WithDecisions(restv1.NewDecisionRecordHandler(service.NewDecisionRecordService(decisions, deps.Members, deps.OperationAudit)))
	}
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
	rawClient, err := infraorch.DialTemporalClient(cfg)
	if err != nil {
		instrument.Log(context.Background(), observability.LogLevelWarn, "temporal client dial failed", observability.String("error", err.Error()))
	}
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

func workloadSettings(cfg *config.AppConfig) contracts.WorkloadSettings {
	if cfg == nil {
		return contracts.WorkloadSettings{}
	}
	w := cfg.DeploymentOrchestrator.Workload
	return contracts.WorkloadSettings{
		CPURequest: w.CPURequest, MemoryRequest: w.MemoryRequest, CPULimit: w.CPULimit, MemoryLimit: w.MemoryLimit,
		RunAsNonRoot: w.RunAsNonRoot, DropAllCapabilities: w.DropAllCapabilities,
	}
}

func exposureSettings(cfg *config.AppConfig) contracts.ExposureSettings {
	if cfg == nil {
		return contracts.ExposureSettings{}
	}
	o := cfg.DeploymentOrchestrator
	return contracts.ExposureSettings{
		ClusterID: o.Expose.ClusterID, HostPattern: o.Expose.HostPattern, URLScheme: o.Expose.URLScheme,
		PublicPort: o.Expose.PublicPort, GatewayPort: o.Expose.GatewayPort,
		MaxReplicas: o.Autoscaling.MaxReplicas, TargetCPUPercent: o.Autoscaling.TargetCPUPercent, CPURequest: o.Workload.CPURequest,
	}
}

func buildPolicyGateFn(gate PolicyGateBridge, settings contracts.WorkloadSettings) adapters.PolicyCheckFunc {
	if gate == nil {
		return nil
	}
	return func(ctx context.Context, req contracts.DeployRequest) (bool, string, error) {
		manifest, err := adapters.RenderWorkloadManifest(req, settings)
		if err != nil {
			return false, "", err
		}
		res, err := gate.CheckWorkloadPolicy(ctx, PolicyGateRequest{
			TenantID: req.TenantID, Namespace: req.Namespace, WorkloadName: req.ServiceName, ResourceJSON: manifest,
		})
		if res.Allowed && res.ExceptionID != "" {
			return true, "policy exception applied: " + res.ExceptionID, err
		}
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
	return adapters.NewLiveKubernetesRolloutAdapter(resolveKubeClient(deps)).WithWorkloadSettings(workloadSettings(deps.Config))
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
		realClient, err := k8sclient.NewKubernetesClientFromConfig(deps.Config.Kubernetes.KubeconfigPath, masterURL, deps.ResilienceCfg)
		if err != nil {
			instrument.Log(context.Background(), observability.LogLevelWarn, "kubernetes client unavailable", observability.String("error", err.Error()))
		} else {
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

func (m *DeploymentOrchestratorModule) AppCatalogProvider() AppCatalogBridgeProvider {
	return &appCatalogBridge{svc: m.svc}
}

func (m *DeploymentOrchestratorModule) RegistryUsageProvider() RegistryUsageProvider {
	return &registryUsageBridge{svc: m.svc}
}

func (m *DeploymentOrchestratorModule) Runs(ctx context.Context, tenantID, afterID string, limit int) ([]contracts.DeploymentRun, error) {
	return m.svc.ListRuns(ctx, tenantID, afterID, limit)
}

func (m *DeploymentOrchestratorModule) SetAppNetworkBridge(b AppNetworkBridge) {
	m.svc.WithAppNetwork(b)
}

type ProgressiveRollout struct {
	TenantID, PlanID, DeployRunID, Namespace, Environment, Workload, Image, Manifest string
}

func (m *DeploymentOrchestratorModule) SetProgressiveRollout(start func(context.Context, ProgressiveRollout) error, stop func(ctx context.Context, tenantID, namespace, workload, reason string) error) {
	if live, ok := m.rollout.(*adapters.LiveKubernetesRolloutAdapter); ok {
		live.SetProgressiveRollout(func(ctx context.Context, req contracts.DeployRequest, image, manifest string) error {
			return start(ctx, ProgressiveRollout{
				TenantID: req.TenantID, PlanID: req.StrategyID, DeployRunID: req.RunID, Namespace: req.Namespace,
				Environment: req.Environment, Workload: req.ServiceName, Image: image, Manifest: manifest,
			})
		}, stop)
	}
}

func (m *DeploymentOrchestratorModule) SetDockerRuntimeBridge(b DockerRuntimeBridge) {
	if b == nil {
		return
	}
	m.svc.SetDockerRuntime(&dockerRuntimeAdapter{b: b})
}

func (m *DeploymentOrchestratorModule) SetRegistryLookupBridge(b RegistryLookupBridge) {
	if b == nil {
		return
	}
	m.svc.SetRegistryLookup(adapters.TraceRegistryLookup(b))
}

func wireAppCatalog(svc *service.DeploymentOrchestratorService, repo ports.OrchestratorRepositoryPort, deps ModuleDeps) {
	appRepo, _ := repo.(ports.AppCatalogRepositoryPort)
	var cfg config.DeploymentOrchestratorConfig
	if deps.Config != nil {
		cfg = deps.Config.DeploymentOrchestrator
	}
	var dr ports.DockerRuntimePort
	if deps.DockerRuntime != nil {
		dr = &dockerRuntimeAdapter{b: deps.DockerRuntime}
	}
	var src ports.AppSourceControlPort
	if deps.AppSource != nil {
		src = &appSourceAdapter{b: deps.AppSource}
	}
	svc.ConfigureAppCatalog(service.AppServiceDeps{
		AppRepo: appRepo, DockerRuntime: dr, AppSource: src,
		RegLookup: adapters.TraceRegistryLookup(deps.RegistryLookup), AppAudit: adapters.TraceAppAudit(deps.AppAudit), Config: cfg,
	})
}

type dockerRuntimeAdapter struct{ b DockerRuntimeBridge }

func (d *dockerRuntimeAdapter) ListAllDockerWorkloads(ctx context.Context, tenantID string) ([]ports.DockerContainerWorkload, error) {
	in, err := d.listContainers(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	out := make([]ports.DockerContainerWorkload, 0, len(in))
	for _, c := range in {
		out = append(out, ports.DockerContainerWorkload{
			HostID: c.HostID, ContainerID: c.ContainerID, Name: c.Name,
			Image: c.Image, State: c.State, AppID: c.AppID, ComposeProjID: c.ComposeProjID,
		})
	}
	return out, nil
}

func (d *dockerRuntimeAdapter) listContainers(ctx context.Context, tenantID string) ([]DockerContainerWorkload, error) {
	return instrument.SpanResult(ctx, "deployment-orchestrator.adapter.docker_list_workloads", func(ctx context.Context) ([]DockerContainerWorkload, error) {
		return d.b.ListAllDockerWorkloads(ctx, tenantID)
	})
}

func (d *dockerRuntimeAdapter) HostExists(ctx context.Context, tenantID, hostID string) (bool, error) {
	return instrument.SpanResult(ctx, "deployment-orchestrator.adapter.docker_host_exists", func(ctx context.Context) (bool, error) {
		return d.b.HostExists(ctx, tenantID, hostID)
	})
}

func (d *dockerRuntimeAdapter) DeployAppToDocker(ctx context.Context, tenantID string, dep contracts.ApplicationDeployment) error {
	actorID := ""
	if dep.RequestedBy != nil {
		actorID = dep.RequestedBy.ID
	}
	return instrument.Span(ctx, "deployment-orchestrator.adapter.docker_deploy_container", func(ctx context.Context) error {
		return d.b.DeployAppContainer(ctx, DockerDeployContainerInput{
			TenantID: tenantID, ActorID: actorID, HostID: dep.Target.HostID, Name: dep.AppID + "-" + dep.Environment,
			ImageRepo: dep.Image.Repository, ImageTag: dep.Image.Tag, Digest: dep.Image.Digest, Command: dep.Runtime.Command,
			Labels: map[string]string{"idp.app_id": dep.AppID, "idp.deployment_id": dep.ID},
		})
	})
}

func (d *dockerRuntimeAdapter) ExecuteComposeAction(ctx context.Context, tenantID string, proj contracts.ComposeProject, action string, services []string) error {
	items, err := d.listContainers(ctx, tenantID)
	if err != nil {
		return err
	}
	allowed := map[string]bool{}
	for _, s := range services {
		allowed[s] = true
	}
	matched := 0
	for _, c := range items {
		if c.ComposeProjID != proj.ID || (len(allowed) > 0 && !allowed[c.Name]) {
			continue
		}
		matched++
		if aErr := d.containerAction(ctx, DockerContainerActionInput{
			TenantID: tenantID, HostID: proj.HostID, ContainerID: c.ContainerID, Action: action,
		}); aErr != nil {
			return aErr
		}
	}
	if matched == 0 && action != "down" {
		return sharedErrors.NewRuleViolationError("COMPOSE_NO_CONTAINERS", "the compose project has no containers for this action")
	}
	return nil
}

func (d *dockerRuntimeAdapter) containerAction(ctx context.Context, in DockerContainerActionInput) error {
	return instrument.Span(ctx, "deployment-orchestrator.adapter.docker_container_action", func(ctx context.Context) error {
		return d.b.ExecuteContainerAction(ctx, in)
	})
}

func (d *dockerRuntimeAdapter) ListComposeContainers(ctx context.Context, tenantID, projectID string) ([]contracts.ComposeService, error) {
	items, err := d.listContainers(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	var out []contracts.ComposeService
	for _, c := range items {
		if c.ComposeProjID != projectID {
			continue
		}
		out = append(out, contracts.ComposeService{Name: c.Name, Status: c.State, ContainerIDs: []string{c.ContainerID}})
	}
	return out, nil
}

func (d *dockerRuntimeAdapter) StreamComposeLogs(ctx context.Context, tenantID, hostID, serviceName string, tail int) ([]contracts.LogLine, error) {
	raw, err := instrument.SpanResult(ctx, "deployment-orchestrator.adapter.docker_stream_logs", func(ctx context.Context) ([]DockerLogLineItem, error) {
		return d.b.StreamContainerLogs(ctx, tenantID, hostID, serviceName, tail)
	})
	if err != nil {
		return nil, err
	}
	out := make([]contracts.LogLine, 0, len(raw))
	for _, l := range raw {
		out = append(out, contracts.LogLine{Sequence: l.Sequence, Timestamp: l.Timestamp, Stream: l.Stream, Source: l.Source, Message: l.Message})
	}
	return out, nil
}

type appSourceAdapter struct{ b AppSourceBridge }

func (a *appSourceAdapter) FetchFileFromRepo(ctx context.Context, tenantID, repoID, ref, path string) (ports.AppSourceFileResult, error) {
	return instrument.SpanResult(ctx, "deployment-orchestrator.adapter.fetch_repo_file", func(ctx context.Context) (ports.AppSourceFileResult, error) {
		c, sha, err := a.b.FetchFileFromRepo(ctx, tenantID, repoID, ref, path)
		return ports.AppSourceFileResult{Content: c, CommitSHA: sha}, err
	})
}

type appCatalogBridge struct {
	svc *service.DeploymentOrchestratorService
}

func (b *appCatalogBridge) GetApplicationSummary(ctx context.Context, tenantID, appID string) (AppCatalogSummary, bool, error) {
	app, err := b.svc.GetApplication(ctx, tenantID, appID)
	if err != nil {
		return AppCatalogSummary{}, false, nil
	}
	return AppCatalogSummary{ID: app.ID, Name: app.Name, DisplayName: app.DisplayName, Status: app.Status}, true, nil
}

func (b *appCatalogBridge) GetEnvironmentTarget(ctx context.Context, tenantID, appID, envName string) (string, string, string, bool, error) {
	envs, err := b.svc.ListAppEnvironments(ctx, tenantID, appID, 200, "")
	if err != nil {
		return "", "", "", false, err
	}
	for _, e := range envs {
		if e.Name != envName {
			continue
		}
		if e.Target.Type == "DOCKER" {
			return "DOCKER", e.Target.HostID, "", true, nil
		}
		return "KUBERNETES", e.Target.ClusterID, e.Target.Namespace, true, nil
	}
	return "", "", "", false, nil
}

type registryUsageBridge struct {
	svc *service.DeploymentOrchestratorService
}

func (r *registryUsageBridge) IsRegistryReferenced(ctx context.Context, tenantID, registryID string) (bool, error) {
	return r.svc.IsRegistryReferenced(ctx, tenantID, registryID)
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

func relayLifecycles(deps ModuleDeps) []kernel.Lifecycle {
	if deps.DB == nil || deps.Broker == nil {
		return nil
	}
	return []kernel.Lifecycle{messaging.NewOutboxRelay(deps.DB, deps.Broker, messaging.Outbox{
		Source: "deployment-orchestrator", ReadScope: queries.RelayReadScope, Select: queries.RelaySelect,
		ResetScope: queries.RelayResetScope, TenantScope: queries.RelayTenantScope, Mark: queries.RelayMark, Fail: queries.RelayFail,
	})}
}

func outcomeReaper(svc *service.DeploymentOrchestratorService, deps ModuleDeps, tcfg config.TemporalConfig) kernel.Lifecycle {
	reaper := lifecycle.NewOutcomeReaperLifecycle(svc, time.Duration(tcfg.OutcomeReaperIntervalSeconds)*time.Second, time.Duration(tcfg.FinalizeTimeoutSeconds)*time.Second)
	reaper.SetExclusive(db.NewExclusive(deps.DB, reaper.Name()))
	return reaper
}

func (m *DeploymentOrchestratorModule) Ownership() types.OwnershipSource { return m.svc }
