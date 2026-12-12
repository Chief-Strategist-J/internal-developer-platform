/*
ALGORITHM & ARCHITECTURE BLUEPRINT: PLATFORM AUDIT TRAIL REST ROUTER (V.3 role 01)

 1. Role:
    - Mounts the query route behind RBAC (resource "audit", action read).
 2. Invariants:
    - Fails closed: without an RBAC middleware the route answers 503.
    - Zero inline comments below this header.
*/
package restv1

import (
	"net/http"

	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/kernel"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

type AuditRouter struct {
	handler *AuditHandler
	rbac    *middleware.RBACMiddleware
}

func NewAuditRouter(handler *AuditHandler, rbac *middleware.RBACMiddleware) *AuditRouter {
	return &AuditRouter{handler: handler, rbac: rbac}
}

func (r *AuditRouter) list() http.HandlerFunc {
	if r.rbac == nil {
		return func(w http.ResponseWriter, req *http.Request) {
			middleware.WriteProblem(w, req, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", "authorization capability unavailable")
		}
	}
	return r.rbac.RequirePermission(authz.ResourceAudit, authz.ActionRead, r.handler.HandleList)
}

func (r *AuditRouter) RegisterRoutes(mux *http.ServeMux) {
	list := r.list()
	mux.HandleFunc(constants.EndpointAuditEvents, func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodGet {
			middleware.WriteMethodNotAllowed(w, req, http.MethodGet)
			return
		}
		list(w, req)
	})
}

func (r *AuditRouter) KernelRoutes() []kernel.Route {
	return []kernel.Route{{Method: http.MethodGet, Pattern: constants.EndpointAuditEvents, Handler: http.HandlerFunc(r.handler.HandleList)}}
}
