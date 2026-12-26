/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Mesh MODULE (V.3 role 15)

  - Assembles the cluster, telemetry and audit adapters, service and router from injected config.
  - Fails on incomplete mesh config; an unreachable cluster answers 503 at request time.
*/
package mesh

import (
	"cmp"
	"net/http"
	"time"

	restv1 "internal-developer-platform/src/features/mesh/internal/api/rest/v1"
	"internal-developer-platform/src/features/mesh/internal/contracts"
	"internal-developer-platform/src/features/mesh/internal/domain/rules"
	"internal-developer-platform/src/features/mesh/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/mesh/internal/service"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/kernel"
	k8s "k8s.io/client-go/kubernetes"

	k8sclient "internal-developer-platform/src/infra/clients/kubernetes"
)

var _ kernel.Module = (*MeshModule)(nil)

type ModuleDeps struct {
	Config                *config.AppConfig
	ResilienceCfg         resilience.ResilienceConfig
	Clientset             k8s.Interface
	RBACMiddleware        *middleware.RBACMiddleware
	IdempotencyMiddleware *middleware.IdempotencyMiddleware
}

type MeshModule struct {
	router *restv1.MeshRouter
}

func BuildModule(deps ModuleDeps) (*MeshModule, error) {
	cfg := deps.Config.Mesh
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	timeout := time.Duration(cfg.RequestTimeoutSeconds) * time.Second
	url := cmp.Or(deps.Config.CentralizedObservability.PrometheusURL, deps.Config.Observability.PrometheusURL)
	telemetry, err := adapters.NewPrometheusTelemetryAdapter(
		adapters.PrometheusOptions{URL: url, Timeout: timeout, MaxResponseBytes: cfg.MaxResponseBytes},
		integration(deps.ResilienceCfg, contracts.IntegrationPrometheus))
	if err != nil {
		return nil, err
	}
	dyn, err := k8sclient.NewDynamicClientFromConfig(deps.Config.Kubernetes.KubeconfigPath, deps.Config.Kubernetes.Endpoint)
	if err != nil {
		dyn = nil
	}
	cluster := adapters.NewKubernetesClusterAdapter(deps.Clientset, dyn, integration(deps.ResilienceCfg, contracts.IntegrationKubernetes),
		adapters.ClusterOptions{ProxyContainer: cfg.ProxyContainerName, MaxItems: cfg.MaxItems, Timeout: timeout})
	svc := service.NewMeshService(cluster, telemetry, adapters.LogAuditAdapter{}, settings(deps.Config))
	router := restv1.NewMeshRouter(restv1.NewMeshHandler(svc), deps.RBACMiddleware, deps.IdempotencyMiddleware)
	return &MeshModule{router: router}, nil
}

func integration(base resilience.ResilienceConfig, id string) resilience.ResilienceConfig {
	base.IntegrationID, base.KillSwitchKey, base.Provider = id, id, id
	return base
}

func settings(app *config.AppConfig) service.Settings {
	cfg := app.Mesh
	return service.Settings{
		ClusterIDs: cfg.ClusterIDs, ControlPlaneNamespace: cfg.ControlPlaneNamespace,
		ControlPlaneSelector: cfg.ControlPlaneSelector, GatewaySelector: cfg.GatewaySelector,
		ClusterDomain: cfg.ClusterDomain, DefaultWindowSeconds: cfg.DefaultWindowSeconds, MaxWindowSeconds: cfg.MaxWindowSeconds,
		Policy: rules.Policy{
			InjectionKey: cfg.InjectionLabelKey, InjectionValue: cfg.InjectionLabelValue,

			TenantLabelKey: app.Kubernetes.ClusterInfo.TenantLabelKey, Environment: app.Environment,
			Protected: cfg.ProtectedNamespaces, ApprovalEnvironments: cfg.ApprovalEnvironments,
		},
	}
}

func (m *MeshModule) Name() string                         { return "mesh" }
func (m *MeshModule) Routes() []kernel.Route               { return nil }
func (m *MeshModule) EventHandlers() []kernel.EventHandler { return nil }
func (m *MeshModule) Lifecycles() []kernel.Lifecycle       { return nil }
func (m *MeshModule) Provides() []string                   { return nil }

func (m *MeshModule) RegisterRoutes(mux *http.ServeMux) {
	m.router.RegisterRoutes(mux)
}
