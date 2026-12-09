/*
ALGORITHM & ARCHITECTURE BLUEPRINT: AUTOMATED ROLLBACK MODULE COMPOSITION ROOT (V.3 role 15, L-02, G-11)

1. Purpose:
   - Assembles AutomatedRollbackService, PostgreSQL/memory repository, control-plane or fail-closed adapters,
     and REST v1 router implementing kernel.Module.
2. Invariants:
   - Zero goroutines, tickers, or connections started inside BuildModule (G-11).
   - Zero inline comments below this header.
*/

package automatedrollback

import (
	"context"
	"database/sql"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	"k8s.io/client-go/util/homedir"

	restv1 "internal-developer-platform/src/features/automated-rollback/internal/api/rest/v1"
	"internal-developer-platform/src/features/automated-rollback/internal/contracts"
	"internal-developer-platform/src/features/automated-rollback/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/automated-rollback/internal/infrastructure/ports"
	"internal-developer-platform/src/features/automated-rollback/internal/service"
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/kernel"
)

type ModuleDeps struct {
	DB                    *sql.DB
	Config                *config.AppConfig
	RBACMiddleware        *middleware.RBACMiddleware
	IdempotencyMiddleware *middleware.IdempotencyMiddleware
}

type AutomatedRollbackModule struct {
	svc    *service.AutomatedRollbackService
	router *restv1.AutomatedRollbackRouter
	routes []kernel.Route
}

func BuildModule(deps ModuleDeps) *AutomatedRollbackModule {
	repo := resolveRepository(deps.DB)
	rollout, gitops, gitrev, signals := resolveControlPlanePorts(deps.Config)
	svc := service.NewAutomatedRollbackService(service.ServiceDeps{
		Repo: repo, Rollout: rollout, GitOps: gitops, GitRevert: gitrev, Signals: signals,
		Policy: policyFromConfig(deps.Config),
	})
	handler := restv1.NewAutomatedRollbackHandler(svc)
	router := restv1.NewAutomatedRollbackRouter(handler, deps.RBACMiddleware, deps.IdempotencyMiddleware)
	return &AutomatedRollbackModule{svc: svc, router: router, routes: router.KernelRoutes()}
}

func resolveRepository(dbPool *sql.DB) ports.RepositoryPort {
	if dbPool != nil {
		return adapters.NewPostgresRepositoryAdapter(dbPool)
	}
	return adapters.NewMemoryRepositoryAdapter()
}

func seconds(n int) time.Duration {
	return time.Duration(n) * time.Second
}

func policyFromConfig(cfg *config.AppConfig) contracts.RollbackPolicyConfig {
	if cfg == nil {
		return contracts.RollbackPolicyConfig{}
	}
	rb := cfg.Rollback
	return contracts.RollbackPolicyConfig{
		ErrDelta: rb.ErrDelta, LatRatio: rb.LatRatio, MinSample: rb.MinSample, ConsecutiveErrMax: rb.ConsecutiveErrMax,
		DrainDuration: seconds(rb.DrainSeconds), QuarantineTTL: seconds(rb.QuarantineSeconds),
		GitSyncWindow: seconds(rb.GitSyncSeconds), BreakerWindow: seconds(rb.BreakerWindowSeconds),
		MaxPerWindow: rb.MaxPerWindow, RollbackWindow: rb.RollbackWindow, InconclusiveMax: seconds(rb.InconclusiveMaxSeconds),
	}
}

func resolveControlPlanePorts(cfg *config.AppConfig) (ports.RolloutPort, ports.GitOpsPort, ports.GitRevertPort, ports.SignalsPort) {
	isProd := cfg != nil && strings.EqualFold(cfg.Environment, "production")
	if cfg != nil && cfg.FeatureFlags.EnableCanaryRollouts {
		dyn, err := buildDynamicClient(cfg.Kubernetes.KubeconfigPath, cfg.Kubernetes.Endpoint)
		if err == nil {
			return resolveLivePorts(cfg, dyn, isProd)
		}
		if isProd {
			fc := adapters.NewFailClosedAdapter("automated-rollback kubernetes client unavailable in production: fail-closed")
			return fc, fc, fc, fc
		}
	}
	if isProd {
		fc := adapters.NewFailClosedAdapter("automated-rollback disabled in production configuration: fail-closed")
		return fc, fc, fc, fc
	}
	fk := adapters.NewFakeControlPlaneAdapter()
	return fk, fk, fk, fk
}

