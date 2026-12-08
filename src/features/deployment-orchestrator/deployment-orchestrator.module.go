/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR MODULE (V.3 role 15, X-05)

 1. Role:
    - Assembles DeploymentOrchestratorService with Postgres/memory store, security/policy
      bridge adapters, live Kubernetes rollout adapter, and REST router, satisfying kernel.Module.
 2. Invariants:
    - Zero goroutines or tickers in constructors (G-11); zero inline comments below header.
*/
package deploymentorchestrator

import (
	"context"
	"database/sql"
	"net/http"
	"strings"

	restv1 "internal-developer-platform/src/features/deployment-orchestrator/internal/api/rest/v1"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/infrastructure/ports"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/service"
	k8sclient "internal-developer-platform/src/infra/clients/kubernetes"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/kernel"
)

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
}

type DeploymentOrchestratorModule struct {
	svc    *service.DeploymentOrchestratorService
	router *restv1.DeploymentOrchestratorRouter
	routes []kernel.Route
}

func BuildModule(deps ModuleDeps) *DeploymentOrchestratorModule {
	repo := resolveOrchestratorRepo(deps)
	secFn := buildSecurityGateFn(deps.SecurityGate)
	polFn := buildPolicyGateFn(deps.PolicyGate)
	rollout := resolveRolloutExecutor(deps)
	preFn, postFn := buildEcosystemHookFns(deps.Ecosystem)
	ecoAdapter := adapters.NewEcosystemBridgeAdapter(preFn, postFn)
	gateRunner := adapters.NewParallelGateRunnerAdapter(
		adapters.NewSecurityGateBridgeAdapter(secFn),
		adapters.NewPolicyGateBridgeAdapter(polFn),
		ecoAdapter,
	)
	if idFn := buildIdentityGateFn(deps.IdentityGate); idFn != nil {
		gateRunner.WithIdentityGate(adapters.NewIdentityGateBridgeAdapter(idFn))
	}
	svc := service.NewDeploymentOrchestratorService(repo, gateRunner, ecoAdapter, rollout)
	router := restv1.NewDeploymentOrchestratorRouter(restv1.NewDeploymentOrchestratorHandler(svc), deps.RBACMiddleware, deps.IdempotencyMiddleware)
	return &DeploymentOrchestratorModule{svc: svc, router: router, routes: router.KernelRoutes()}
}

func resolveOrchestratorRepo(deps ModuleDeps) ports.OrchestratorRepositoryPort {
	if deps.DB != nil {
		return adapters.NewPostgresOrchestratorRepository(deps.DB)
	}
	return adapters.NewMemoryOrchestratorRepository()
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

func resolveRolloutExecutor(deps ModuleDeps) ports.RolloutExecutorPort {
	if deps.RolloutExecutor != nil {
		return deps.RolloutExecutor
	}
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
	return adapters.NewLiveKubernetesRolloutAdapter(kubeClient)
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
func (m *DeploymentOrchestratorModule) Lifecycles() []kernel.Lifecycle       { return nil }
func (m *DeploymentOrchestratorModule) Provides() []string                   { return []string{"deployment-orchestrator"} }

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
