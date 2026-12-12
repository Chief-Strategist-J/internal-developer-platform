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
	if r.idemp != nil {
		next = r.idemp.WrapRequired(route, next)
	}
	return r.guard(authz.ActionWrite, next)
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

func (r *IncidentRouter) KernelRoutes() []kernel.Route {
	return []kernel.Route{
		{Method: http.MethodPost, Pattern: constants.EndpointAlertmanagerWebhook, Handler: http.HandlerFunc(r.handler.HandleWebhook)},
		{Method: http.MethodGet, Pattern: constants.EndpointIncidents, Handler: http.HandlerFunc(r.handler.HandleList)},
		{Method: http.MethodPost, Pattern: constants.EndpointIncidentsAcknowledge, Handler: http.HandlerFunc(r.handler.HandleAcknowledge)},
		{Method: http.MethodPost, Pattern: constants.EndpointIncidentsResolve, Handler: http.HandlerFunc(r.handler.HandleResolve)},
	}
}

func (r *IncidentRouter) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc(constants.EndpointAlertmanagerWebhook, only(http.MethodPost, r.handler.HandleWebhook))
	mux.HandleFunc(constants.EndpointIncidents, only(http.MethodGet, r.guard(authz.ActionRead, r.handler.HandleList)))
	mux.HandleFunc(constants.EndpointIncidentsAcknowledge, only(http.MethodPost, r.unsafe(constants.EndpointIncidentsAcknowledge, r.handler.HandleAcknowledge)))
	mux.HandleFunc(constants.EndpointIncidentsResolve, only(http.MethodPost, r.unsafe(constants.EndpointIncidentsResolve, r.handler.HandleResolve)))
}
