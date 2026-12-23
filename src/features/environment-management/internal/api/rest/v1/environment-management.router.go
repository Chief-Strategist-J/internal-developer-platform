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
	"strings"

	"internal-developer-platform/src/features/environment-management/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/kernel"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

type EnvironmentManagementRouter struct {
	handler     *EnvironmentManagementHandler
	regHandler  *EnvironmentRegistryHandler
	rbacMiddle  *middleware.RBACMiddleware
	idempMiddle *middleware.IdempotencyMiddleware
	routePaths  map[string]string
}

func NewEnvironmentManagementRouter(handler *EnvironmentManagementHandler, regHandler *EnvironmentRegistryHandler, rbacM *middleware.RBACMiddleware, idempM *middleware.IdempotencyMiddleware) *EnvironmentManagementRouter {
	return &EnvironmentManagementRouter{handler: handler, regHandler: regHandler, rbacMiddle: rbacM, idempMiddle: idempM}
}

func (r *EnvironmentManagementRouter) SetRoutePaths(paths map[string]string) {
	r.routePaths = paths
}

func (r *EnvironmentManagementRouter) routePath(key, fallback string) string {
	if p := strings.TrimSpace(r.routePaths[key]); p != "" {
		return p
	}
	return fallback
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
		if req.Method == http.MethodPost || req.Method == http.MethodPatch || req.Method == http.MethodPut || req.Method == http.MethodDelete {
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
	mux.HandleFunc(r.routePath("projects_initialize", constants.EndpointProjectsInitialize), r.guardMethod(http.MethodPost, r.guard(authz.ActionWrite, r.wrapUnsafe(instrument.TracedHandler(contracts.SpanHandlerRequest, r.handler.HandleInitializeProject)))))
	mux.HandleFunc(r.routePath("projects", constants.EndpointProjects), r.guardMethod(http.MethodGet, r.guard(authz.ActionRead, instrument.TracedHandler(contracts.SpanHandlerRequest, r.handler.HandleListProjects))))
	if r.regHandler == nil {
		return
	}
	mux.HandleFunc(constants.EndpointPreviewEdgeSettings, r.platformAdmin(r.scoped(r.regHandler.HandlePreviewEdgeSettings)))
	mux.HandleFunc(r.routePath("env_classes", constants.EndpointEnvClasses), r.methodSplit(traced(r.regHandler.HandleEnvClasses)))
	mux.HandleFunc(r.routePath("env_types", constants.EndpointEnvTypes), r.methodSplit(traced(r.regHandler.HandleEnvTypes)))
	mux.HandleFunc(r.routePath("environments_plan", constants.EndpointEnvironmentsPlan), r.guard(authz.ActionRead, r.scoped(r.regHandler.HandlePlanEnvironment)))
	mux.HandleFunc(r.routePath("environments_bootstrap_gcp", constants.EndpointEnvironmentsBootstrapGCP), r.guardMethod(http.MethodPost, r.guard(authz.ActionWrite, r.wrapUnsafe(r.scoped(r.regHandler.HandleBootstrapGCP)))))
	mux.HandleFunc(r.routePath("environments", constants.EndpointEnvironments), r.methodSplit(r.scoped(r.regHandler.HandleEnvironments)))
	mux.HandleFunc(r.routePath("environments_prefix", constants.EndpointEnvironmentsPrefix), r.methodSplit(r.scoped(r.regHandler.HandleEnvironmentByID)))
	mux.HandleFunc(r.routePath("previews", constants.EndpointPreviews), r.guard(authz.ActionWrite, r.wrapUnsafe(r.scoped(r.regHandler.HandlePreviews))))
	mux.HandleFunc(r.routePath("previews_prefix", constants.EndpointPreviewsPrefix), r.methodSplit(r.scoped(r.regHandler.HandlePreviewByID)))
	mux.HandleFunc(r.routePath("flows", constants.EndpointFlows), r.methodSplit(r.scoped(r.regHandler.HandleFlows)))
	mux.HandleFunc(r.routePath("flows_prefix", constants.EndpointFlowsPrefix), r.methodSplit(r.scoped(r.regHandler.HandleFlowByID)))
	mux.HandleFunc(r.routePath("promotions_prefix", constants.EndpointPromotionsPrefix), r.methodSplit(r.scoped(r.regHandler.HandlePromotionByID)))
	r.registerAppEnvRoutes(mux)
}

func (r *EnvironmentManagementRouter) registerAppEnvRoutes(mux *http.ServeMux) {
	mux.HandleFunc(constants.EndpointAppEnvVariables, r.varsCollectionHandler())
	mux.HandleFunc(constants.EndpointAppEnvVariableByKey, r.guardMethod(http.MethodDelete, r.guard(authz.ActionWrite, r.wrapUnsafe(traced(r.regHandler.HandleDeleteAppEnvVariable)))))
	mux.HandleFunc(constants.EndpointAppEnvVariablesRotate, r.guardMethod(http.MethodPost, r.guard(authz.ActionWrite, r.wrapUnsafe(traced(r.regHandler.HandleRotateAppEnvSecrets)))))
	mux.HandleFunc(constants.EndpointAppEnvConfig, r.configCollectionHandler())
}

func (r *EnvironmentManagementRouter) varsCollectionHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		switch req.Method {
		case http.MethodGet:
			r.guard(authz.ActionRead, traced(r.regHandler.HandleListAppEnvVariables))(w, req)
		case http.MethodPut:
			r.guard(authz.ActionWrite, r.wrapUnsafe(traced(r.regHandler.HandlePutAppEnvVariables)))(w, req)
		default:
			middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodPut)
		}
	}
}

