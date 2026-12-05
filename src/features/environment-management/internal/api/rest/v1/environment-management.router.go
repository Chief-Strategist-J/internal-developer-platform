/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ENVIRONMENT MANAGEMENT REST ROUTER (V.3 role 01)

 1. Role:
    - Mounts /api/v1/projects* and /v1/{env-classes,env-types,environments,previews,flows,promotions}
      with method-aware RBAC (Read vs Write) and IdempotencyMiddleware on unsafe mutations.
 2. Invariants:
    - Zero business logic; zero inline comments below this header; <= 30 lines per function.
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
	wrapped := r.idempMiddle.Wrap(next)
	return func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodPost || req.Method == http.MethodPatch {
			key := req.Header.Get("Idempotency-Key")
			if key == "" {
				key = req.Header.Get(constants.HeaderXIdempotencyKey)
			}
			if key == "" {
				writeProblem(w, req, http.StatusBadRequest, "IDEMPOTENCY_KEY_MISSING", "Idempotency-Key header is required")
				return
			}
		}
		wrapped(w, req)
	}
}

func (r *EnvironmentManagementRouter) methodSplit(next http.HandlerFunc) http.HandlerFunc {
	readFn := r.guard(authz.ActionRead, next)
	writeFn := r.guard(authz.ActionWrite, r.wrapUnsafe(next))
	return func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodGet {
			readFn(w, req)
			return
		}
		writeFn(w, req)
	}
}

func (r *EnvironmentManagementRouter) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc(constants.EndpointProjectsInitialize, r.guardMethod(http.MethodPost, r.guard(authz.ActionWrite, r.wrapUnsafe(r.handler.HandleInitializeProject))))
	mux.HandleFunc(constants.EndpointProjects, r.guardMethod(http.MethodGet, r.guard(authz.ActionRead, r.handler.HandleListProjects)))
	if r.regHandler == nil {
		return
	}
	mux.HandleFunc(constants.EndpointEnvClasses, r.methodSplit(r.regHandler.HandleEnvClasses))
	mux.HandleFunc(constants.EndpointEnvTypes, r.methodSplit(r.regHandler.HandleEnvTypes))
	mux.HandleFunc(constants.EndpointEnvironmentsPlan, r.guard(authz.ActionRead, r.regHandler.HandlePlanEnvironment))
	mux.HandleFunc(constants.EndpointEnvironments, r.methodSplit(r.regHandler.HandleEnvironments))
	mux.HandleFunc(constants.EndpointEnvironmentsPrefix, r.methodSplit(r.regHandler.HandleEnvironmentByID))
	mux.HandleFunc(constants.EndpointPreviews, r.guard(authz.ActionWrite, r.wrapUnsafe(r.regHandler.HandlePreviews)))
	mux.HandleFunc(constants.EndpointPreviewsPrefix, r.guard(authz.ActionWrite, r.wrapUnsafe(r.regHandler.HandlePreviewByID)))
	mux.HandleFunc(constants.EndpointFlows, r.methodSplit(r.regHandler.HandleFlows))
	mux.HandleFunc(constants.EndpointFlowsPrefix, r.guard(authz.ActionWrite, r.wrapUnsafe(r.regHandler.HandleFlowByID)))
	mux.HandleFunc(constants.EndpointPromotionsPrefix, r.methodSplit(r.regHandler.HandlePromotionByID))
}

func (r *EnvironmentManagementRouter) guardMethod(method string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		if req.Method != method {
			middleware.WriteMethodNotAllowed(w, req, method)
			return
		}
		next(w, req)
	}
}

func (r *EnvironmentManagementRouter) KernelRoutes() []kernel.Route {
	routes := []kernel.Route{
		{Method: http.MethodPost, Pattern: constants.EndpointProjectsInitialize, Handler: http.HandlerFunc(r.handler.HandleInitializeProject)},
		{Method: http.MethodGet, Pattern: constants.EndpointProjects, Handler: http.HandlerFunc(r.handler.HandleListProjects)},
	}
	if r.regHandler == nil {
		return routes
	}
	return append(routes, r.registryKernelRoutes()...)
}

func (r *EnvironmentManagementRouter) registryKernelRoutes() []kernel.Route {
	return []kernel.Route{
		{Method: http.MethodGet, Pattern: constants.EndpointEnvClasses, Handler: http.HandlerFunc(r.regHandler.HandleEnvClasses)},
		{Method: http.MethodPost, Pattern: constants.EndpointEnvClasses, Handler: http.HandlerFunc(r.regHandler.HandleEnvClasses)},
		{Method: http.MethodGet, Pattern: constants.EndpointEnvTypes, Handler: http.HandlerFunc(r.regHandler.HandleEnvTypes)},
		{Method: http.MethodPost, Pattern: constants.EndpointEnvTypes, Handler: http.HandlerFunc(r.regHandler.HandleEnvTypes)},
		{Method: http.MethodPost, Pattern: constants.EndpointEnvironmentsPlan, Handler: http.HandlerFunc(r.regHandler.HandlePlanEnvironment)},
		{Method: http.MethodGet, Pattern: constants.EndpointEnvironments, Handler: http.HandlerFunc(r.regHandler.HandleEnvironments)},
		{Method: http.MethodPost, Pattern: constants.EndpointEnvironments, Handler: http.HandlerFunc(r.regHandler.HandleEnvironments)},
		{Method: http.MethodGet, Pattern: constants.EndpointEnvironmentsPrefix, Handler: http.HandlerFunc(r.regHandler.HandleEnvironmentByID)},
		{Method: http.MethodPatch, Pattern: constants.EndpointEnvironmentsPrefix, Handler: http.HandlerFunc(r.regHandler.HandleEnvironmentByID)},
		{Method: http.MethodPost, Pattern: constants.EndpointPreviews, Handler: http.HandlerFunc(r.regHandler.HandlePreviews)},
		{Method: http.MethodPost, Pattern: constants.EndpointPreviewsPrefix, Handler: http.HandlerFunc(r.regHandler.HandlePreviewByID)},
		{Method: http.MethodDelete, Pattern: constants.EndpointPreviewsPrefix, Handler: http.HandlerFunc(r.regHandler.HandlePreviewByID)},
		{Method: http.MethodGet, Pattern: constants.EndpointFlows, Handler: http.HandlerFunc(r.regHandler.HandleFlows)},
		{Method: http.MethodPost, Pattern: constants.EndpointFlows, Handler: http.HandlerFunc(r.regHandler.HandleFlows)},
		{Method: http.MethodPost, Pattern: constants.EndpointFlowsPrefix, Handler: http.HandlerFunc(r.regHandler.HandleFlowByID)},
		{Method: http.MethodGet, Pattern: constants.EndpointPromotionsPrefix, Handler: http.HandlerFunc(r.regHandler.HandlePromotionByID)},
		{Method: http.MethodPost, Pattern: constants.EndpointPromotionsPrefix, Handler: http.HandlerFunc(r.regHandler.HandlePromotionByID)},
	}
}
