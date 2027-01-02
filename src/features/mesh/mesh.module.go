/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Mesh MODULE (V.3 role 15)

  - Assembles the cluster, telemetry and audit adapters, service and router from injected config.
  - Fails on incomplete mesh config; an unreachable cluster answers 503 at request time.
*/
package mesh

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"internal-developer-platform/src/features/mesh/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/messaging"
	"net/http"

	restv1 "internal-developer-platform/src/features/mesh/internal/api/rest/v1"
	"internal-developer-platform/src/features/mesh/internal/contracts"
	"internal-developer-platform/src/features/mesh/internal/domain/rules"
	"internal-developer-platform/src/features/mesh/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/mesh/internal/infrastructure/ports"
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
	DB                    *sql.DB
	Config                *config.AppConfig
	ResilienceCfg         resilience.ResilienceConfig
	Clientset             k8s.Interface
	RBACMiddleware        *middleware.RBACMiddleware
	IdempotencyMiddleware *middleware.IdempotencyMiddleware
	Broker                *messaging.Publisher
}

type MeshModule struct {
	router  *restv1.MeshRouter
	service *service.MeshService
	relays  []kernel.Lifecycle
}

func BuildModule(deps ModuleDeps) (*MeshModule, error) {
	if err := deps.Config.Mesh.Validate(); err != nil {
		return nil, err
	}
	if deps.DB == nil {
		return nil, errors.New("mesh requires a database")
	}
	store := adapters.NewPostgresRepositoryAdapter(deps.DB)
	telemetry, err := buildTelemetry(deps, store)
	if err != nil {
		return nil, err
	}
	svc := service.NewMeshService(buildCluster(deps, store), telemetry, store, settings(deps.Config))
	router := restv1.NewMeshRouter(restv1.NewMeshHandler(svc), deps.RBACMiddleware, deps.IdempotencyMiddleware)
	m := &MeshModule{router: router, service: svc}
	if deps.Broker != nil {
		m.relays = []kernel.Lifecycle{messaging.NewOutboxRelay(deps.DB, deps.Broker, messaging.Outbox{
			Source: "mesh", ReadScope: queries.RelayReadScope, Select: queries.RelaySelect,
			ResetScope: queries.RelayResetScope, TenantScope: queries.RelayTenantScope, Mark: queries.RelayMark, Fail: queries.RelayFail,
		})}
	}
	return m, nil
}

func buildTelemetry(deps ModuleDeps, limits ports.MeshLimitsPort) (*adapters.PrometheusTelemetryAdapter, error) {
	url := cmp.Or(deps.Config.CentralizedObservability.PrometheusURL, deps.Config.Observability.PrometheusURL)
	return adapters.NewPrometheusTelemetryAdapter(
		adapters.PrometheusOptions{URL: url, Limits: limits, MaxResponseBytes: deps.Config.Mesh.MaxResponseBytes},
		integration(deps.ResilienceCfg, contracts.IntegrationPrometheus))
}

func buildCluster(deps ModuleDeps, limits ports.MeshLimitsPort) *adapters.KubernetesClusterAdapter {
	dyn, err := k8sclient.NewDynamicClientFromConfig(deps.Config.Kubernetes.KubeconfigPath, deps.Config.Kubernetes.Endpoint)
	if err != nil {
		dyn = nil
	}
	return adapters.NewKubernetesClusterAdapter(deps.Clientset, dyn, integration(deps.ResilienceCfg, contracts.IntegrationKubernetes),
		adapters.ClusterOptions{ProxyContainer: deps.Config.Mesh.ProxyContainerName, Limits: limits})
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
		ClusterDomain: cfg.ClusterDomain,
		Policy: rules.Policy{
			InjectionKey: cfg.InjectionLabelKey, InjectionValue: cfg.InjectionLabelValue,

			TenantLabelKey: app.Kubernetes.ClusterInfo.TenantLabelKey, Environment: app.Environment,
			Protected: cfg.ProtectedNamespaces, ApprovalEnvironments: cfg.ApprovalEnvironments,
		},
	}
}

func (m *MeshModule) Name() string                         { return "mesh" }
func (m *MeshModule) EventHandlers() []kernel.EventHandler { return nil }
func (m *MeshModule) Lifecycles() []kernel.Lifecycle       { return m.relays }
func (m *MeshModule) Provides() []string                   { return nil }

func (m *MeshModule) RegisterRoutes(mux *http.ServeMux) {
	m.router.RegisterRoutes(mux)
}

func (m *MeshModule) ReadyEndpoints(ctx context.Context, clusterID, namespace, host, subset string) (int, error) {
	return m.service.ReadyEndpoints(ctx, clusterID, m.service.ResolveHost(host, namespace), subset)
}

func (m *MeshModule) CheckNamespace(ctx context.Context, tenantID, clusterID, namespace string) error {
	return m.service.CheckNamespace(ctx, contracts.Scope{TenantID: tenantID, ClusterID: clusterID}, namespace)
}

func (m *MeshModule) PlatformLimits(ctx context.Context) (defaultWindowSeconds, maxWindowSeconds, maxItems int, err error) {
	return m.service.PlatformLimits(ctx)
}
