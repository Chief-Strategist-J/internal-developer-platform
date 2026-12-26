/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY REST ROUTER (V.3 role 01)

 1. Role:
    - Mounts the two read routes behind RBAC (resource "observability", action read), the kill switch and the method check.
 2. Invariants:
    - Order of answers: 401 and 403 from RBAC, then 405 for a non-GET method, then 503 when the kill switch is off.
    - Fails closed: without an RBAC middleware every route answers 503.
    - KernelRoutes returns the same guarded handlers that RegisterRoutes mounts.
    - Zero inline comments below this header.
*/
package restv1

import (
	"net/http"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/constants"
	sharedErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

const (
	RouteLogs  = constants.EndpointObservabilityLogs
	RouteTrace = constants.EndpointObservabilityTrace
)

type ObservabilityRouter struct {
	handler *ObservabilityHandler
	rbac    *middleware.RBACMiddleware
	kill    *contracts.KillSwitch
	mesh    *MeshObservabilityHandler
}

func NewObservabilityRouter(mesh *MeshObservabilityHandler, rbac *middleware.RBACMiddleware, kill *contracts.KillSwitch) *ObservabilityRouter {
	return &ObservabilityRouter{handler: mesh.base, mesh: mesh, rbac: rbac, kill: kill}
}

func (r *ObservabilityRouter) gated(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodGet {
			middleware.WriteMethodNotAllowed(w, req, http.MethodGet)
			return
		}
		if !r.kill.Enabled() {
			middleware.WriteApplicationProblem(w, req, sharedErrors.NewDownstreamUnavailableError(contracts.MsgSwitchedOff))
			return
		}
		next(w, req)
	}
}

func (r *ObservabilityRouter) guard(next http.HandlerFunc) http.HandlerFunc {
	if r.rbac == nil {
		return func(w http.ResponseWriter, req *http.Request) {
			middleware.WriteProblem(w, req, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", contracts.MsgAuthzUnavailable)
		}
	}
	return r.rbac.RequirePermission(authz.ResourceObservability, authz.ActionRead, r.gated(next))
}

func (r *ObservabilityRouter) RegisterRoutes(mux *http.ServeMux) {
	for _, route := range r.KernelRoutes() {
		mux.Handle(route.Pattern, route.Handler.(http.Handler))
	}
}

func (r *ObservabilityRouter) KernelRoutes() []kernel.Route {
	return append(r.meshRoutes(), []kernel.Route{
		{Method: http.MethodGet, Pattern: RouteLogs, Handler: r.guard(r.handler.HandleSearchLogs)},
		{Method: http.MethodGet, Pattern: RouteTrace, Handler: r.guard(r.handler.HandleGetTrace)},
		{Method: http.MethodGet, Pattern: constants.EndpointAppHealth, Handler: r.guard(instrument.TracedHandler(spanPrefix+"get_app_health.handler", r.handler.HandleGetAppHealth))},
		{Method: http.MethodGet, Pattern: constants.EndpointAppMetrics, Handler: r.guard(instrument.TracedHandler(spanPrefix+"get_app_metrics.handler", r.handler.HandleGetAppMetrics))},
		{Method: http.MethodGet, Pattern: constants.EndpointAppLogs, Handler: r.guard(instrument.TracedHandler(spanPrefix+"get_app_logs.handler", r.handler.HandleGetAppLogs))},
		{Method: http.MethodGet, Pattern: constants.EndpointAppAlerts, Handler: r.guard(instrument.TracedHandler(spanPrefix+"list_app_alerts.handler", r.handler.HandleListAppAlerts))},
		{Method: http.MethodGet, Pattern: constants.EndpointDockerHostMetrics, Handler: r.guard(instrument.TracedHandler(spanPrefix+"get_docker_host_metrics.handler", r.handler.HandleGetDockerHostMetrics))},
	}...)
}
