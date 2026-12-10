/*
ALGORITHM & ARCHITECTURE BLUEPRINT: COST ALLOCATION MODULE (V.3 role 15, X-05, G-11)

1. Purpose:
   - Assembles repository adapter, service, handler and router and conforms to kernel.Module. With a database the
     Postgres adapter is used; without one (unit and local runs only) the in-memory adapter is used.
2. Invariants:
   - Pure construction: zero goroutines, tickers or connections (G-11). No events or lifecycles are declared.
   - Zero inline comments below this header.
*/

package costallocation

import (
	"context"
	"database/sql"
	"net/http"

	restv1 "internal-developer-platform/src/features/cost-allocation/internal/api/rest/v1"
	"internal-developer-platform/src/features/cost-allocation/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/cost-allocation/internal/infrastructure/ports"
	"internal-developer-platform/src/features/cost-allocation/internal/service"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/kernel"
)

type ModuleDeps struct {
	DB                    *sql.DB
	RBACMiddleware        *middleware.RBACMiddleware
	IdempotencyMiddleware *middleware.IdempotencyMiddleware
	CatalogBridge         CatalogLabelBridge
	OperatorTenantID      string
}

type CostAllocationModule struct {
	svc           *service.CostAllocationService
	router        *restv1.CostAllocationRouter
	routes        []kernel.Route
	catalogBridge CatalogLabelBridge
}

func BuildModule(deps ModuleDeps) *CostAllocationModule {
	var repo ports.RepositoryPort
	if deps.DB != nil {
		repo = adapters.NewPostgresRepositoryAdapter(deps.DB)
	} else {
		repo = adapters.NewMemoryRepositoryAdapter()
	}
	svc := service.NewCostAllocationService(repo)
	handler := restv1.NewCostAllocationHandler(svc)
	router := restv1.NewCostAllocationRouter(handler, deps.RBACMiddleware, deps.IdempotencyMiddleware, deps.OperatorTenantID)
	return &CostAllocationModule{svc: svc, router: router, routes: router.KernelRoutes(), catalogBridge: deps.CatalogBridge}
}

func (m *CostAllocationModule) BridgeProvider() CostBridgeProvider {
	return &costBridgeProvider{svc: m.svc}
}

type costBridgeProvider struct {
	svc *service.CostAllocationService
}

func (p *costBridgeProvider) CheckAllocationRunExists(ctx context.Context, runID string) (bool, error) {
	_, err := p.svc.GetRun(ctx, runID)
	if err != nil {
		return false, nil
	}
	return true, nil
}

func (p *costBridgeProvider) ResolveTenantBillingAccount(ctx context.Context, tenantID string) (string, error) {
	return p.svc.ResolveTenantBillingAccount(ctx, tenantID)
}

func (p *costBridgeProvider) UpsertTenantBillingAccount(ctx context.Context, tenantID string, billingAccountID string) error {
	return p.svc.UpsertTenantBillingAccount(ctx, tenantID, billingAccountID)
}

func (m *CostAllocationModule) Name() string {
	return "cost-allocation"
}

func (m *CostAllocationModule) Routes() []kernel.Route {
	return m.routes
}

func (m *CostAllocationModule) RegisterRoutes(mux *http.ServeMux) {
	if m.router != nil {
		m.router.RegisterRoutes(mux)
	}
}

func (m *CostAllocationModule) EventHandlers() []kernel.EventHandler {
	return nil
}

func (m *CostAllocationModule) Lifecycles() []kernel.Lifecycle {
	return nil
}

func (m *CostAllocationModule) Provides() []string {
	return nil
}
