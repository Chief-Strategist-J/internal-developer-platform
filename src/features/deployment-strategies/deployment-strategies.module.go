/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT STRATEGIES MODULE (V.3 role 15, X-05, I-03, I-06, I-47)

 1. Purpose:
    - Module composition root assembling real production adapters (Kubernetes dynamic/core + Prometheus HTTP),
      or fail-closed safeguards when a dependency is unconfigured.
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
	k8sclient "internal-developer-platform/src/infra/clients/kubernetes"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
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
	}, found, instrument.FromExternal(err)
}

type DeploymentStrategiesModule struct {
	svc      *service.DeploymentStrategiesService
	rollouts *service.AppRolloutService
	router   *restv1.DeploymentStrategiesRouter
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
	rollouts := buildAppRollouts(deps, svc, traffic)
	canary, hasCanary := orchestrator.(ports.CanaryProvisionerPort)
	subsets, hasSubsets := traffic.(ports.SubsetTrafficPort)
	if hasCanary && hasSubsets {
		svc.SetCanaryProvisioner(canary, subsets)
	}
	router.SetAppRollouts(restv1.NewAppRolloutHandler(rollouts))
	return &DeploymentStrategiesModule{svc: svc, rollouts: rollouts, router: router}
}

func buildAppRollouts(deps ModuleDeps, svc *service.DeploymentStrategiesService, traffic ports.TrafficPort) *service.AppRolloutService {
	var guard contracts.MeshGuard
	var clusters []string
	if cfg := deps.Config; cfg != nil {
		guard = contracts.MeshGuard{
			TenantLabelKey: cfg.Kubernetes.ClusterInfo.TenantLabelKey,
			Protected:      cfg.Mesh.ProtectedNamespaces, ClusterDomain: cfg.Mesh.ClusterDomain,
		}
		clusters = cfg.Mesh.ClusterIDs
	}
	if mesh, ok := traffic.(*adapters.MeshTrafficAdapter); ok {
		mesh.SetGuard(guard)
	}
	subsets, ok := traffic.(ports.SubsetTrafficPort)
	if !ok {
		subsets = adapters.NewFailClosedDeliveryAdapter("subset traffic unavailable: fail-closed")
	}
	repo := adapters.NewPostgresRepositoryAdapter(deps.DB)
	return service.NewAppRolloutService(svc, repo, subsets, clusters)
}

func resolveRepository(deps ModuleDeps) ports.RepositoryPort {
	return adapters.NewPostgresRepositoryAdapter(deps.DB)
}

func resolveCanaryPolicy(cfg *config.AppConfig) contracts.CanaryPolicyConfig {
	policy := contracts.CanaryPolicyConfig{}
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
		if err != nil {
			warnWiring("kubernetes clients unavailable", err)
		} else {
			mesh, meshErr := adapters.NewMeshTrafficAdapter(dynClient, "default", resCfg)
			if meshErr == nil {
				if !cfg.FeatureFlags.EnableMeshRouting {
					mesh.SetDisabled(true)
				}
				if !cfg.FeatureFlags.EnableCanaryRollouts {
					return mesh, adapters.NewFailClosedDeliveryAdapter("canary rollouts disabled in configuration: fail-closed")
				}
				return mesh, adapters.NewCanaryWorkloadAdapter(kubeClient, dynClient)
			}
			warnWiring("delivery adapters unavailable", meshErr)
		}
		if isProd {
			fc := adapters.NewFailClosedDeliveryAdapter("kubernetes control-plane clients unavailable in production: fail-closed")
			return fc, fc
		}
	}
	fc := adapters.NewFailClosedDeliveryAdapter("canary rollouts or mesh routing disabled in configuration: fail-closed")
	return fc, fc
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
		warnWiring("prometheus adapter unavailable", err)
		if isProd {
			return adapters.NewFailClosedDeliveryAdapter("prometheus adapter initialization failed in production: fail-closed")
		}
	}
	return adapters.NewFailClosedDeliveryAdapter("prometheus url unconfigured: fail-closed")
}

func warnWiring(message string, err error) {
	instrument.Log(context.Background(), observability.LogLevelWarn, message, observability.String("error", err.Error()))
}

func buildKubeClients(kubeconfigPath, masterURL string) (kubernetes.Interface, dynamic.Interface, error) {
	var restCfg *rest.Config
	var err error
	masterURL = k8sclient.ServerOverride(masterURL)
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
		if appErr, ok := errors.AsApplicationError(err); ok && appErr.StatusCode == http.StatusNotFound {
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

type rolloutHostProvider struct {
	svc *service.AppRolloutService
}

func (p *rolloutHostProvider) HostOwnedByRollout(ctx context.Context, tenantID, namespace, host string) (bool, error) {
	return p.svc.HostOwned(ctx, ports.RolloutTarget{TenantID: tenantID, Namespace: namespace, WorkloadID: host})
}

func (m *DeploymentStrategiesModule) SetAppDirectory(apps AppDirectory) {
	m.rollouts.SetAppDirectory(apps)
}

func (m *DeploymentStrategiesModule) RolloutHosts() RolloutHostProvider {
	return &rolloutHostProvider{svc: m.rollouts}
}

func (m *DeploymentStrategiesModule) PlanLookup() PlanLookupProvider {
	return &planLookupProvider{svc: m.svc}
}

// DeployRollout describes a deploy that must go out progressively under a rollout plan.
type DeployRollout struct {
	TenantID, PlanID, DeployRunID, Namespace, Environment, Workload, Image, Manifest string
}

func (m *DeploymentStrategiesModule) StartDeployRollout(ctx context.Context, in DeployRollout) error {
	return m.svc.StartDeployRollout(ctx, contracts.StartRolloutInput{
		TenantID: in.TenantID, PlanID: in.PlanID, DeployRunID: in.DeployRunID, WorkloadID: in.Workload, TargetImage: in.Image,
		Namespace: in.Namespace, Environment: in.Environment, Manifest: in.Manifest, CorrelationID: in.DeployRunID,
	})
}

func (m *DeploymentStrategiesModule) StopDeployRollout(ctx context.Context, tenantID, namespace, workload, reason string) error {
	return m.svc.StopActiveRollout(ctx, tenantID, namespace, workload, reason)
}

func (m *DeploymentStrategiesModule) BridgeProvider() StrategiesBridgeProvider {
	return &strategiesBridgeProvider{svc: m.svc}
}

type strategiesBridgeProvider struct {
	svc *service.DeploymentStrategiesService
}

func (p *strategiesBridgeProvider) CheckRolloutPlanExists(ctx context.Context, tenantID, planID string) (bool, error) {
	plan, err := p.svc.GetPlan(ctx, tenantID, planID)
	if errors.IsNotFoundError(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return plan != nil, nil
}
