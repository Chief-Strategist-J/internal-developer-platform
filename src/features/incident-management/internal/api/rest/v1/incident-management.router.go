/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INCIDENT MANAGEMENT REST ROUTER (V.3 role 01, I-50)

 1. Role:
    - Mounts the webhook on its own credential path and the operator routes behind RBAC (resource "incidents").
 2. Invariants:
    - Operator routes fail closed without an RBAC middleware. Zero inline comments below this header.
*/
package restv1

import (
	"net/http"

	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/kernel"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

type IncidentRouter struct {
	handler *IncidentHandler
	rbac    *middleware.RBACMiddleware
	idemp   *middleware.IdempotencyMiddleware
}

func NewIncidentRouter(handler *IncidentHandler, rbac *middleware.RBACMiddleware, idemp *middleware.IdempotencyMiddleware) *IncidentRouter {
	return &IncidentRouter{handler: handler, rbac: rbac, idemp: idemp}
}

func (r *IncidentRouter) guard(action authz.Action, next http.HandlerFunc) http.HandlerFunc {
	if r.rbac == nil {
		return func(w http.ResponseWriter, req *http.Request) {
			middleware.WriteProblem(w, req, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", "authorization capability unavailable")
		}
	}
	return r.rbac.RequirePermission(authz.ResourceIncidents, action, next)
}

func (r *IncidentRouter) unsafe(route string, next http.HandlerFunc) http.HandlerFunc {
	return r.guard(authz.ActionWrite, r.idemp.WrapRequired(route, next))
}

func only(method string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		if req.Method != method {
			middleware.WriteMethodNotAllowed(w, req, method)
			return
		}
		next(w, req)
	}
}

func byMethod(method string, matched, other http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		if req.Method == method {
			matched(w, req)
			return
		}
		other(w, req)
	}
}

func (r *IncidentRouter) KernelRoutes() []kernel.Route {
	return []kernel.Route{
		{Method: http.MethodPost, Pattern: constants.EndpointAlertmanagerWebhook, Handler: only(http.MethodPost, r.handler.HandleWebhook)},
		{Method: http.MethodGet, Pattern: constants.EndpointIncidents, Handler: byMethod(http.MethodPost, r.unsafe(constants.EndpointIncidents, r.handler.HandleCreate),
			r.guard(authz.ActionRead, only(http.MethodGet, r.handler.HandleList)))},
		{Method: http.MethodGet, Pattern: RouteIncidentByID, Handler: byMethod(http.MethodPatch, r.unsafe(RouteIncidentByID, r.handler.HandlePatch),
			r.guard(authz.ActionRead, only(http.MethodGet, r.handler.HandleGet)))},
		{Method: http.MethodGet, Pattern: RouteIncidentTimeline, Handler: r.guard(authz.ActionRead, only(http.MethodGet, r.handler.HandleTimeline))},
		{Method: http.MethodPost, Pattern: constants.EndpointIncidentsAcknowledge, Handler: r.unsafe(constants.EndpointIncidentsAcknowledge, only(http.MethodPost, r.handler.HandleAcknowledge))},
		{Method: http.MethodPost, Pattern: constants.EndpointIncidentsResolve, Handler: r.unsafe(constants.EndpointIncidentsResolve, only(http.MethodPost, r.handler.HandleResolve))},
		{Method: http.MethodGet, Pattern: constants.EndpointAppIncidents, Handler: r.guard(authz.ActionRead, only(http.MethodGet, r.handler.HandleListAppIncidents))},
	}
}

func (r *IncidentRouter) RegisterRoutes(mux *http.ServeMux) {
	for _, route := range r.KernelRoutes() {
		mux.Handle(route.Pattern, route.Handler.(http.Handler))
	}
}
