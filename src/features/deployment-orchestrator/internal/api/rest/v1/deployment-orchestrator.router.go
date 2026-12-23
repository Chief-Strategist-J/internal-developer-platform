/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR REST ROUTER (V.3 role 01)

 1. Role:
    - Mounts /api/v1/deployments and /api/v1/deployments/{id} behind RBAC and idempotency middleware.
 2. Invariants:
    - Zero business logic; zero inline comments below this header.
*/
package restv1

import (
	"net/http"
	"strings"

	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/kernel"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

type DeploymentOrchestratorRouter struct {
	handler     *DeploymentOrchestratorHandler
	rbacMiddle  *middleware.RBACMiddleware
	idempMiddle *middleware.IdempotencyMiddleware
}

func NewDeploymentOrchestratorRouter(
	handler *DeploymentOrchestratorHandler,
	rbacM *middleware.RBACMiddleware,
	idempM *middleware.IdempotencyMiddleware,
) *DeploymentOrchestratorRouter {
	return &DeploymentOrchestratorRouter{handler: handler, rbacMiddle: rbacM, idempMiddle: idempM}
}

func (r *DeploymentOrchestratorRouter) guard(action authz.Action, next http.HandlerFunc) http.HandlerFunc {
	if r.rbacMiddle == nil {
		return next
	}
	return r.rbacMiddle.RequirePermission(authz.ResourceInfrastructure, action, next)
}

func (r *DeploymentOrchestratorRouter) wrapUnsafe(next http.HandlerFunc) http.HandlerFunc {
	if r.idempMiddle == nil {
		return next
	}
	return r.idempMiddle.WrapRequired(constants.EndpointDeployments, next)
}

func onlyGet(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodGet {
			middleware.WriteMethodNotAllowed(w, req, http.MethodGet)
			return
		}
		next(w, req)
	}
}

func (r *DeploymentOrchestratorRouter) registerSettings(mux *http.ServeMux) {
	getSettings := r.guard(authz.ActionRead, r.handler.HandleGetSettings)
	putSettings := r.guard(authz.ActionWrite, r.handler.HandleUpdateSettings)
	mux.HandleFunc(constants.EndpointDeploymentSettings, func(w http.ResponseWriter, req *http.Request) {
		switch req.Method {
		case http.MethodGet:
			getSettings(w, req)
		case http.MethodPut:
			putSettings(w, req)
		default:
			middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodPut)
		}
	})
}

func (r *DeploymentOrchestratorRouter) wrapRoute(routeTpl string, next http.HandlerFunc) http.HandlerFunc {
	if r.idempMiddle == nil {
		return next
	}
	return r.idempMiddle.WrapRequired(routeTpl, next)
}

func allowMethod(method string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		if req.Method != method {
			middleware.WriteMethodNotAllowed(w, req, method)
			return
		}
		next(w, req)
	}
}

func (r *DeploymentOrchestratorRouter) RegisterRoutes(mux *http.ServeMux) {
	create := r.guard(authz.ActionWrite, r.wrapUnsafe(r.handler.HandleCreateDeployment))
	list := r.guard(authz.ActionRead, r.handler.HandleListDeployments)
	getByID := r.guard(authz.ActionRead, r.handler.HandleGetDeploymentByID)

	mux.HandleFunc(constants.EndpointDeploymentWorkloads, onlyGet(r.guard(authz.ActionRead, r.handler.HandleListWorkloads)))
	mux.HandleFunc(constants.EndpointDeploymentBuildOptions, onlyGet(r.guard(authz.ActionRead, r.handler.HandleBuildOptions)))
	r.registerSettings(mux)
	mux.HandleFunc(constants.EndpointDeployments, func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodPost {
			create(w, req)
			return
		}
		if req.Method == http.MethodGet {
			list(w, req)
			return
		}
		middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodPost)
	})
	rollback := r.guard(authz.ActionWrite, r.wrapUnsafe(r.handler.HandleRollbackDeployment))
	mux.HandleFunc(constants.EndpointDeploymentsPrefix, prefixHandler(rollback, getByID))
	r.registerAppsAndDeployRoutes(mux)
	r.registerBuildsAndComposeRoutes(mux)
}

