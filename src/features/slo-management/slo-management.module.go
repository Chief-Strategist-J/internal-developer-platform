/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SLO MANAGEMENT MODULE ASSEMBLY (V.3 role 15, X-05)

 1. Role:
    - Assembles production Postgres repository, HTTP PromQL client, HTTP PagerDuty/Jira notifier,
    Sloth/Pyrra CRD exporter, SLOManagementService, REST handler, and router.
 2. Invariants:
    - Fails closed if DB or PolicyConfig is missing/invalid; wires fail-closed adapters when
    PromQLConfig or NotifierConfig endpoints are unset (zero in-memory/fake fallback).
    - Zero raw goroutines or tickers in BuildModule (G-11); zero inline comments below package.
*/
package slomanagement

import (
	"context"
	"database/sql"
	stderrors "errors"
	"net/http"
	"strings"

	"go.opentelemetry.io/otel/attribute"

	restv1 "internal-developer-platform/src/features/slo-management/internal/api/rest/v1"
	"internal-developer-platform/src/features/slo-management/internal/contracts"
	"internal-developer-platform/src/features/slo-management/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/slo-management/internal/infrastructure/ports"
	"internal-developer-platform/src/features/slo-management/internal/infrastructure/queries"
	"internal-developer-platform/src/features/slo-management/internal/service"
	"internal-developer-platform/src/infra/messaging"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/kernel"
	"internal-developer-platform/src/shared/types"
)

type PromQLConfig = adapters.PromQLConfig
type NotifierConfig = adapters.NotifierConfig

type ModuleDeps struct {
	DB                    *sql.DB
	PromQLConfig          PromQLConfig
	NotifierConfig        NotifierConfig
	PolicyConfig          PolicyConfig
	RBACMiddleware        *middleware.RBACMiddleware
	IdempotencyMiddleware *middleware.IdempotencyMiddleware
	Broker                *messaging.Publisher
}

type SLOManagementModule struct {
	svc     *service.SLOManagementService
	bridge  SLOBudgetGateProvider
	handler *restv1.SLOManagementHandler
	router  *restv1.SLOManagementRouter

	lifecycles []kernel.Lifecycle
}

type budgetGateBridgeAdapter struct {
	svc *service.SLOManagementService
}

func (a *budgetGateBridgeAdapter) CheckDeploymentBudgetGate(ctx context.Context, req BudgetGateRequest) (BudgetGateDecision, error) {
	dec, err := a.svc.CheckBudgetGate(ctx, contracts.BudgetGateCheckCommand{
		TenantID: req.TenantID, ServiceName: req.ServiceName, DeploymentType: req.DeploymentType,
		DeploymentID: req.DeploymentID, OverrideToken: req.OverrideToken, Enforce: req.Enforce,
	})
	out := BudgetGateDecision{
		Allowed: dec.Allowed, FreezeActive: dec.FreezeActive, FreezeMode: dec.FreezeMode,
		ReasonCode: dec.ReasonCode, Reason: dec.Reason, RemainingBudgetPpm: dec.RemainingBudgetPpm,
		SLOID: dec.SLOID, OverrideConsumed: dec.OverrideConsumed,
	}
	if err != nil {
		var domErr *contracts.DomainError
		if stderrors.As(err, &domErr) && domErr.Kind == contracts.DomainErrForbidden {
			addRecovered(ctx, err, "gate_denied")
			return out, nil
		}
		if domErr != nil && domErr.Kind == contracts.DomainErrNotFound {
			addRecovered(ctx, err, "slo_not_defined")
			return BudgetGateDecision{Allowed: true, ReasonCode: "SLO-NOT-DEFINED", Reason: "no SLO is defined for this service"}, nil
		}
		return out, err
	}
	return out, nil
}

func addRecovered(ctx context.Context, err error, kind string) {
	var origin interface{ OriginSpanID() string }
	if stderrors.As(err, &origin) {
		instrument.AddEvent(ctx, "error.recovered",
			attribute.String("app.error.origin_span_id", origin.OriginSpanID()), attribute.String("recovery.kind", kind))
	}
}