func resolveLivePorts(cfg *config.AppConfig, dyn dynamic.Interface, isProd bool) (ports.RolloutPort, ports.GitOpsPort, ports.GitRevertPort, ports.SignalsPort) {
	rb := cfg.Rollback
	return resolveRolloutPort(dyn, rb.Namespace, seconds(rb.DrainSeconds)),
		resolveGitOpsPort(cfg.ArgoCD, rb.ArgoCDTimeoutSeconds),
		resolveGitRevertPort(cfg.GitRevert, rb.GitRevertTimeoutSeconds),
		resolveSignalsPort(cfg.Observability.PrometheusURL, rb.PrometheusTimeoutSeconds, isProd)
}

func unconfiguredPort(what string) *adapters.FailClosedAdapter {
	return adapters.NewFailClosedAdapter("automated-rollback " + what + " unconfigured: fail-closed")
}

func resolveRolloutPort(dyn dynamic.Interface, namespace string, drain time.Duration) ports.RolloutPort {
	if drain <= 0 {
		return unconfiguredPort("rollout drain window")
	}
	return adapters.NewK8sArgoRolloutsAdapter(dyn, namespace, drain)
}

func resolveGitOpsPort(argo config.ArgoCDConfig, timeoutSeconds int) ports.GitOpsPort {
	if strings.TrimSpace(argo.Endpoint) == "" || timeoutSeconds <= 0 {
		return unconfiguredPort("argocd endpoint or timeout")
	}
	return adapters.NewHTTPArgoCDGitOpsAdapter(argo.Endpoint, argo.Token, seconds(timeoutSeconds))
}

func resolveGitRevertPort(gr config.GitRevertConfig, timeoutSeconds int) ports.GitRevertPort {
	if strings.TrimSpace(gr.Endpoint) == "" || strings.TrimSpace(gr.Token) == "" || strings.TrimSpace(gr.Repository) == "" || strings.TrimSpace(gr.BaseBranch) == "" || timeoutSeconds <= 0 {
		return unconfiguredPort("git revert provider (endpoint, token, repository, base branch, timeout)")
	}
	return adapters.NewHTTPGitRevertAdapter(gr.Endpoint, gr.Token, gr.Repository, gr.BaseBranch, seconds(timeoutSeconds))
}

func resolveSignalsPort(promURL string, timeoutSeconds int, isProd bool) ports.SignalsPort {
	if strings.TrimSpace(promURL) != "" && timeoutSeconds > 0 {
		return adapters.NewHTTPPrometheusSignalsAdapter(promURL, seconds(timeoutSeconds))
	}
	if isProd || strings.TrimSpace(promURL) != "" {
		return unconfiguredPort("prometheus url or timeout")
	}
	return adapters.NewFakeControlPlaneAdapter()
}

func buildDynamicClient(kubeconfigPath, endpoint string) (dynamic.Interface, error) {
	var restCfg *rest.Config
	var err error
	if kubeconfigPath != "" {
		restCfg, err = clientcmd.BuildConfigFromFlags("", kubeconfigPath)
	} else if endpoint != "" {
		restCfg = &rest.Config{Host: endpoint}
	} else if home := homedir.HomeDir(); home != "" {
		restCfg, err = clientcmd.BuildConfigFromFlags("", filepath.Join(home, ".kube", "config"))
	} else {
		restCfg, err = rest.InClusterConfig()
	}
	if err != nil {
		return nil, err
	}
	return dynamic.NewForConfig(restCfg)
}

func (m *AutomatedRollbackModule) RegisterRoutes(mux *http.ServeMux) {
	m.router.RegisterRoutes(mux)
}

func (m *AutomatedRollbackModule) Name() string {
	return "automated-rollback"
}

func (m *AutomatedRollbackModule) Routes() []kernel.Route {
	return m.routes
}

func (m *AutomatedRollbackModule) Lifecycles() []kernel.Lifecycle {
	return nil
}

type rollbackBridgeProvider struct {
	svc *service.AutomatedRollbackService
}

func (p *rollbackBridgeProvider) CheckReleaseAllowed(ctx context.Context, tenantID, serviceName, targetSHA string) (bool, string, error) {
	dec, err := p.svc.CheckFreezeGate(ctx, contracts.PreflightInput{
		TenantID: tenantID, ServiceName: serviceName, TargetSHA: targetSHA,
	})
	if err != nil {
		return false, "", err
	}
	if !dec.Allowed && len(dec.Reasons) > 0 {
		return false, dec.Reasons[0], nil
	}
	return dec.Allowed, "no active rollback freeze or open breaker", nil
}

func (m *AutomatedRollbackModule) BridgeProvider() RollbackBridgeProvider {
	return &rollbackBridgeProvider{svc: m.svc}
}

func (m *AutomatedRollbackModule) EventHandlers() []kernel.EventHandler {
	return nil
}

func (m *AutomatedRollbackModule) Provides() []string {
	return []string{"automated-rollback"}
}
