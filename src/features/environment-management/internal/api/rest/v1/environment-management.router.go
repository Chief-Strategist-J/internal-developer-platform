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
	regHandler  *EnvironmentRegistryHandler
	rbacMiddle  *middleware.RBACMiddleware
	idempMiddle *middleware.IdempotencyMiddleware
}

func NewEnvironmentManagementRouter(handler *EnvironmentManagementHandler, regHandler *EnvironmentRegistryHandler, rbacM *middleware.RBACMiddleware, idempM *middleware.IdempotencyMiddleware) *EnvironmentManagementRouter {
	return &EnvironmentManagementRouter{handler: handler, regHandler: regHandler, rbacMiddle: rbacM, idempMiddle: idempM}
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
	if r.regHandler != nil {
		mux.HandleFunc(constants.EndpointEnvClasses, r.guard(authz.ActionWrite, r.wrapUnsafe(r.regHandler.HandleEnvClasses)))
		mux.HandleFunc(constants.EndpointEnvTypes, r.guard(authz.ActionWrite, r.wrapUnsafe(r.regHandler.HandleEnvTypes)))
		mux.HandleFunc(constants.EndpointEnvironmentsPlan, r.guard(authz.ActionRead, r.regHandler.HandlePlanEnvironment))
		mux.HandleFunc(constants.EndpointEnvironments, r.guard(authz.ActionWrite, r.wrapUnsafe(r.regHandler.HandleEnvironments)))
		mux.HandleFunc(constants.EndpointEnvironmentsPrefix, r.guard(authz.ActionWrite, r.wrapUnsafe(r.regHandler.HandleEnvironmentByID)))
		mux.HandleFunc(constants.EndpointPreviews, r.guard(authz.ActionWrite, r.wrapUnsafe(r.regHandler.HandlePreviews)))
		mux.HandleFunc(constants.EndpointPreviewsPrefix, r.guard(authz.ActionWrite, r.wrapUnsafe(r.regHandler.HandlePreviewByID)))
		mux.HandleFunc(constants.EndpointFlows, r.guard(authz.ActionWrite, r.wrapUnsafe(r.regHandler.HandleFlows)))
		mux.HandleFunc(constants.EndpointFlowsPrefix, r.guard(authz.ActionWrite, r.wrapUnsafe(r.regHandler.HandleFlowByID)))
		mux.HandleFunc(constants.EndpointPromotionsPrefix, r.guard(authz.ActionWrite, r.wrapUnsafe(r.regHandler.HandlePromotionByID)))
	}
}

func (r *EnvironmentManagementRouter) KernelRoutes() []kernel.Route {
	routes := []kernel.Route{
		{Method: http.MethodPost, Pattern: constants.EndpointProjectsInitialize, Handler: http.HandlerFunc(r.handler.HandleInitializeProject)},
		{Method: http.MethodGet, Pattern: constants.EndpointProjects, Handler: http.HandlerFunc(r.handler.HandleListProjects)},
	}
	if r.regHandler != nil {
		routes = append(routes,
			kernel.Route{Method: http.MethodGet, Pattern: constants.EndpointEnvClasses, Handler: http.HandlerFunc(r.regHandler.HandleEnvClasses)},
			kernel.Route{Method: http.MethodPost, Pattern: constants.EndpointEnvClasses, Handler: http.HandlerFunc(r.regHandler.HandleEnvClasses)},
			kernel.Route{Method: http.MethodGet, Pattern: constants.EndpointEnvTypes, Handler: http.HandlerFunc(r.regHandler.HandleEnvTypes)},
			kernel.Route{Method: http.MethodPost, Pattern: constants.EndpointEnvTypes, Handler: http.HandlerFunc(r.regHandler.HandleEnvTypes)},
			kernel.Route{Method: http.MethodPost, Pattern: constants.EndpointEnvironmentsPlan, Handler: http.HandlerFunc(r.regHandler.HandlePlanEnvironment)},
			kernel.Route{Method: http.MethodPost, Pattern: constants.EndpointEnvironments, Handler: http.HandlerFunc(r.regHandler.HandleEnvironments)},
			kernel.Route{Method: http.MethodGet, Pattern: constants.EndpointEnvironmentsPrefix, Handler: http.HandlerFunc(r.regHandler.HandleEnvironmentByID)},
			kernel.Route{Method: http.MethodPost, Pattern: constants.EndpointPreviews, Handler: http.HandlerFunc(r.regHandler.HandlePreviews)},
			kernel.Route{Method: http.MethodPost, Pattern: constants.EndpointPreviewsPrefix, Handler: http.HandlerFunc(r.regHandler.HandlePreviewByID)},
			kernel.Route{Method: http.MethodGet, Pattern: constants.EndpointFlows, Handler: http.HandlerFunc(r.regHandler.HandleFlows)},
			kernel.Route{Method: http.MethodPost, Pattern: constants.EndpointFlows, Handler: http.HandlerFunc(r.regHandler.HandleFlows)},
			kernel.Route{Method: http.MethodPost, Pattern: constants.EndpointFlowsPrefix, Handler: http.HandlerFunc(r.regHandler.HandleFlowByID)},
			kernel.Route{Method: http.MethodGet, Pattern: constants.EndpointPromotionsPrefix, Handler: http.HandlerFunc(r.regHandler.HandlePromotionByID)},
			kernel.Route{Method: http.MethodPost, Pattern: constants.EndpointPromotionsPrefix, Handler: http.HandlerFunc(r.regHandler.HandlePromotionByID)},
		)
	}
	return routes
}
