/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT STRATEGIES MODULE (V.3 role 15, X-05, I-03, I-06, I-47)

 1. Purpose:
    - Module composition root assembling real production adapters (Kubernetes dynamic/core + Prometheus HTTP),
      fail-closed production safeguards, or conformance-verified dev/sandbox fakes.
    - Conforms to shared kernel.Module interface.
 2. Invariants:
    - Zero goroutines, tickers, or connections started in BuildModule (G-11).
    - Zero internal services or ports exported outside the feature boundary (X-05).
    - Zero inline comments below header.
*/

package deploymentstrategies

import (
	"context"
	"database/sql"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	"k8s.io/client-go/util/homedir"

	restv1 "internal-developer-platform/src/features/deployment-strategies/internal/api/rest/v1"
	"internal-developer-platform/src/features/deployment-strategies/internal/contracts"
	"internal-developer-platform/src/features/deployment-strategies/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/deployment-strategies/internal/infrastructure/ports"
	"internal-developer-platform/src/features/deployment-strategies/internal/service"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel"
)

type ModuleDeps struct {
	DB                    *sql.DB
	Config                *config.AppConfig
	ResilienceCfg         resilience.ResilienceConfig
	RBACMiddleware        *middleware.RBACMiddleware
	IdempotencyMiddleware *middleware.IdempotencyMiddleware
	DRGuard               DRGuardBridge
	DeployRuns            DeployRunBridge
}

type deployRunLookup struct {
	bridge DeployRunBridge
}

func (l *deployRunLookup) GetRunSummary(ctx context.Context, tenantID, runID string) (contracts.DeployRunSummary, bool, error) {
	run, found, err := l.bridge.GetRun(ctx, tenantID, runID)
	return contracts.DeployRunSummary{
		RunID: run.RunID, ServiceName: run.ServiceName, Environment: run.Environment, Namespace: run.Namespace,
		ImageRepository: run.ImageRepository, ImageDigest: run.ImageDigest, CommitSHA: run.CommitSHA, Status: run.Status,
	}, found, err
}

type DeploymentStrategiesModule struct {
	svc    *service.DeploymentStrategiesService
	router *restv1.DeploymentStrategiesRouter
	routes []kernel.Route
}

func BuildModule(deps ModuleDeps) *DeploymentStrategiesModule {
	repo := resolveRepository(deps)
	resCfg := deps.ResilienceCfg
	if resCfg.MaxRetries == 0 && resCfg.ConnectTimeout == 0 {
		resCfg = resilience.DefaultResilienceConfig()
	}
	isProd := deps.Config != nil && strings.EqualFold(deps.Config.Environment, "production")
	traffic, orchestrator := wireControlPlaneAdapters(deps.Config, resCfg, isProd)
	analysis := wireAnalysisAdapter(deps.Config, resCfg, isProd)

	svc := service.NewDeploymentStrategiesService(repo, traffic, orchestrator, analysis, deps.DRGuard)
	svc.SetCanaryPolicy(resolveCanaryPolicy(deps.Config))
	if deps.DeployRuns != nil {
		svc.SetDeployRunLookup(&deployRunLookup{bridge: deps.DeployRuns})
	}
	handler := restv1.NewDeploymentStrategiesHandler(svc)
	router := restv1.NewDeploymentStrategiesRouter(handler, deps.RBACMiddleware, deps.IdempotencyMiddleware)
	return &DeploymentStrategiesModule{svc: svc, router: router, routes: router.KernelRoutes()}
}

func resolveRepository(deps ModuleDeps) ports.RepositoryPort {
	if deps.DB != nil {
		return adapters.NewPostgresRepositoryAdapter(deps.DB)
	}
	return adapters.NewMemoryRepositoryAdapter()
}

func resolveCanaryPolicy(cfg *config.AppConfig) contracts.CanaryPolicyConfig {
	policy := contracts.CanaryPolicyConfig{MinSamples: 1}
	if cfg == nil {
		return policy
	}
	if cfg.Server.DrainDeadlineSeconds > 0 {
		policy.AbortDrain = time.Duration(cfg.Server.DrainDeadlineSeconds) * time.Second
	}
	if cfg.Server.ShutdownDeadlineSeconds > 0 {
		policy.AbortMax = time.Duration(cfg.Server.ShutdownDeadlineSeconds) * time.Second
	}
	return policy
}