func BuildModule(deps ModuleDeps) (*SLOManagementModule, error) {
	if deps.DB == nil {
		return nil, instrument.NewError("ConfigError", "postgres DB is required for slo-management production wiring")
	}
	if err := deps.PolicyConfig.Validate(); err != nil {
		return nil, instrument.FromExternal(err)
	}
	promPort, err := buildPromQLPort(deps.PromQLConfig)
	if err != nil {
		return nil, err
	}
	notifierPort, err := buildNotifierPort(deps.NotifierConfig)
	if err != nil {
		return nil, err
	}
	svc, err := buildCoreService(deps, promPort, notifierPort)
	if err != nil {
		return nil, err
	}
	handler := restv1.NewSLOManagementHandler(svc)
	router := restv1.NewSLOManagementRouter(handler, deps.RBACMiddleware, deps.IdempotencyMiddleware)
	return &SLOManagementModule{svc: svc, bridge: &budgetGateBridgeAdapter{svc: svc}, handler: handler, router: router,
		lifecycles: relayLifecycles(deps.DB, deps.Broker)}, nil
}

func buildPromQLPort(cfg PromQLConfig) (ports.PrometheusQueryPort, error) {
	if strings.TrimSpace(cfg.BaseURL) == "" && cfg.Tenant == nil {
		return adapters.NewFailClosedPrometheusAdapter(), nil
	}
	return adapters.NewHTTPPrometheusQueryAdapter(cfg)
}

func buildNotifierPort(cfg NotifierConfig) (ports.IncidentNotifierPort, error) {
	if strings.TrimSpace(cfg.PagerDutyEndpoint) == "" || strings.TrimSpace(cfg.PagerDutyRoutingKey) == "" || strings.TrimSpace(cfg.JiraEndpoint) == "" || strings.TrimSpace(cfg.JiraAPIToken) == "" {
		return adapters.NewFailClosedNotifierAdapter(), nil
	}
	return adapters.NewHTTPIncidentNotifierAdapter(cfg)
}

func buildCoreService(
	deps ModuleDeps,
	promPort ports.PrometheusQueryPort,
	notifierPort ports.IncidentNotifierPort,
) (*service.SLOManagementService, error) {
	return service.NewSLOManagementService(service.ServiceDeps{
		Repo:         adapters.NewPostgresSLORepositoryAdapter(deps.DB),
		PromQL:       promPort,
		Notifier:     notifierPort,
		CRDExporter:  adapters.NewKubernetesSlothPyrraCRDAdapter(),
		Clock:        adapters.NewSystemClockAdapter(),
		IDGen:        adapters.NewUUIDGeneratorAdapter(),
		PolicyConfig: deps.PolicyConfig,
	})
}

func (m *SLOManagementModule) LatencyThresholdMs(ctx context.Context, tenantID, serviceName string) (int, error) {
	slos, err := m.svc.ListSLODefinitions(ctx, contracts.SLOFilter{TenantID: tenantID, ServiceName: serviceName})
	if err != nil {
		return 0, err
	}
	strictest := 0
	for _, slo := range slos {
		live := slo.Status != contracts.SLOStatusDraft && slo.Status != contracts.SLOStatusRetired
		if live && slo.LatencyThresholdMs > 0 && (strictest == 0 || slo.LatencyThresholdMs < strictest) {
			strictest = slo.LatencyThresholdMs
		}
	}
	return strictest, nil
}

func (m *SLOManagementModule) SetIncidentLookup(lookup IncidentLookup) {
	m.handler.SetIncidentLookup(lookup)
}

func (m *SLOManagementModule) Name() string                         { return "slo-management" }
func (m *SLOManagementModule) EventHandlers() []kernel.EventHandler { return nil }
func (m *SLOManagementModule) Lifecycles() []kernel.Lifecycle       { return m.lifecycles }
func (m *SLOManagementModule) Provides() []string                   { return nil }
func (m *SLOManagementModule) BridgeProvider() SLOBudgetGateProvider {
	return m.bridge
}

func (m *SLOManagementModule) RegisterRoutes(mux *http.ServeMux) {
	if m.router != nil {
		m.router.RegisterRoutes(mux)
	}
}

func relayLifecycles(pool *sql.DB, broker *messaging.Publisher) []kernel.Lifecycle {
	if pool == nil || broker == nil {
		return nil
	}
	return []kernel.Lifecycle{messaging.NewOutboxRelay(pool, broker, messaging.Outbox{
		Source: "slo-management", ReadScope: queries.RelayReadScope, Select: queries.RelaySelect,
		ResetScope: queries.RelayResetScope, TenantScope: queries.RelayTenantScope, Mark: queries.RelayMark, Fail: queries.RelayFail,
	})}
}

func (m *SLOManagementModule) Ownership() types.OwnershipSource { return m.svc }
