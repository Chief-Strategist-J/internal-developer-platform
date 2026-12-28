/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVICE TEMPLATES MODULE ASSEMBLY (V.3 role 15, X-05)

 1. Role:
    - Assembles production Postgres repository, sandbox renderer, CEL admission evaluator,
    HTTP SCM/CI/Workload adapters, 3-way merge engine, ServiceTemplatesService, REST handler, and router.
 2. Invariants:
    - Fails closed if DB or PolicyConfig is missing/invalid; zero in-memory fallback in production.
    - Zero raw goroutines or tickers in BuildModule (G-11); zero inline comments below package.
*/
package servicetemplates

import (
	"context"
	"database/sql"
	"net/http"

	restv1 "internal-developer-platform/src/features/service-templates/internal/api/rest/v1"
	"internal-developer-platform/src/features/service-templates/internal/contracts"
	"internal-developer-platform/src/features/service-templates/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/service-templates/internal/infrastructure/queries"
	"internal-developer-platform/src/features/service-templates/internal/service"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/messaging"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/kernel"
)

type PolicyConfig = contracts.ServiceTemplatesPolicyConfig

type SCMConfig = adapters.SCMConfig

type CIConfig = adapters.CIConfig

type WorkloadAPIConfig = adapters.WorkloadAPIConfig

type ModuleDeps struct {
	DB                    *sql.DB
	Broker                *messaging.Publisher
	SCMConfig             adapters.SCMConfig
	CIConfig              adapters.CIConfig
	WorkloadAPIConfig     adapters.WorkloadAPIConfig
	PolicyConfig          PolicyConfig
	ResilienceCfg         resilience.ResilienceConfig
	RBACMiddleware        *middleware.RBACMiddleware
	IdempotencyMiddleware *middleware.IdempotencyMiddleware
}

type ServiceTemplatesModule struct {
	svc        *service.ServiceTemplatesService
	bridge     ServiceTemplatesBridgeProvider
	handler    *restv1.ServiceTemplatesHandler
	router     *restv1.ServiceTemplatesRouter
	lifecycles []kernel.Lifecycle
}

type lineageBridgeAdapter struct {
	svc *service.ServiceTemplatesService
}

func (a *lineageBridgeAdapter) GetServiceLineage(ctx context.Context, tenantID string, serviceName string) (ServiceLineageSummary, error) {
	lin, err := a.svc.GetLineageByService(ctx, tenantID, serviceName)
	if err != nil {
		return ServiceLineageSummary{}, err
	}
	return ServiceLineageSummary{
		ID: lin.ID, ServiceName: lin.ServiceName, TemplateID: lin.TemplateID,
		TemplateVersion: lin.TemplateVersion, TemplateCommitSHA: lin.TemplateCommitSHA, OffPath: lin.OffPath,
	}, nil
}

func BuildModule(deps ModuleDeps) (*ServiceTemplatesModule, error) {
	if deps.DB == nil {
		return nil, instrument.NewError("ConfigError", "postgres DB is required for service-templates production wiring")
	}
	if err := deps.PolicyConfig.Validate(); err != nil {
		return notConfiguredModule(deps, err), nil
	}
	celAdapter, err := adapters.NewCELAdmissionPolicyAdapter()
	if err != nil {
		return nil, err
	}
	svc, err := buildCoreService(deps, celAdapter)
	if err != nil {
		return nil, err
	}
	handler := restv1.NewServiceTemplatesHandler(svc)
	router := restv1.NewServiceTemplatesRouter(handler, deps.RBACMiddleware, deps.IdempotencyMiddleware)
	return &ServiceTemplatesModule{
		svc: svc, bridge: &lineageBridgeAdapter{svc: svc}, handler: handler, router: router,
		lifecycles: serviceTemplatesRelayLifecycles(deps.DB, deps.Broker),
	}, nil
}

func notConfiguredModule(deps ModuleDeps, reason error) *ServiceTemplatesModule {
	router := restv1.NewServiceTemplatesRouter(restv1.NewServiceTemplatesHandler(nil), deps.RBACMiddleware, deps.IdempotencyMiddleware)
	router.NotConfigured("service templates are not configured: " + reason.Error())
	return &ServiceTemplatesModule{router: router}
}

func buildCoreService(deps ModuleDeps, celAdapter *adapters.CELAdmissionPolicyAdapter) (*service.ServiceTemplatesService, error) {
	ciCfg, scmCfg, wlCfg := deps.CIConfig, deps.SCMConfig, deps.WorkloadAPIConfig
	if ciCfg.Resilience.MaxConcurrentRequests <= 0 {
		ciCfg.Resilience = deps.ResilienceCfg
	}
	if scmCfg.Resilience.MaxConcurrentRequests <= 0 {
		scmCfg.Resilience = deps.ResilienceCfg
	}
	if wlCfg.Resilience.MaxConcurrentRequests <= 0 {
		wlCfg.Resilience = deps.ResilienceCfg
	}
	return service.NewServiceTemplatesService(service.ServiceDeps{
		Repo:            adapters.NewPostgresTemplateRepositoryAdapter(deps.DB),
		Renderer:        adapters.NewSandboxTemplateRendererAdapter(),
		PolicyEvaluator: celAdapter,
		CISandbox:       adapters.NewHTTPCISandboxAdapter(ciCfg),
		SCM:             adapters.NewHTTPSCMRepositoryAdapter(scmCfg),
		WorkloadHandoff: adapters.NewHTTPWorkloadHandoffAdapter(wlCfg),
		MergeEngine:     adapters.NewGitMerge3Adapter(),
		Clock:           adapters.NewSystemClockAdapter(),
		IDGen:           adapters.NewUUIDGeneratorAdapter(),
		PolicyConfig:    deps.PolicyConfig,
	})
}

func serviceTemplatesRelayLifecycles(pool *sql.DB, broker *messaging.Publisher) []kernel.Lifecycle {
	if pool == nil || broker == nil {
		return nil
	}
	return []kernel.Lifecycle{messaging.NewOutboxRelay(pool, broker, messaging.Outbox{
		Source: "service-templates", ReadScope: queries.RelayReadScope, Select: queries.RelaySelect,
		ResetScope: queries.RelayResetScope, TenantScope: queries.RelayTenantScope, Mark: queries.RelayMark, Fail: queries.RelayFail,
	})}
}

func (m *ServiceTemplatesModule) Name() string                         { return "service-templates" }
func (m *ServiceTemplatesModule) Routes() []kernel.Route               { return nil }
func (m *ServiceTemplatesModule) EventHandlers() []kernel.EventHandler { return nil }
func (m *ServiceTemplatesModule) Lifecycles() []kernel.Lifecycle       { return m.lifecycles }
func (m *ServiceTemplatesModule) Provides() []string                   { return nil }
func (m *ServiceTemplatesModule) BridgeProvider() ServiceTemplatesBridgeProvider {
	return m.bridge
}

func (m *ServiceTemplatesModule) RegisterRoutes(mux *http.ServeMux) {
	if m.router != nil {
		m.router.RegisterRoutes(mux)
	}
}
