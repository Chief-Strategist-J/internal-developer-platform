/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ENVIRONMENT MANAGEMENT MODULE (V.3 role 15, X-05, G-11)

 1. Role:
    - Assembles EnvironmentManagementService with Postgres/memory repo, GCP HTTP/memory provisioner,
      REST router, and satisfies kernel.Module.
 2. Invariants:
    - Zero goroutines or tickers in constructors (G-11).
    - Zero inline comments below this header.
*/
package environmentmanagement

import (
	"context"
	"database/sql"
	"net/http"
	"time"

	restv1 "internal-developer-platform/src/features/environment-management/internal/api/rest/v1"
	"internal-developer-platform/src/features/environment-management/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/environment-management/internal/infrastructure/ports"
	"internal-developer-platform/src/features/environment-management/internal/service"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/kernel"
)

type ModuleDeps struct {
	DB                     *sql.DB
	ResourceManagerBaseURL string
	ServiceUsageBaseURL    string
	CloudBillingBaseURL    string
	GCPBearerToken         string
	HTTPTimeout            time.Duration
	Provisioner            ports.GCPProjectProvisionerPort
	RBACMiddleware         *middleware.RBACMiddleware
	IdempotencyMiddleware  *middleware.IdempotencyMiddleware
}

type EnvironmentManagementModule struct {
	svc    *service.EnvironmentManagementService
	router *restv1.EnvironmentManagementRouter
	routes []kernel.Route
}

func BuildModule(deps ModuleDeps) *EnvironmentManagementModule {
	var repo ports.ProjectRepositoryPort
	var regRepo ports.EnvironmentRegistryRepositoryPort
	if deps.DB != nil {
		repo = adapters.NewPostgresRepositoryAdapter(deps.DB)
		regRepo = adapters.NewPostgresRegistryAdapter(deps.DB)
	} else {
		repo = adapters.NewMemoryRepositoryAdapter()
		regRepo = adapters.NewMemoryRegistryAdapter()
	}

	provisioner := deps.Provisioner
	if provisioner == nil {
		if deps.ResourceManagerBaseURL != "" || deps.ServiceUsageBaseURL != "" || deps.CloudBillingBaseURL != "" {
			provisioner = adapters.NewGCPHTTPProvisionerAdapter(
				deps.ResourceManagerBaseURL,
				deps.ServiceUsageBaseURL,
				deps.CloudBillingBaseURL,
				deps.GCPBearerToken,
				deps.HTTPTimeout,
			)
		} else {
			provisioner = adapters.NewMemoryProjectProvisionerAdapter()
		}
	}

	svc := service.NewEnvironmentManagementService(repo, provisioner)
	regSvc := service.NewEnvironmentRegistryService(regRepo)
	handler := restv1.NewEnvironmentManagementHandler(svc)
	regHandler := restv1.NewEnvironmentRegistryHandler(regSvc)
	router := restv1.NewEnvironmentManagementRouter(handler, regHandler, deps.RBACMiddleware, deps.IdempotencyMiddleware)
	return &EnvironmentManagementModule{svc: svc, router: router, routes: router.KernelRoutes()}
}

func (m *EnvironmentManagementModule) Name() string                         { return "environment-management" }
func (m *EnvironmentManagementModule) Routes() []kernel.Route               { return m.routes }
func (m *EnvironmentManagementModule) EventHandlers() []kernel.EventHandler { return nil }
func (m *EnvironmentManagementModule) Lifecycles() []kernel.Lifecycle       { return nil }
func (m *EnvironmentManagementModule) Provides() []string                   { return []string{"environment-management"} }

func (m *EnvironmentManagementModule) RegisterRoutes(mux *http.ServeMux) {
	if m.router != nil {
		m.router.RegisterRoutes(mux)
	}
}

func (m *EnvironmentManagementModule) BridgeProvider() EnvironmentBridgeProvider {
	return &environmentBridgeProvider{svc: m.svc}
}

type environmentBridgeProvider struct {
	svc *service.EnvironmentManagementService
}

func (p *environmentBridgeProvider) CountTenantProjects(ctx context.Context, tenantID string) (int, error) {
	projects, err := p.svc.ListProjects(ctx, tenantID)
	return len(projects), err
}