func (r *DeploymentOrchestratorRouter) registerAppsAndDeployRoutes(mux *http.ServeMux) {
	mux.HandleFunc(constants.EndpointApps, r.readWriteHandler(constants.EndpointApps, r.handler.HandleListApplications, r.handler.HandleRegisterApplication))
	mux.HandleFunc(constants.EndpointAppByID, r.appItemHandler())
	mux.HandleFunc(constants.EndpointAppOverview, onlyGet(r.guard(authz.ActionRead, r.handler.HandleGetApplicationOverview)))
	mux.HandleFunc(constants.EndpointAppActivity, onlyGet(r.guard(authz.ActionRead, r.handler.HandleListApplicationActivity)))
	mux.HandleFunc(constants.EndpointAppConfiguration, onlyGet(r.guard(authz.ActionRead, r.handler.HandleGetApplicationConfiguration)))
	mux.HandleFunc(constants.EndpointAppStorage, onlyGet(r.guard(authz.ActionRead, r.handler.HandleGetApplicationStorage)))
	mux.HandleFunc(constants.EndpointAppEnvironments, r.readWriteHandler(constants.EndpointAppEnvironments, r.handler.HandleListAppEnvironments, r.handler.HandleCreateAppEnvironment))
	mux.HandleFunc(constants.EndpointAppDeployments, r.readWriteHandler(constants.EndpointAppDeployments, r.handler.HandleListAppDeployments, r.handler.HandleCreateAppDeployment))
	mux.HandleFunc(constants.EndpointDeploymentStatus, onlyGet(r.guard(authz.ActionRead, r.handler.HandleGetDeploymentStatus)))
	mux.HandleFunc(constants.EndpointDeploymentLogs, onlyGet(r.guard(authz.ActionRead, r.handler.HandleGetDeploymentLogs)))
	mux.HandleFunc(constants.EndpointDeploymentEvents, onlyGet(r.guard(authz.ActionRead, r.handler.HandleListDeploymentEvents)))
	mux.HandleFunc(constants.EndpointDeploymentDiff, onlyGet(r.guard(authz.ActionRead, r.handler.HandleGetDeploymentDiff)))
	mux.HandleFunc(constants.EndpointDeploymentCancel, allowMethod(http.MethodPost, r.guard(authz.ActionWrite, r.wrapRoute(constants.EndpointDeploymentCancel, r.handler.HandleCancelAppDeployment))))
}