func (r *EnvironmentManagementRouter) configCollectionHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		switch req.Method {
		case http.MethodGet:
			r.guard(authz.ActionRead, traced(r.regHandler.HandleGetAppEnvConfig))(w, req)
		case http.MethodPatch:
			r.guard(authz.ActionWrite, r.wrapUnsafe(traced(r.regHandler.HandlePatchAppEnvConfig)))(w, req)
		default:
			middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodPatch)
		}
	}
}

func (r *EnvironmentManagementRouter) platformAdmin(next http.HandlerFunc) http.HandlerFunc {
	if r.rbacMiddle == nil {
		return next
	}
	return r.rbacMiddle.RequirePermission(authz.ResourceAll, authz.ActionAll, next)
}

func traced(next http.HandlerFunc) http.HandlerFunc {
	return instrument.TracedHandler(contracts.SpanHandlerRequest, next)
}

func (r *EnvironmentManagementRouter) scoped(next http.HandlerFunc) http.HandlerFunc {
	return middleware.RequireTenantScope(instrument.TracedHandler(contracts.SpanHandlerRequest, next))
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
		{Method: http.MethodPost, Pattern: constants.EndpointProjectsInitialize, Handler: http.HandlerFunc(traced(r.handler.HandleInitializeProject))},
		{Method: http.MethodGet, Pattern: constants.EndpointProjects, Handler: http.HandlerFunc(traced(r.handler.HandleListProjects))},
	}
	if r.regHandler == nil {
		return routes
	}
	return append(routes, r.registryKernelRoutes()...)
}

func (r *EnvironmentManagementRouter) registryKernelRoutes() []kernel.Route {
	edge := r.platformAdmin(r.scoped(r.regHandler.HandlePreviewEdgeSettings))
	out := []kernel.Route{
		{Method: http.MethodGet, Pattern: constants.EndpointPreviewEdgeSettings, Handler: edge},
		{Method: http.MethodPut, Pattern: constants.EndpointPreviewEdgeSettings, Handler: edge},
		{Method: http.MethodGet, Pattern: constants.EndpointEnvClasses, Handler: http.HandlerFunc(traced(r.regHandler.HandleEnvClasses))},
		{Method: http.MethodPost, Pattern: constants.EndpointEnvClasses, Handler: http.HandlerFunc(traced(r.regHandler.HandleEnvClasses))},
		{Method: http.MethodPatch, Pattern: constants.EndpointEnvClasses, Handler: http.HandlerFunc(traced(r.regHandler.HandleEnvClasses))},
		{Method: http.MethodGet, Pattern: constants.EndpointEnvTypes, Handler: http.HandlerFunc(traced(r.regHandler.HandleEnvTypes))},
		{Method: http.MethodPost, Pattern: constants.EndpointEnvTypes, Handler: http.HandlerFunc(traced(r.regHandler.HandleEnvTypes))},
		{Method: http.MethodPatch, Pattern: constants.EndpointEnvTypes, Handler: http.HandlerFunc(traced(r.regHandler.HandleEnvTypes))},
		{Method: http.MethodPost, Pattern: constants.EndpointEnvironmentsPlan, Handler: http.HandlerFunc(r.scoped(r.regHandler.HandlePlanEnvironment))},
		{Method: http.MethodPost, Pattern: r.routePath("environments_bootstrap_gcp", constants.EndpointEnvironmentsBootstrapGCP), Handler: http.HandlerFunc(r.scoped(r.regHandler.HandleBootstrapGCP))},
		{Method: http.MethodGet, Pattern: constants.EndpointEnvironments, Handler: http.HandlerFunc(r.scoped(r.regHandler.HandleEnvironments))},
		{Method: http.MethodPost, Pattern: constants.EndpointEnvironments, Handler: http.HandlerFunc(r.scoped(r.regHandler.HandleEnvironments))},
		{Method: http.MethodGet, Pattern: constants.EndpointEnvironmentsPrefix, Handler: http.HandlerFunc(r.scoped(r.regHandler.HandleEnvironmentByID))},
		{Method: http.MethodPatch, Pattern: constants.EndpointEnvironmentsPrefix, Handler: http.HandlerFunc(r.scoped(r.regHandler.HandleEnvironmentByID))},
		{Method: http.MethodPost, Pattern: constants.EndpointEnvironmentsPrefix, Handler: http.HandlerFunc(r.scoped(r.regHandler.HandleEnvironmentByID))},
	}
	return append(out, r.previewFlowAppKernelRoutes()...)
}

