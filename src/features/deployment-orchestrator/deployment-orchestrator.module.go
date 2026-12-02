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
	var repo ports.OrchestratorRepositoryPort
	if deps.DB != nil {
		repo = adapters.NewPostgresOrchestratorRepository(deps.DB)
	} else {
		repo = adapters.NewMemoryOrchestratorRepository()
	}

	var secFn adapters.SecurityCheckFunc
	if deps.SecurityGate != nil {
		secFn = func(ctx context.Context, req contracts.DeployRequest) (bool, string, error) {
			res, err := deps.SecurityGate.AssessWorkloadImage(ctx, SecurityGateRequest{
				TenantID:        req.TenantID,
				Namespace:       req.Namespace,
				ImageRepository: req.ImageRepository,
				ImageDigest:     req.ImageDigest,
			})
			return res.Admitted, res.BlockReason, err
		}
	}

	var polFn adapters.PolicyCheckFunc
	if deps.PolicyGate != nil {
		polFn = func(ctx context.Context, req contracts.DeployRequest) (bool, string, error) {
			res, err := deps.PolicyGate.CheckWorkloadPolicy(ctx, PolicyGateRequest{
				TenantID:     req.TenantID,
				Namespace:    req.Namespace,
				WorkloadName: req.ServiceName,
			})
			return res.Allowed, res.BlockReason, err
		}
	}

	rollout := deps.RolloutExecutor
	if rollout == nil {
		kubeClient := deps.KubeClient
		if kubeClient == nil && deps.Config != nil {
			masterURL := deps.Config.Kubernetes.Endpoint
			if deps.Config.Kubernetes.KubeconfigPath != "" ||
				masterURL == "https://k8s-api.internal:6443" ||
				masterURL == "https://kubernetes.default.svc:443" {
				masterURL = ""
			}
			if realClient, err := k8sclient.NewKubernetesClientFromConfig(
				deps.Config.Kubernetes.KubeconfigPath,
				masterURL,
				deps.ResilienceCfg,
			); err == nil {
				kubeClient = realClient
			}
		}
		rollout = adapters.NewLiveKubernetesRolloutAdapter(kubeClient)
	}

	var preFn adapters.PreDeployHookFunc
	var postFn adapters.PostDeployHookFunc
	if deps.Ecosystem != nil {
		preFn = func(ctx context.Context, runID string, req contracts.DeployRequest) ([]contracts.StageResult, string, error) {
			reports, reason, err := deps.Ecosystem.EvaluatePreDeployGovernance(ctx, EcosystemRequest{
				TenantID:    req.TenantID,
				Namespace:   req.Namespace,
				ServiceName: req.ServiceName,
				Environment: req.Environment,
				Replicas:    int32(req.Replicas),
				RunID:       runID,
			})
			return mapReportsToStages(reports), reason, err
		}
		postFn = func(ctx context.Context, runID string, req contracts.DeployRequest) ([]contracts.StageResult, error) {
			reports, err := deps.Ecosystem.EvaluatePostDeployGovernance(ctx, EcosystemRequest{
				TenantID:    req.TenantID,
				Namespace:   req.Namespace,
				ServiceName: req.ServiceName,
				Environment: req.Environment,
				Replicas:    int32(req.Replicas),
				RunID:       runID,
			})
			return mapReportsToStages(reports), err
		}
	}

	ecoAdapter := adapters.NewEcosystemBridgeAdapter(preFn, postFn)
	gateRunner := adapters.NewParallelGateRunnerAdapter(
		adapters.NewSecurityGateBridgeAdapter(secFn),
		adapters.NewPolicyGateBridgeAdapter(polFn),
		ecoAdapter,
	)
	if deps.IdentityGate != nil {
		idFn := func(ctx context.Context, req contracts.DeployRequest) (bool, string, error) {
			res, err := deps.IdentityGate.VerifyCallerAuthorization(ctx, IdentityGateRequest{
				TenantID:          req.TenantID,
				SessionID:         req.SessionID,
				Environment:       req.Environment,
				ServiceName:       req.ServiceName,
				RepositoryID:      req.RepositoryID,
				Ref:               req.Ref,
				AgentID:           req.AgentID,
				DelegatingSubject: req.DelegatingSubject,
			})
			return res.Allowed, res.DenyReason, err
		}
		gateRunner.WithIdentityGate(adapters.NewIdentityGateBridgeAdapter(idFn))
	}

	svc := service.NewDeploymentOrchestratorService(
		repo,
		gateRunner,
		ecoAdapter,
		rollout,
	)
	handler := restv1.NewDeploymentOrchestratorHandler(svc)
	router := restv1.NewDeploymentOrchestratorRouter(handler, deps.RBACMiddleware, deps.IdempotencyMiddleware)
	return &DeploymentOrchestratorModule{
		svc:    svc,
		router: router,
		routes: router.KernelRoutes(),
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