func (r *DeploymentOrchestratorRouter) registerBuildsAndComposeRoutes(mux *http.ServeMux) {
	mux.HandleFunc(constants.EndpointAppBuilds, r.readWriteHandler(constants.EndpointAppBuilds, r.handler.HandleListAppBuilds, r.handler.HandleTriggerAppBuild))
	mux.HandleFunc(constants.EndpointBuildByID, onlyGet(r.guard(authz.ActionRead, r.handler.HandleGetBuild)))
	mux.HandleFunc(constants.EndpointBuildLogs, onlyGet(r.guard(authz.ActionRead, r.handler.HandleGetBuildLogs)))
	mux.HandleFunc(constants.EndpointBuildCancel, allowMethod(http.MethodPost, r.guard(authz.ActionWrite, r.wrapRoute(constants.EndpointBuildCancel, r.handler.HandleCancelBuild))))
	mux.HandleFunc(constants.EndpointBuildRetry, allowMethod(http.MethodPost, r.guard(authz.ActionWrite, r.wrapRoute(constants.EndpointBuildRetry, r.handler.HandleRetryBuild))))
	mux.HandleFunc(constants.EndpointBuildArtifacts, onlyGet(r.guard(authz.ActionRead, r.handler.HandleListBuildArtifacts)))
	mux.HandleFunc(constants.EndpointComposeProjects, r.readWriteHandler(constants.EndpointComposeProjects, r.handler.HandleListComposeProjects, r.handler.HandleCreateComposeProject))
	mux.HandleFunc(constants.EndpointComposeProjectByID, onlyGet(r.guard(authz.ActionRead, r.handler.HandleGetComposeProject)))
	mux.HandleFunc(constants.EndpointComposeProjectDeploy, allowMethod(http.MethodPost, r.guard(authz.ActionWrite, r.wrapRoute(constants.EndpointComposeProjectDeploy, r.handler.HandleDeployComposeProject))))
	mux.HandleFunc(constants.EndpointComposeProjectUp, allowMethod(http.MethodPost, r.guard(authz.ActionWrite, r.wrapRoute(constants.EndpointComposeProjectUp, r.handler.HandleComposeProjectUp))))
	mux.HandleFunc(constants.EndpointComposeProjectDown, allowMethod(http.MethodPost, r.guard(authz.ActionWrite, r.wrapRoute(constants.EndpointComposeProjectDown, r.handler.HandleComposeProjectDown))))
	mux.HandleFunc(constants.EndpointComposeProjectRestart, allowMethod(http.MethodPost, r.guard(authz.ActionWrite, r.wrapRoute(constants.EndpointComposeProjectRestart, r.handler.HandleRestartComposeProject))))
	mux.HandleFunc(constants.EndpointComposeProjectValidate, allowMethod(http.MethodPost, r.guard(authz.ActionWrite, r.wrapRoute(constants.EndpointComposeProjectValidate, r.handler.HandleValidateComposeProject))))
	mux.HandleFunc(constants.EndpointComposeProjectServices, onlyGet(r.guard(authz.ActionRead, r.handler.HandleListComposeServices)))
	mux.HandleFunc(constants.EndpointComposeProjectLogs, onlyGet(r.guard(authz.ActionRead, r.handler.HandleGetComposeProjectLogs)))
	mux.HandleFunc(constants.EndpointComposeProjectConfig, onlyGet(r.guard(authz.ActionRead, r.handler.HandleGetComposeProjectConfig)))
}

func (r *DeploymentOrchestratorRouter) readWriteHandler(routeTpl string, getFn, postFn http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		switch req.Method {
		case http.MethodGet:
			r.guard(authz.ActionRead, getFn)(w, req)
		case http.MethodPost:
			r.guard(authz.ActionWrite, r.wrapRoute(routeTpl, postFn))(w, req)
		default:
			middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodPost)
		}
	}
}

func (r *DeploymentOrchestratorRouter) appItemHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		switch req.Method {
		case http.MethodGet:
			r.guard(authz.ActionRead, r.handler.HandleGetApplication)(w, req)
		case http.MethodPatch:
			r.guard(authz.ActionWrite, r.wrapRoute(constants.EndpointAppByID, r.handler.HandleUpdateApplication))(w, req)
		case http.MethodDelete:
			r.guard(authz.ActionWrite, r.wrapRoute(constants.EndpointAppByID, r.handler.HandleDeleteApplication))(w, req)
		default:
			middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodPatch, http.MethodDelete)
		}
	}
}

func prefixHandler(rollback, getByID http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		if strings.HasSuffix(req.URL.Path, constants.EndpointDeploymentRollbackSuffix) {
			if req.Method != http.MethodPost {
				middleware.WriteMethodNotAllowed(w, req, http.MethodPost)
				return
			}
			rollback(w, req)
			return
		}
		if req.Method != http.MethodGet {
			middleware.WriteMethodNotAllowed(w, req, http.MethodGet)
			return
		}
		getByID(w, req)
	}
}

