/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ENVIRONMENT MANAGEMENT REST ROUTER (V.3 role 01)

 1. Role:
    - Mounts /api/v1/projects:initialize and /api/v1/projects behind RBAC and idempotency middleware.
 2. Invariants:
    - Zero business logic; zero inline comments below this header.
*/
package restv1

import (
	"net/http"

	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/kernel"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

type EnvironmentManagementRouter struct {
	handler     *EnvironmentManagementHandler
	rbacMiddle  *middleware.RBACMiddleware
	idempMiddle *middleware.IdempotencyMiddleware
}

func NewEnvironmentManagementRouter(handler *EnvironmentManagementHandler, rbacM *middleware.RBACMiddleware, idempM *middleware.IdempotencyMiddleware) *EnvironmentManagementRouter {
	return &EnvironmentManagementRouter{handler: handler, rbacMiddle: rbacM, idempMiddle: idempM}
}

func (r *EnvironmentManagementRouter) guard(action authz.Action, next http.HandlerFunc) http.HandlerFunc {
	if r.rbacMiddle == nil {
		return next
	}
	return r.rbacMiddle.RequirePermission(authz.ResourceInfrastructure, action, next)
}

func (r *EnvironmentManagementRouter) wrapUnsafe(next http.HandlerFunc) http.HandlerFunc {
	if r.idempMiddle == nil {
		return next
	}
	return r.idempMiddle.Wrap(next)
}

func (r *EnvironmentManagementRouter) RegisterRoutes(mux *http.ServeMux) {
	initProject := r.guard(authz.ActionWrite, r.wrapUnsafe(r.handler.HandleInitializeProject))
	listProjects := r.guard(authz.ActionRead, r.handler.HandleListProjects)

	mux.HandleFunc(constants.EndpointProjectsInitialize, func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		initProject(w, req)
	})
	mux.HandleFunc(constants.EndpointProjects, func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodGet {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		listProjects(w, req)
	})
}

func (r *EnvironmentManagementRouter) KernelRoutes() []kernel.Route {
	return []kernel.Route{
		{Method: http.MethodPost, Pattern: constants.EndpointProjectsInitialize, Handler: http.HandlerFunc(r.handler.HandleInitializeProject)},
		{Method: http.MethodGet, Pattern: constants.EndpointProjects, Handler: http.HandlerFunc(r.handler.HandleListProjects)},
	}
}
