/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SELF-SERVICE PROVISIONING MODULE (V.3 role 15, X-05)

 1. Role:
    - Assembles cluster & cloud resource client adapters, service, REST handler, router, and sweeper lifecycle.
 2. Invariants:
    - Zero goroutines or tickers in BuildModule (G-11); does not export Service (X-05).
    - Zero inline comments below this header.
*/
package selfserviceprovisioning

import (
	"context"
	"database/sql"
	"net/http"
	"time"

	"github.com/redis/go-redis/v9"

	restv1 "internal-developer-platform/src/features/self-service-provisioning/internal/api/rest/v1"
	"internal-developer-platform/src/features/self-service-provisioning/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/self-service-provisioning/internal/infrastructure/lifecycle"
	"internal-developer-platform/src/features/self-service-provisioning/internal/service"
	"internal-developer-platform/src/infra/clients/cloudresource"
	"internal-developer-platform/src/infra/clients/cluster"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/kernel"
)

type ModuleDeps struct {
	DB                    *sql.DB
	RedisAddr             string
	ResilienceCfg         resilience.ResilienceConfig
	RBACMiddleware        *middleware.RBACMiddleware
	IdempotencyMiddleware *middleware.IdempotencyMiddleware
}

type SelfServiceProvisioningModule struct {
	svc        *service.SelfServiceProvisioningService
	router     *restv1.SelfServiceProvisioningRouter
	routes     []kernel.Route
	lifecycles []kernel.Lifecycle
}

func BuildModule(deps ModuleDeps) *SelfServiceProvisioningModule {
	clAdapter := adapters.NewGKEClusterClientAdapter(cluster.NewGKEClusterClient(deps.ResilienceCfg))
	crAdapter := adapters.NewCloudResourceClientAdapter(cloudresource.NewCloudResourceClient(deps.ResilienceCfg))
	svc := service.NewSelfServiceProvisioningService(clAdapter, crAdapter)
	wireProvisioningPorts(svc, deps.DB)
	router := restv1.NewSelfServiceProvisioningRouter(restv1.NewSelfServiceProvisioningHandler(svc), deps.RBACMiddleware, deps.IdempotencyMiddleware)
	return &SelfServiceProvisioningModule{
		svc:        svc,
		router:     router,
		lifecycles: buildProvisioningLifecycles(svc, deps),
	}
}

func wireProvisioningPorts(svc *service.SelfServiceProvisioningService, db *sql.DB) {
	if db != nil {
		svc.SetLedgerPort(adapters.NewPostgresProvisioningLedgerAdapter(db))
		svc.SetReservationPort(adapters.NewPostgresProvisioningReservationAdapter(db))
		svc.SetApprovalPort(adapters.NewPostgresProvisioningApprovalAdapter(db))
		svc.SetGovernancePort(adapters.NewPostgresProvisioningGovernanceAdapter(db))
		return
	}
	svc.SetLedgerPort(adapters.NewMemoryProvisioningLedgerAdapter())
	svc.SetReservationPort(adapters.NewMemoryProvisioningReservationAdapter())
	svc.SetApprovalPort(adapters.NewMemoryProvisioningApprovalAdapter())
	svc.SetGovernancePort(adapters.NewMemoryProvisioningGovernanceAdapter())
}

func buildProvisioningLifecycles(svc *service.SelfServiceProvisioningService, deps ModuleDeps) []kernel.Lifecycle {
	if deps.DB == nil {
		return nil
	}
	var redisClient *redis.Client
	if deps.RedisAddr != "" {
		redisClient = redis.NewClient(&redis.Options{Addr: deps.RedisAddr, DialTimeout: 2 * time.Second})
	}
	return []kernel.Lifecycle{lifecycle.NewSelfServiceSweeperLifecycle(svc, redisClient, 24*time.Hour)}
}

func (m *SelfServiceProvisioningModule) BridgeProvider() ProvisioningBridgeProvider {
	return &provisioningBridgeProvider{svc: m.svc}
}

type provisioningBridgeProvider struct {
	svc *service.SelfServiceProvisioningService
}

func (p *provisioningBridgeProvider) CountTenantClusters(ctx context.Context, tenantID string) (int, error) {
	clusters, err := p.svc.ListClusters(ctx, tenantID)
	return len(clusters), err
}

func (m *SelfServiceProvisioningModule) Name() string                         { return "self-service-provisioning" }
func (m *SelfServiceProvisioningModule) Routes() []kernel.Route               { return m.routes }
func (m *SelfServiceProvisioningModule) EventHandlers() []kernel.EventHandler { return nil }
func (m *SelfServiceProvisioningModule) Lifecycles() []kernel.Lifecycle       { return m.lifecycles }
func (m *SelfServiceProvisioningModule) Provides() []string                   { return nil }

func (m *SelfServiceProvisioningModule) RegisterRoutes(mux *http.ServeMux) {
	if m.router != nil {
		m.router.RegisterRoutes(mux)
	}
}
