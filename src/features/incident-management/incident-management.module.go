/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INCIDENT MANAGEMENT MODULE (V.3 role 15, G-11, X-05)

 1. Role:
    - Assembles adapters, service, router and the worker lifecycle.
 2. Invariants:
    - No business logic; lifecycles are returned, never started here (G-11).
    - Zero inline comments below this header.
*/
package incidentmanagement

import (
	"context"
	"database/sql"
	"net/http"

	"internal-developer-platform/src/features/incident-management/internal/api/rest/v1"
	"internal-developer-platform/src/features/incident-management/internal/contracts"
	"internal-developer-platform/src/features/incident-management/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/incident-management/internal/infrastructure/lifecycle"
	"internal-developer-platform/src/features/incident-management/internal/infrastructure/queries"
	"internal-developer-platform/src/features/incident-management/internal/service"
	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/messaging"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/kernel"
)

type ModuleDeps struct {
	Broker *messaging.Publisher
	DB     *sql.DB
	Config Config

	AppLookup             IncidentAppLookupBridge
	RBACMiddleware        *middleware.RBACMiddleware
	IdempotencyMiddleware *middleware.IdempotencyMiddleware
}

type IncidentManagementModule struct {
	svc        *service.IncidentService
	lifecycles []kernel.Lifecycle
	router     *restv1.IncidentRouter
	listLimit  int
}

func BuildModule(deps ModuleDeps) (*IncidentManagementModule, error) {
	cfg := deps.Config.WithDefaults()
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	svc := service.NewIncidentService(service.Deps{
		Repo:    adapters.NewPostgresAdapter(deps.DB),
		Pager:   adapters.NewHTTPPager(cfg, nil),
		Runtime: contracts.DefaultRuntime(),
		Config:  cfg,

		Schedule: adapters.NewPagerDutySchedule(cfg, nil),
	})
	if deps.AppLookup != nil {
		svc.SetAppLookup(deps.AppLookup)
	}
	router := restv1.NewIncidentRouter(restv1.NewIncidentHandler(svc, cfg), deps.RBACMiddleware, deps.IdempotencyMiddleware)
	worker := lifecycle.NewWorkerLifecycle(svc, cfg.WorkerInterval, db.NewExclusive(deps.DB, contracts.FeatureName+".worker"))
	return &IncidentManagementModule{svc: svc, router: router, listLimit: cfg.MaxListLimit, lifecycles: append(relayLifecycles(deps.DB, deps.Broker), worker)}, nil
}

func (m *IncidentManagementModule) SetAppLookupBridge(b IncidentAppLookupBridge) {
	m.svc.SetAppLookup(b)
}

func (m *IncidentManagementModule) SetOncallBridges(members MemberLookup, secrets OncallSecrets, audit AuditRecorder) {
	m.svc.SetOncall(members, secrets, audit)
}

func (m *IncidentManagementModule) ServiceIncident(ctx context.Context, tenantID, service string) (id, severity, title string, err error) {
	return m.svc.ServiceIncident(ctx, tenantID, service, m.listLimit)
}

func (m *IncidentManagementModule) Name() string { return contracts.FeatureName }

func (m *IncidentManagementModule) RegisterRoutes(mux *http.ServeMux) { m.router.RegisterRoutes(mux) }

func (m *IncidentManagementModule) EventHandlers() []kernel.EventHandler { return nil }

func (m *IncidentManagementModule) Lifecycles() []kernel.Lifecycle { return m.lifecycles }

func (m *IncidentManagementModule) Provides() []string { return nil }

func relayLifecycles(pool *sql.DB, broker *messaging.Publisher) []kernel.Lifecycle {
	if pool == nil || broker == nil {
		return nil
	}
	return []kernel.Lifecycle{messaging.NewOutboxRelay(pool, broker, messaging.Outbox{
		Source: "incident-management", ReadScope: queries.RelayReadScope, Select: queries.RelaySelect,
		ResetScope: queries.RelayResetScope, TenantScope: queries.RelayTenantScope, Mark: queries.RelayMark, Fail: queries.RelayFail,
	})}
}