func wireControlPlaneAdapters(cfg *config.AppConfig, resCfg resilience.ResilienceConfig, isProd bool) (ports.TrafficPort, ports.OrchestratorPort) {
	if cfg != nil && (cfg.FeatureFlags.EnableCanaryRollouts || cfg.FeatureFlags.EnableMeshRouting) {
		kubeClient, dynClient, err := buildKubeClients(cfg.Kubernetes.KubeconfigPath, cfg.Kubernetes.Endpoint)
		if err == nil {
			mesh, meshErr := adapters.NewMeshTrafficAdapter(dynClient, "default", resCfg)
			argo, argoErr := adapters.NewArgoRolloutsAdapter(kubeClient, dynClient, "default", resCfg)
			if meshErr == nil && argoErr == nil {
				if !cfg.FeatureFlags.EnableMeshRouting {
					mesh.SetDisabled(true)
				}
				if !cfg.FeatureFlags.EnableCanaryRollouts {
					argo.SetDisabled(true)
				}
				return mesh, argo
			}
		}
		if isProd {
			fc := adapters.NewFailClosedDeliveryAdapter("kubernetes control-plane clients unavailable in production: fail-closed")
			return fc, fc
		}
	}
	if isProd {
		fc := adapters.NewFailClosedDeliveryAdapter("canary rollouts or mesh routing disabled in production configuration: fail-closed")
		return fc, fc
	}
	return adapters.NewFakeTrafficAdapter(), adapters.NewFakeOrchestratorAdapter()
}

func wireAnalysisAdapter(cfg *config.AppConfig, resCfg resilience.ResilienceConfig, isProd bool) ports.AnalysisPort {
	if cfg != nil && strings.TrimSpace(cfg.Observability.PrometheusURL) != "" {
		prom, err := adapters.NewPrometheusAnalysisAdapter(adapters.PrometheusAdapterConfig{
			BaseURL: cfg.Observability.PrometheusURL,
			Timeout: 5 * time.Second,
			RPS:     20,
			Burst:   20,
		}, resCfg)
		if err == nil {
			return prom
		}
		if isProd {
			return adapters.NewFailClosedDeliveryAdapter("prometheus adapter initialization failed in production: fail-closed")
		}
	}
	if isProd {
		return adapters.NewFailClosedDeliveryAdapter("prometheus url unconfigured in production: fail-closed")
	}
	return adapters.NewFakeAnalysisAdapter()
}

func buildKubeClients(kubeconfigPath, masterURL string) (kubernetes.Interface, dynamic.Interface, error) {
	var restCfg *rest.Config
	var err error
	if strings.TrimSpace(kubeconfigPath) != "" {
		restCfg, err = clientcmd.BuildConfigFromFlags(masterURL, kubeconfigPath)
	} else {
		restCfg, err = rest.InClusterConfig()
		if err != nil {
			if home := homedir.HomeDir(); home != "" {
				defaultPath := filepath.Join(home, ".kube", "config")
				restCfg, err = clientcmd.BuildConfigFromFlags(masterURL, defaultPath)
			}
		}
	}
	if err != nil {
		return nil, nil, err
	}
	kubeClient, err := kubernetes.NewForConfig(restCfg)
	if err != nil {
		return nil, nil, err
	}
	dynClient, err := dynamic.NewForConfig(restCfg)
	if err != nil {
		return nil, nil, err
	}
	return kubeClient, dynClient, nil
}

func (m *DeploymentStrategiesModule) Name() string {
	return "deployment-strategies"
}

func (m *DeploymentStrategiesModule) Routes() []kernel.Route {
	return m.routes
}

func (m *DeploymentStrategiesModule) EventHandlers() []kernel.EventHandler {
	return nil
}

func (m *DeploymentStrategiesModule) Lifecycles() []kernel.Lifecycle {
	return nil
}

func (m *DeploymentStrategiesModule) Provides() []string {
	return []string{"progressive-delivery", "canary-rollout", "mesh-traffic"}
}

func (m *DeploymentStrategiesModule) RegisterRoutes(mux *http.ServeMux) {
	if m.router != nil {
		m.router.RegisterRoutes(mux)
	}
}

type planLookupProvider struct {
	svc *service.DeploymentStrategiesService
}

func (p *planLookupProvider) GetPlanSummary(ctx context.Context, tenantID, planID string) (PlanSummary, bool, error) {
	plan, err := p.svc.GetPlan(ctx, tenantID, planID)
	if err != nil {
		if appErr, ok := err.(*errors.ApplicationError); ok && appErr.StatusCode == http.StatusNotFound {
			return PlanSummary{}, false, nil
		}
		return PlanSummary{}, false, err
	}
	key, replicas, err := p.svc.PlanDefaults(ctx, plan.StrategyType)
	if err != nil {
		return PlanSummary{}, false, err
	}
	return PlanSummary{ID: plan.ID, Name: plan.Name, StrategyType: string(plan.StrategyType), Strategy: key, Replicas: replicas}, true, nil
}

func (m *DeploymentStrategiesModule) PlanLookup() PlanLookupProvider {
	return &planLookupProvider{svc: m.svc}
}

func (m *DeploymentStrategiesModule) BridgeProvider() StrategiesBridgeProvider {
	return &strategiesBridgeProvider{svc: m.svc}
}

type strategiesBridgeProvider struct {
	svc *service.DeploymentStrategiesService
}

func (p *strategiesBridgeProvider) CheckRolloutPlanExists(ctx context.Context, tenantID, planID string) (bool, error) {
	plan, err := p.svc.GetPlan(ctx, tenantID, planID)
	if err != nil || plan == nil {
		return false, nil
	}
	return true, nil
}
