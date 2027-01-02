/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY MONITORING ROUTER (V.3 role 01)

 1. Role:
    - Mounts /api/v1/monitoring (except connections) behind RBAC (resource "observability"), the kill switch, the method check
    and, for writes, idempotency.
 2. Invariants:
    - GET and POST /query need observability:read; acknowledge and silence need observability:update and an Idempotency-Key.
    - Fails closed: without RBAC, or without idempotency on a write, the route answers 503.
    - Zero inline comments below this header.
*/
package restv1

import (
	"net/http"
	"slices"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/features/centralized-observability/internal/service"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

type MonitoringRouter struct {
	handler     *MonitoringHandler
	rbac        *middleware.RBACMiddleware
	idempotency *middleware.IdempotencyMiddleware
	kill        *contracts.KillSwitch
}

type MonitoringRouterDeps struct {
	Service     *service.MonitoringService
	RBAC        *middleware.RBACMiddleware
	Idempotency *middleware.IdempotencyMiddleware
	Kill        *contracts.KillSwitch
}

func NewMonitoringRouter(deps MonitoringRouterDeps) *MonitoringRouter {
	return &MonitoringRouter{handler: &MonitoringHandler{svc: deps.Service}, rbac: deps.RBAC, idempotency: deps.Idempotency, kill: deps.Kill}
}

var monitoringQueryNames = map[string][]string{
	contracts.RouteMonitoringAlerts:         {"limit", "cursor"},
	contracts.RouteMonitoringDashboards:     {"limit", "cursor"},
	contracts.RouteMonitoringTargets:        {"limit", "cursor"},
	contracts.RouteMonitoringNetworks:       {"limit", "cursor"},
	contracts.RouteMonitoringHostMetrics:    {"from", "to", "stepSeconds"},
	contracts.RouteMonitoringNetworkMetrics: {"from", "to", "stepSeconds"},
	contracts.RouteMonitoringCloud: {"region", "namespace", "metric", "dimension", "filter", "logGroup", "targetGroupArn", "pageToken",
		"from", "to", "stepSeconds"},
}

func declaredQuery(w http.ResponseWriter, r *http.Request, names []string) bool {
	for name, values := range r.URL.Query() {
		if !slices.Contains(names, name) || (len(values) > 1 && name != "dimension") {
			err := sharedErrors.NewValidationError("a query parameter is not declared for this route or is repeated")
			middleware.WriteApplicationProblem(w, r, err)
			return false
		}
	}
	return true
}

func monitoringUnavailable(w http.ResponseWriter, r *http.Request) {
	middleware.WriteApplicationProblem(w, r, sharedErrors.NewDownstreamUnavailableError(contracts.MsgSwitchedOff))
}

func (m *MonitoringRouter) guard(pattern, method string, action authz.Action, next http.HandlerFunc) http.HandlerFunc {
	if m.rbac == nil {
		return monitoringUnavailable
	}
	handled := instrument.TracedHandler(spanPrefix+"monitoring.handler", next)
	traced := func(w http.ResponseWriter, r *http.Request) {
		if r.Method != method {
			middleware.WriteMethodNotAllowed(w, r, method)
			return
		}
		handled(w, r)
	}
	if action != authz.ActionRead {
		if m.idempotency == nil {
			return monitoringUnavailable
		}
		traced = m.idempotency.WrapRequired(pattern, traced)
	}
	return m.rbac.RequirePermission(authz.ResourceObservability, action, func(w http.ResponseWriter, r *http.Request) {
		if !m.kill.Enabled() {
			monitoringUnavailable(w, r)
			return
		}
		if pattern != contracts.RouteMonitoringSource && !declaredQuery(w, r, monitoringQueryNames[pattern]) {
			return
		}
		traced(w, r)
	})
}

func (m *MonitoringRouter) mount(mux *http.ServeMux, pattern, method string, action authz.Action, fn http.HandlerFunc) {
	mux.HandleFunc(pattern, m.guard(pattern, method, action, fn))
}

func (m *MonitoringRouter) RegisterRoutes(mux *http.ServeMux) {
	h := m.handler
	reads := map[string]http.HandlerFunc{
		contracts.RouteMonitoringCatalog: h.Catalog, contracts.RouteMonitoringOverview: h.Overview,
		contracts.RouteMonitoringSource: h.Source, contracts.RouteMonitoringIntegrations: h.Integrations,
		contracts.RouteMonitoringHealth: h.Health, contracts.RouteMonitoringAlerts: h.Alerts,
		contracts.RouteMonitoringAlert: h.Alert, contracts.RouteMonitoringDashboards: h.Dashboards,
		contracts.RouteMonitoringTargets: h.Targets, contracts.RouteMonitoringNetworks: h.Networks,
		contracts.RouteMonitoringHostMetrics: h.HostMetrics, contracts.RouteMonitoringNetworkMetrics: h.NetworkMetrics,
		contracts.RouteMonitoringCloud: h.Cloud,
	}
	for pattern, fn := range reads {
		m.mount(mux, pattern, http.MethodGet, authz.ActionRead, fn)
	}
	m.mount(mux, contracts.RouteMonitoringQuery, http.MethodPost, authz.ActionRead, h.Query)
	m.mount(mux, contracts.RouteMonitoringAcknowledge, http.MethodPost, authz.ActionUpdate, h.Acknowledge)
	m.mount(mux, contracts.RouteMonitoringSilence, http.MethodPost, authz.ActionUpdate, h.Silence)
}
