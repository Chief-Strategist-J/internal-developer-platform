/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY REST ROUTER (V.3 role 01)

 1. Role:
    - Mounts the two read routes behind RBAC (resource "observability", action read).
 2. Invariants:
    - Fails closed: without an RBAC middleware every route answers 503.
    - Zero inline comments below this header.
*/
package restv1

import (
	"net/http"

	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/kernel"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

const (
	RouteLogs  = "/api/v1/observability/logs"
	RouteTrace = "/api/v1/observability/traces/{traceId}"

	resourceObservability = authz.Resource("observability")
)

type ObservabilityRouter struct {
	handler *ObservabilityHandler
	rbac    *middleware.RBACMiddleware
}

func NewObservabilityRouter(handler *ObservabilityHandler, rbac *middleware.RBACMiddleware) *ObservabilityRouter {
	return &ObservabilityRouter{handler: handler, rbac: rbac}
}

func (r *ObservabilityRouter) guard(next http.HandlerFunc) http.HandlerFunc {
	if r.rbac == nil {
		return func(w http.ResponseWriter, req *http.Request) {
			middleware.WriteProblem(w, req, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", "authorization capability unavailable")
		}
	}
	return r.rbac.RequirePermission(resourceObservability, authz.ActionRead, next)
}

func getOnly(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodGet {
			middleware.WriteMethodNotAllowed(w, req, http.MethodGet)
			return
		}
		next(w, req)
	}
}

func (r *ObservabilityRouter) RegisterRoutes(mux *http.ServeMux) {
	for _, route := range r.KernelRoutes() {
		mux.HandleFunc(route.Pattern, getOnly(r.guard(route.Handler.(http.Handler).ServeHTTP)))
	}
}

func (r *ObservabilityRouter) KernelRoutes() []kernel.Route {
	return []kernel.Route{
		{Method: http.MethodGet, Pattern: RouteLogs, Handler: http.HandlerFunc(r.handler.HandleSearchLogs)},
		{Method: http.MethodGet, Pattern: RouteTrace, Handler: http.HandlerFunc(r.handler.HandleGetTrace)},
	}
}