func (r *DeploymentOrchestratorRouter) KernelRoutes() []kernel.Route {
	out := []kernel.Route{
		{Method: http.MethodGet, Pattern: constants.EndpointDeploymentWorkloads, Handler: http.HandlerFunc(r.handler.HandleListWorkloads)},
		{Method: http.MethodGet, Pattern: constants.EndpointDeploymentBuildOptions, Handler: http.HandlerFunc(r.handler.HandleBuildOptions)},
		{Method: http.MethodGet, Pattern: constants.EndpointDeploymentSettings, Handler: http.HandlerFunc(r.handler.HandleGetSettings)},
		{Method: http.MethodPut, Pattern: constants.EndpointDeploymentSettings, Handler: http.HandlerFunc(r.handler.HandleUpdateSettings)},
		{Method: http.MethodPost, Pattern: constants.EndpointDeployments, Handler: http.HandlerFunc(r.handler.HandleCreateDeployment)},
		{Method: http.MethodGet, Pattern: constants.EndpointDeployments, Handler: http.HandlerFunc(r.handler.HandleListDeployments)},
		{Method: http.MethodPost, Pattern: constants.EndpointDeploymentsPrefix + "{id}" + constants.EndpointDeploymentRollbackSuffix, Handler: http.HandlerFunc(r.handler.HandleRollbackDeployment)},
		{Method: http.MethodGet, Pattern: constants.EndpointDeploymentsPrefix + "{id}", Handler: http.HandlerFunc(r.handler.HandleGetDeploymentByID)},
	}
	return append(append(out, r.appKernelRoutes()...), r.composeKernelRoutes()...)
}

func (r *DeploymentOrchestratorRouter) appKernelRoutes() []kernel.Route {
	return []kernel.Route{
		{Method: http.MethodPost, Pattern: constants.EndpointApps, Handler: http.HandlerFunc(r.handler.HandleRegisterApplication)},
		{Method: http.MethodGet, Pattern: constants.EndpointApps, Handler: http.HandlerFunc(r.handler.HandleListApplications)},
		{Method: http.MethodGet, Pattern: constants.EndpointAppByID, Handler: http.HandlerFunc(r.handler.HandleGetApplication)},
		{Method: http.MethodPatch, Pattern: constants.EndpointAppByID, Handler: http.HandlerFunc(r.handler.HandleUpdateApplication)},
		{Method: http.MethodDelete, Pattern: constants.EndpointAppByID, Handler: http.HandlerFunc(r.handler.HandleDeleteApplication)},
		{Method: http.MethodGet, Pattern: constants.EndpointAppOverview, Handler: http.HandlerFunc(r.handler.HandleGetApplicationOverview)},
		{Method: http.MethodGet, Pattern: constants.EndpointAppActivity, Handler: http.HandlerFunc(r.handler.HandleListApplicationActivity)},
		{Method: http.MethodGet, Pattern: constants.EndpointAppConfiguration, Handler: http.HandlerFunc(r.handler.HandleGetApplicationConfiguration)},
		{Method: http.MethodGet, Pattern: constants.EndpointAppStorage, Handler: http.HandlerFunc(r.handler.HandleGetApplicationStorage)},
		{Method: http.MethodGet, Pattern: constants.EndpointAppEnvironments, Handler: http.HandlerFunc(r.handler.HandleListAppEnvironments)},
		{Method: http.MethodPost, Pattern: constants.EndpointAppEnvironments, Handler: http.HandlerFunc(r.handler.HandleCreateAppEnvironment)},
		{Method: http.MethodPost, Pattern: constants.EndpointAppBuilds, Handler: http.HandlerFunc(r.handler.HandleTriggerAppBuild)},
		{Method: http.MethodGet, Pattern: constants.EndpointAppBuilds, Handler: http.HandlerFunc(r.handler.HandleListAppBuilds)},
		{Method: http.MethodGet, Pattern: constants.EndpointBuildByID, Handler: http.HandlerFunc(r.handler.HandleGetBuild)},
		{Method: http.MethodGet, Pattern: constants.EndpointBuildLogs, Handler: http.HandlerFunc(r.handler.HandleGetBuildLogs)},
		{Method: http.MethodPost, Pattern: constants.EndpointBuildCancel, Handler: http.HandlerFunc(r.handler.HandleCancelBuild)},
		{Method: http.MethodPost, Pattern: constants.EndpointBuildRetry, Handler: http.HandlerFunc(r.handler.HandleRetryBuild)},
		{Method: http.MethodGet, Pattern: constants.EndpointBuildArtifacts, Handler: http.HandlerFunc(r.handler.HandleListBuildArtifacts)},
		{Method: http.MethodPost, Pattern: constants.EndpointAppDeployments, Handler: http.HandlerFunc(r.handler.HandleCreateAppDeployment)},
		{Method: http.MethodGet, Pattern: constants.EndpointAppDeployments, Handler: http.HandlerFunc(r.handler.HandleListAppDeployments)},
		{Method: http.MethodGet, Pattern: constants.EndpointDeploymentStatus, Handler: http.HandlerFunc(r.handler.HandleGetDeploymentStatus)},
		{Method: http.MethodGet, Pattern: constants.EndpointDeploymentLogs, Handler: http.HandlerFunc(r.handler.HandleGetDeploymentLogs)},
		{Method: http.MethodGet, Pattern: constants.EndpointDeploymentEvents, Handler: http.HandlerFunc(r.handler.HandleListDeploymentEvents)},
		{Method: http.MethodGet, Pattern: constants.EndpointDeploymentDiff, Handler: http.HandlerFunc(r.handler.HandleGetDeploymentDiff)},
		{Method: http.MethodPost, Pattern: constants.EndpointDeploymentCancel, Handler: http.HandlerFunc(r.handler.HandleCancelAppDeployment)},
	}
}