func (r *EnvironmentManagementRouter) previewFlowAppKernelRoutes() []kernel.Route {
	return []kernel.Route{
		{Method: http.MethodPost, Pattern: r.routePath("previews", constants.EndpointPreviews), Handler: http.HandlerFunc(r.scoped(r.regHandler.HandlePreviews))},
		{Method: http.MethodGet, Pattern: r.routePath("previews_prefix", constants.EndpointPreviewsPrefix), Handler: http.HandlerFunc(r.scoped(r.regHandler.HandlePreviewByID))},
		{Method: http.MethodPost, Pattern: r.routePath("previews_prefix", constants.EndpointPreviewsPrefix), Handler: http.HandlerFunc(r.scoped(r.regHandler.HandlePreviewByID))},
		{Method: http.MethodDelete, Pattern: r.routePath("previews_prefix", constants.EndpointPreviewsPrefix), Handler: http.HandlerFunc(r.scoped(r.regHandler.HandlePreviewByID))},
		{Method: http.MethodGet, Pattern: r.routePath("flows", constants.EndpointFlows), Handler: http.HandlerFunc(r.scoped(r.regHandler.HandleFlows))},
		{Method: http.MethodPost, Pattern: r.routePath("flows", constants.EndpointFlows), Handler: http.HandlerFunc(r.scoped(r.regHandler.HandleFlows))},
		{Method: http.MethodGet, Pattern: r.routePath("flows_prefix", constants.EndpointFlowsPrefix), Handler: http.HandlerFunc(r.scoped(r.regHandler.HandleFlowByID))},
		{Method: http.MethodPost, Pattern: r.routePath("flows_prefix", constants.EndpointFlowsPrefix), Handler: http.HandlerFunc(r.scoped(r.regHandler.HandleFlowByID))},
		{Method: http.MethodGet, Pattern: constants.EndpointPromotionsPrefix, Handler: http.HandlerFunc(r.scoped(r.regHandler.HandlePromotionByID))},
		{Method: http.MethodPost, Pattern: constants.EndpointPromotionsPrefix, Handler: http.HandlerFunc(r.scoped(r.regHandler.HandlePromotionByID))},
		{Method: http.MethodGet, Pattern: constants.EndpointAppEnvVariables, Handler: http.HandlerFunc(traced(r.regHandler.HandleListAppEnvVariables))},
		{Method: http.MethodPut, Pattern: constants.EndpointAppEnvVariables, Handler: http.HandlerFunc(traced(r.regHandler.HandlePutAppEnvVariables))},
		{Method: http.MethodDelete, Pattern: constants.EndpointAppEnvVariableByKey, Handler: http.HandlerFunc(traced(r.regHandler.HandleDeleteAppEnvVariable))},
		{Method: http.MethodPost, Pattern: constants.EndpointAppEnvVariablesRotate, Handler: http.HandlerFunc(traced(r.regHandler.HandleRotateAppEnvSecrets))},
		{Method: http.MethodGet, Pattern: constants.EndpointAppEnvConfig, Handler: http.HandlerFunc(traced(r.regHandler.HandleGetAppEnvConfig))},
		{Method: http.MethodPatch, Pattern: constants.EndpointAppEnvConfig, Handler: http.HandlerFunc(traced(r.regHandler.HandlePatchAppEnvConfig))},
	}
}
