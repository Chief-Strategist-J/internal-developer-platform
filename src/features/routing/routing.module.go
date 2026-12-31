/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Routing MODULE (V.3 role 15)

  - Assembles the adapters, service, router and apply lifecycle from injected infra and config.
  - A missing mesh, rollout or health provider fails closed at request time.
*/
package routing

import (
	"context"
	"database/sql"
	"internal-developer-platform/src/features/routing/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/messaging"
	"net/http"
	"time"

	"k8s.io/client-go/dynamic"
	k8s "k8s.io/client-go/kubernetes"

	restv1 "internal-developer-platform/src/features/routing/internal/api/rest/v1"
	"internal-developer-platform/src/features/routing/internal/contracts"
	"internal-developer-platform/src/features/routing/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/routing/internal/infrastructure/ports"
	"internal-developer-platform/src/features/routing/internal/service"
	"internal-developer-platform/src/infra/clients/argocd"
	k8sclient "internal-developer-platform/src/infra/clients/kubernetes"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/middleware"
	sharedErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel"
)

var _ kernel.Module = (*RoutingModule)(nil)

type ModuleDeps struct {
	DB                    *sql.DB
	Config                *config.AppConfig
	ResilienceCfg         resilience.ResilienceConfig
	Clientset             k8s.Interface
	RBACMiddleware        *middleware.RBACMiddleware
	IdempotencyMiddleware *middleware.IdempotencyMiddleware
	Broker                *messaging.Publisher
	Mesh                  MeshServices
	Rollouts              RolloutHosts
	Health                TrafficHealth
	Apps                  AppDirectory
}

type RoutingModule struct {
	service   *service.RoutingService
	router    *restv1.RoutingRouter
	lifecycle *changeApplyLifecycle
	relays    []kernel.Lifecycle
}

func BuildModule(deps ModuleDeps) *RoutingModule {
	cfg := deps.Config.Routing
	svc := service.NewRoutingService(buildPorts(deps), service.Settings{
		ApprovalEnvironments: cfg.ApprovalRequiredEnvironments, PlatformEnvironment: deps.Config.Environment,
		IngressSelector: deps.Config.Mesh.GatewaySelector, OwnClusterIDs: deps.Config.Mesh.ClusterIDs,
	})
	router := restv1.NewRoutingRouter(restv1.NewRoutingHandler(svc), deps.RBACMiddleware, deps.IdempotencyMiddleware)
	m := &RoutingModule{service: svc, router: router, lifecycle: newChangeApplyLifecycle(svc, cfg.RequestTimeoutSeconds)}
	if deps.Broker != nil {
		m.relays = []kernel.Lifecycle{messaging.NewOutboxRelay(deps.DB, deps.Broker, messaging.Outbox{
			Source: "routing", ReadScope: queries.RelayReadScope, Select: queries.RelaySelect,
			ResetScope: queries.RelayResetScope, TenantScope: queries.RelayTenantScope, Mark: queries.RelayMark, Fail: queries.RelayFail,
		})}
	}
	return m
}

func buildPorts(deps ModuleDeps) service.Ports {
	cfg, clock := deps.Config.Routing, adapters.SystemClockAdapter{}
	argo := argocd.NewArgoCDClient(argocd.ArgoCDClientConfig{
		BaseURL: deps.Config.ArgoCD.Endpoint, AuthToken: deps.Config.ArgoCD.Token,
		Timeout: time.Duration(cfg.RequestTimeoutSeconds) * time.Second, MaxResponseBytes: int64(cfg.MaxResponseBytes),
	}, deps.ResilienceCfg)
	git := adapters.GitOpsOptions{Token: cfg.GitOpsToken, Timeout: cfg.RequestTimeoutSeconds}
	return service.Ports{
		Repository: adapters.NewPostgresRoutingRepositoryAdapter(deps.DB),
		Manifests:  adapters.NewGitOpsManifestAdapter(git, clock),
		Sync:       adapters.NewArgoCDSyncAdapter(argo),
		Runtime:    gatewayRuntime(deps),
		Clock:      clock,
		Mesh:       deps.Mesh, Rollouts: deps.Rollouts, Health: deps.Health, Apps: deps.Apps,
	}
}

func gatewayRuntime(deps ModuleDeps) ports.GatewayRuntimePort {
	var dyn dynamic.Interface
	if client, err := k8sclient.NewDynamicClientFromConfig(deps.Config.Kubernetes.KubeconfigPath, deps.Config.Kubernetes.Endpoint); err == nil {
		dyn = client
	}
	return adapters.NewKubernetesGatewayAdapter(deps.Clientset, dyn, deps.Config.Mesh.GatewaySelector)
}

func (m *RoutingModule) AttachDomain(ctx context.Context, tenantID, hostname, gatewayID string) (string, error) {
	return m.setHost(ctx, tenantID, service.HostAttachment{Hostname: hostname, GatewayID: gatewayID, Attach: true})
}

func (m *RoutingModule) DetachDomain(ctx context.Context, tenantID, hostname, gatewayID string) (string, error) {
	return m.setHost(ctx, tenantID, service.HostAttachment{Hostname: hostname, GatewayID: gatewayID})
}

func (m *RoutingModule) setHost(ctx context.Context, tenantID string, in service.HostAttachment) (string, error) {
	subject := middleware.GetSubjectFromContext(ctx)
	if subject == nil {
		return "", sharedErrors.NewUnauthorizedError("an authenticated principal is required")
	}
	return m.service.SetGatewayHost(ctx, contracts.Scope{TenantID: tenantID, ActorID: subject.ID}, in)
}

func (m *RoutingModule) Name() string                         { return "routing" }
func (m *RoutingModule) EventHandlers() []kernel.EventHandler { return nil }
func (m *RoutingModule) Lifecycles() []kernel.Lifecycle {
	return append([]kernel.Lifecycle{m.lifecycle}, m.relays...)
}
func (m *RoutingModule) Provides() []string { return nil }

func (m *RoutingModule) RegisterRoutes(mux *http.ServeMux) {
	m.router.RegisterRoutes(mux)
}