func (r *DeploymentOrchestratorRouter) composeKernelRoutes() []kernel.Route {
	return []kernel.Route{
		{Method: http.MethodPost, Pattern: constants.EndpointComposeProjects, Handler: http.HandlerFunc(r.handler.HandleCreateComposeProject)},
		{Method: http.MethodGet, Pattern: constants.EndpointComposeProjects, Handler: http.HandlerFunc(r.handler.HandleListComposeProjects)},
		{Method: http.MethodGet, Pattern: constants.EndpointComposeProjectByID, Handler: http.HandlerFunc(r.handler.HandleGetComposeProject)},
		{Method: http.MethodPost, Pattern: constants.EndpointComposeProjectDeploy, Handler: http.HandlerFunc(r.handler.HandleDeployComposeProject)},
		{Method: http.MethodPost, Pattern: constants.EndpointComposeProjectUp, Handler: http.HandlerFunc(r.handler.HandleComposeProjectUp)},
		{Method: http.MethodPost, Pattern: constants.EndpointComposeProjectDown, Handler: http.HandlerFunc(r.handler.HandleComposeProjectDown)},
		{Method: http.MethodPost, Pattern: constants.EndpointComposeProjectRestart, Handler: http.HandlerFunc(r.handler.HandleRestartComposeProject)},
		{Method: http.MethodPost, Pattern: constants.EndpointComposeProjectValidate, Handler: http.HandlerFunc(r.handler.HandleValidateComposeProject)},
		{Method: http.MethodGet, Pattern: constants.EndpointComposeProjectServices, Handler: http.HandlerFunc(r.handler.HandleListComposeServices)},
		{Method: http.MethodGet, Pattern: constants.EndpointComposeProjectLogs, Handler: http.HandlerFunc(r.handler.HandleGetComposeProjectLogs)},
		{Method: http.MethodGet, Pattern: constants.EndpointComposeProjectConfig, Handler: http.HandlerFunc(r.handler.HandleGetComposeProjectConfig)},
	}
}
