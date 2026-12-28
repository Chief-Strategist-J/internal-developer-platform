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

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability/instrument"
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
	mux.HandleFunc(constants.EndpointApps, r.readWriteHandler(constants.EndpointApps, instrument.TracedHandler(contracts.SpanHandlerPrefix+"list_applications.handler", r.handler.HandleListApplications), instrument.TracedHandler(contracts.SpanHandlerPrefix+"register_application.handler", r.handler.HandleRegisterApplication)))
	mux.HandleFunc(constants.EndpointAppByID, r.appItemHandler())
	mux.HandleFunc(constants.EndpointAppOverview, onlyGet(r.guard(authz.ActionRead, instrument.TracedHandler(contracts.SpanHandlerPrefix+"get_application_overview.handler", r.handler.HandleGetApplicationOverview))))
	mux.HandleFunc(constants.EndpointAppActivity, onlyGet(r.guard(authz.ActionRead, instrument.TracedHandler(contracts.SpanHandlerPrefix+"list_application_activity.handler", r.handler.HandleListApplicationActivity))))
	mux.HandleFunc(constants.EndpointAppConfiguration, onlyGet(r.guard(authz.ActionRead, instrument.TracedHandler(contracts.SpanHandlerPrefix+"get_application_configuration.handler", r.handler.HandleGetApplicationConfiguration))))
	mux.HandleFunc(constants.EndpointAppStorage, onlyGet(r.guard(authz.ActionRead, instrument.TracedHandler(contracts.SpanHandlerPrefix+"get_application_storage.handler", r.handler.HandleGetApplicationStorage))))
	mux.HandleFunc(constants.EndpointAppEnvironments, r.readWriteHandler(constants.EndpointAppEnvironments, instrument.TracedHandler(contracts.SpanHandlerPrefix+"list_app_environments.handler", r.handler.HandleListAppEnvironments), instrument.TracedHandler(contracts.SpanHandlerPrefix+"create_app_environment.handler", r.handler.HandleCreateAppEnvironment)))
	mux.HandleFunc(constants.EndpointAppDeployments, r.readWriteHandler(constants.EndpointAppDeployments, instrument.TracedHandler(contracts.SpanHandlerPrefix+"list_app_deployments.handler", r.handler.HandleListAppDeployments), instrument.TracedHandler(contracts.SpanHandlerPrefix+"create_app_deployment.handler", r.handler.HandleCreateAppDeployment)))
	mux.HandleFunc(constants.EndpointDeploymentStatus, onlyGet(r.guard(authz.ActionRead, instrument.TracedHandler(contracts.SpanHandlerPrefix+"get_deployment_status.handler", r.handler.HandleGetDeploymentStatus))))
	mux.HandleFunc(constants.EndpointDeploymentLogs, onlyGet(r.guard(authz.ActionRead, instrument.TracedHandler(contracts.SpanHandlerPrefix+"get_deployment_logs.handler", r.handler.HandleGetDeploymentLogs))))
	mux.HandleFunc(constants.EndpointDeploymentEvents, onlyGet(r.guard(authz.ActionRead, instrument.TracedHandler(contracts.SpanHandlerPrefix+"list_deployment_events.handler", r.handler.HandleListDeploymentEvents))))
	mux.HandleFunc(constants.EndpointDeploymentDiff, onlyGet(r.guard(authz.ActionRead, instrument.TracedHandler(contracts.SpanHandlerPrefix+"get_deployment_diff.handler", r.handler.HandleGetDeploymentDiff))))
	mux.HandleFunc(constants.EndpointDeploymentCancel, allowMethod(http.MethodPost, r.guard(authz.ActionWrite, r.wrapRoute(constants.EndpointDeploymentCancel, instrument.TracedHandler(contracts.SpanHandlerPrefix+"cancel_app_deployment.handler", r.handler.HandleCancelAppDeployment)))))
	r.registerApprovalRoutes(mux)
}

func (r *DeploymentOrchestratorRouter) registerApprovalRoutes(mux *http.ServeMux) {
	mux.HandleFunc(constants.EndpointDeploymentApprovals, onlyGet(r.guard(authz.ActionRead, instrument.TracedHandler(contracts.SpanHandlerPrefix+"list_deployment_approvals.handler", r.handler.HandleListDeploymentApprovals))))
	mux.HandleFunc(constants.EndpointDeploymentApprove, allowMethod(http.MethodPost, r.guard(authz.ActionExecute, r.wrapRoute(constants.EndpointDeploymentApprove, instrument.TracedHandler(contracts.SpanHandlerPrefix+"approve_app_deployment.handler", r.handler.HandleApproveAppDeployment)))))
	mux.HandleFunc(constants.EndpointDeploymentReject, allowMethod(http.MethodPost, r.guard(authz.ActionExecute, r.wrapRoute(constants.EndpointDeploymentReject, instrument.TracedHandler(contracts.SpanHandlerPrefix+"reject_app_deployment.handler", r.handler.HandleRejectAppDeployment)))))
}

func (r *DeploymentOrchestratorRouter) registerBuildsAndComposeRoutes(mux *http.ServeMux) {
	mux.HandleFunc(constants.EndpointAppBuilds, r.readWriteHandler(constants.EndpointAppBuilds, instrument.TracedHandler(contracts.SpanHandlerPrefix+"list_app_builds.handler", r.handler.HandleListAppBuilds), instrument.TracedHandler(contracts.SpanHandlerPrefix+"trigger_app_build.handler", r.handler.HandleTriggerAppBuild)))
	mux.HandleFunc(constants.EndpointBuildByID, onlyGet(r.guard(authz.ActionRead, instrument.TracedHandler(contracts.SpanHandlerPrefix+"get_build.handler", r.handler.HandleGetBuild))))
	mux.HandleFunc(constants.EndpointBuildLogs, onlyGet(r.guard(authz.ActionRead, instrument.TracedHandler(contracts.SpanHandlerPrefix+"get_build_logs.handler", r.handler.HandleGetBuildLogs))))
	mux.HandleFunc(constants.EndpointBuildCancel, allowMethod(http.MethodPost, r.guard(authz.ActionWrite, r.wrapRoute(constants.EndpointBuildCancel, instrument.TracedHandler(contracts.SpanHandlerPrefix+"cancel_build.handler", r.handler.HandleCancelBuild)))))
	mux.HandleFunc(constants.EndpointBuildRetry, allowMethod(http.MethodPost, r.guard(authz.ActionWrite, r.wrapRoute(constants.EndpointBuildRetry, instrument.TracedHandler(contracts.SpanHandlerPrefix+"retry_build.handler", r.handler.HandleRetryBuild)))))
	mux.HandleFunc(constants.EndpointBuildArtifacts, onlyGet(r.guard(authz.ActionRead, instrument.TracedHandler(contracts.SpanHandlerPrefix+"list_build_artifacts.handler", r.handler.HandleListBuildArtifacts))))
	mux.HandleFunc(constants.EndpointComposeProjects, r.readWriteHandler(constants.EndpointComposeProjects, instrument.TracedHandler(contracts.SpanHandlerPrefix+"list_compose_projects.handler", r.handler.HandleListComposeProjects), instrument.TracedHandler(contracts.SpanHandlerPrefix+"create_compose_project.handler", r.handler.HandleCreateComposeProject)))
	mux.HandleFunc(constants.EndpointComposeProjectByID, onlyGet(r.guard(authz.ActionRead, instrument.TracedHandler(contracts.SpanHandlerPrefix+"get_compose_project.handler", r.handler.HandleGetComposeProject))))
	mux.HandleFunc(constants.EndpointComposeProjectDeploy, allowMethod(http.MethodPost, r.guard(authz.ActionWrite, r.wrapRoute(constants.EndpointComposeProjectDeploy, instrument.TracedHandler(contracts.SpanHandlerPrefix+"deploy_compose_project.handler", r.handler.HandleDeployComposeProject)))))
	mux.HandleFunc(constants.EndpointComposeProjectUp, allowMethod(http.MethodPost, r.guard(authz.ActionWrite, r.wrapRoute(constants.EndpointComposeProjectUp, instrument.TracedHandler(contracts.SpanHandlerPrefix+"compose_project_up.handler", r.handler.HandleComposeProjectUp)))))
	mux.HandleFunc(constants.EndpointComposeProjectDown, allowMethod(http.MethodPost, r.guard(authz.ActionWrite, r.wrapRoute(constants.EndpointComposeProjectDown, instrument.TracedHandler(contracts.SpanHandlerPrefix+"compose_project_down.handler", r.handler.HandleComposeProjectDown)))))
	mux.HandleFunc(constants.EndpointComposeProjectRestart, allowMethod(http.MethodPost, r.guard(authz.ActionWrite, r.wrapRoute(constants.EndpointComposeProjectRestart, instrument.TracedHandler(contracts.SpanHandlerPrefix+"restart_compose_project.handler", r.handler.HandleRestartComposeProject)))))
	mux.HandleFunc(constants.EndpointComposeProjectValidate, allowMethod(http.MethodPost, r.guard(authz.ActionWrite, r.wrapRoute(constants.EndpointComposeProjectValidate, instrument.TracedHandler(contracts.SpanHandlerPrefix+"validate_compose_project.handler", r.handler.HandleValidateComposeProject)))))
	mux.HandleFunc(constants.EndpointComposeProjectServices, onlyGet(r.guard(authz.ActionRead, instrument.TracedHandler(contracts.SpanHandlerPrefix+"list_compose_services.handler", r.handler.HandleListComposeServices))))
	mux.HandleFunc(constants.EndpointComposeProjectLogs, onlyGet(r.guard(authz.ActionRead, instrument.TracedHandler(contracts.SpanHandlerPrefix+"get_compose_project_logs.handler", r.handler.HandleGetComposeProjectLogs))))
	mux.HandleFunc(constants.EndpointComposeProjectConfig, onlyGet(r.guard(authz.ActionRead, instrument.TracedHandler(contracts.SpanHandlerPrefix+"get_compose_project_config.handler", r.handler.HandleGetComposeProjectConfig))))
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
			r.guard(authz.ActionRead, instrument.TracedHandler(contracts.SpanHandlerPrefix+"get_application.handler", r.handler.HandleGetApplication))(w, req)
		case http.MethodPatch:
			r.guard(authz.ActionWrite, r.wrapRoute(constants.EndpointAppByID, instrument.TracedHandler(contracts.SpanHandlerPrefix+"update_application.handler", r.handler.HandleUpdateApplication)))(w, req)
		case http.MethodDelete:
			r.guard(authz.ActionWrite, r.wrapRoute(constants.EndpointAppByID, instrument.TracedHandler(contracts.SpanHandlerPrefix+"delete_application.handler", r.handler.HandleDeleteApplication)))(w, req)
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
	out = append(append(out, r.appKernelRoutes()...), r.approvalKernelRoutes()...)
	return append(out, r.composeKernelRoutes()...)
}

func (r *DeploymentOrchestratorRouter) appKernelRoutes() []kernel.Route {
	return []kernel.Route{
		{Method: http.MethodPost, Pattern: constants.EndpointApps, Handler: http.HandlerFunc(instrument.TracedHandler(contracts.SpanHandlerPrefix+"register_application.handler", r.handler.HandleRegisterApplication))},
		{Method: http.MethodGet, Pattern: constants.EndpointApps, Handler: http.HandlerFunc(instrument.TracedHandler(contracts.SpanHandlerPrefix+"list_applications.handler", r.handler.HandleListApplications))},
		{Method: http.MethodGet, Pattern: constants.EndpointAppByID, Handler: http.HandlerFunc(instrument.TracedHandler(contracts.SpanHandlerPrefix+"get_application.handler", r.handler.HandleGetApplication))},
		{Method: http.MethodPatch, Pattern: constants.EndpointAppByID, Handler: http.HandlerFunc(instrument.TracedHandler(contracts.SpanHandlerPrefix+"update_application.handler", r.handler.HandleUpdateApplication))},
		{Method: http.MethodDelete, Pattern: constants.EndpointAppByID, Handler: http.HandlerFunc(instrument.TracedHandler(contracts.SpanHandlerPrefix+"delete_application.handler", r.handler.HandleDeleteApplication))},
		{Method: http.MethodGet, Pattern: constants.EndpointAppOverview, Handler: http.HandlerFunc(instrument.TracedHandler(contracts.SpanHandlerPrefix+"get_application_overview.handler", r.handler.HandleGetApplicationOverview))},
		{Method: http.MethodGet, Pattern: constants.EndpointAppActivity, Handler: http.HandlerFunc(instrument.TracedHandler(contracts.SpanHandlerPrefix+"list_application_activity.handler", r.handler.HandleListApplicationActivity))},
		{Method: http.MethodGet, Pattern: constants.EndpointAppConfiguration, Handler: http.HandlerFunc(instrument.TracedHandler(contracts.SpanHandlerPrefix+"get_application_configuration.handler", r.handler.HandleGetApplicationConfiguration))},
		{Method: http.MethodGet, Pattern: constants.EndpointAppStorage, Handler: http.HandlerFunc(instrument.TracedHandler(contracts.SpanHandlerPrefix+"get_application_storage.handler", r.handler.HandleGetApplicationStorage))},
		{Method: http.MethodGet, Pattern: constants.EndpointAppEnvironments, Handler: http.HandlerFunc(instrument.TracedHandler(contracts.SpanHandlerPrefix+"list_app_environments.handler", r.handler.HandleListAppEnvironments))},
		{Method: http.MethodPost, Pattern: constants.EndpointAppEnvironments, Handler: http.HandlerFunc(instrument.TracedHandler(contracts.SpanHandlerPrefix+"create_app_environment.handler", r.handler.HandleCreateAppEnvironment))},
		{Method: http.MethodPost, Pattern: constants.EndpointAppBuilds, Handler: http.HandlerFunc(instrument.TracedHandler(contracts.SpanHandlerPrefix+"trigger_app_build.handler", r.handler.HandleTriggerAppBuild))},
		{Method: http.MethodGet, Pattern: constants.EndpointAppBuilds, Handler: http.HandlerFunc(instrument.TracedHandler(contracts.SpanHandlerPrefix+"list_app_builds.handler", r.handler.HandleListAppBuilds))},
		{Method: http.MethodGet, Pattern: constants.EndpointBuildByID, Handler: http.HandlerFunc(instrument.TracedHandler(contracts.SpanHandlerPrefix+"get_build.handler", r.handler.HandleGetBuild))},
		{Method: http.MethodGet, Pattern: constants.EndpointBuildLogs, Handler: http.HandlerFunc(instrument.TracedHandler(contracts.SpanHandlerPrefix+"get_build_logs.handler", r.handler.HandleGetBuildLogs))},
		{Method: http.MethodPost, Pattern: constants.EndpointBuildCancel, Handler: http.HandlerFunc(instrument.TracedHandler(contracts.SpanHandlerPrefix+"cancel_build.handler", r.handler.HandleCancelBuild))},
		{Method: http.MethodPost, Pattern: constants.EndpointBuildRetry, Handler: http.HandlerFunc(instrument.TracedHandler(contracts.SpanHandlerPrefix+"retry_build.handler", r.handler.HandleRetryBuild))},
		{Method: http.MethodGet, Pattern: constants.EndpointBuildArtifacts, Handler: http.HandlerFunc(instrument.TracedHandler(contracts.SpanHandlerPrefix+"list_build_artifacts.handler", r.handler.HandleListBuildArtifacts))},
		{Method: http.MethodPost, Pattern: constants.EndpointAppDeployments, Handler: http.HandlerFunc(instrument.TracedHandler(contracts.SpanHandlerPrefix+"create_app_deployment.handler", r.handler.HandleCreateAppDeployment))},
		{Method: http.MethodGet, Pattern: constants.EndpointAppDeployments, Handler: http.HandlerFunc(instrument.TracedHandler(contracts.SpanHandlerPrefix+"list_app_deployments.handler", r.handler.HandleListAppDeployments))},
		{Method: http.MethodGet, Pattern: constants.EndpointDeploymentStatus, Handler: http.HandlerFunc(instrument.TracedHandler(contracts.SpanHandlerPrefix+"get_deployment_status.handler", r.handler.HandleGetDeploymentStatus))},
		{Method: http.MethodGet, Pattern: constants.EndpointDeploymentLogs, Handler: http.HandlerFunc(instrument.TracedHandler(contracts.SpanHandlerPrefix+"get_deployment_logs.handler", r.handler.HandleGetDeploymentLogs))},
		{Method: http.MethodGet, Pattern: constants.EndpointDeploymentEvents, Handler: http.HandlerFunc(instrument.TracedHandler(contracts.SpanHandlerPrefix+"list_deployment_events.handler", r.handler.HandleListDeploymentEvents))},
		{Method: http.MethodGet, Pattern: constants.EndpointDeploymentDiff, Handler: http.HandlerFunc(instrument.TracedHandler(contracts.SpanHandlerPrefix+"get_deployment_diff.handler", r.handler.HandleGetDeploymentDiff))},
		{Method: http.MethodPost, Pattern: constants.EndpointDeploymentCancel, Handler: http.HandlerFunc(instrument.TracedHandler(contracts.SpanHandlerPrefix+"cancel_app_deployment.handler", r.handler.HandleCancelAppDeployment))},
	}
}

func (r *DeploymentOrchestratorRouter) approvalKernelRoutes() []kernel.Route {
	return []kernel.Route{
		{Method: http.MethodGet, Pattern: constants.EndpointDeploymentApprovals, Handler: http.HandlerFunc(instrument.TracedHandler(contracts.SpanHandlerPrefix+"list_deployment_approvals.handler", r.handler.HandleListDeploymentApprovals))},
		{Method: http.MethodPost, Pattern: constants.EndpointDeploymentApprove, Handler: http.HandlerFunc(instrument.TracedHandler(contracts.SpanHandlerPrefix+"approve_app_deployment.handler", r.handler.HandleApproveAppDeployment))},
		{Method: http.MethodPost, Pattern: constants.EndpointDeploymentReject, Handler: http.HandlerFunc(instrument.TracedHandler(contracts.SpanHandlerPrefix+"reject_app_deployment.handler", r.handler.HandleRejectAppDeployment))},
	}
}

func (r *DeploymentOrchestratorRouter) composeKernelRoutes() []kernel.Route {
	return []kernel.Route{
		{Method: http.MethodPost, Pattern: constants.EndpointComposeProjects, Handler: http.HandlerFunc(instrument.TracedHandler(contracts.SpanHandlerPrefix+"create_compose_project.handler", r.handler.HandleCreateComposeProject))},
		{Method: http.MethodGet, Pattern: constants.EndpointComposeProjects, Handler: http.HandlerFunc(instrument.TracedHandler(contracts.SpanHandlerPrefix+"list_compose_projects.handler", r.handler.HandleListComposeProjects))},
		{Method: http.MethodGet, Pattern: constants.EndpointComposeProjectByID, Handler: http.HandlerFunc(instrument.TracedHandler(contracts.SpanHandlerPrefix+"get_compose_project.handler", r.handler.HandleGetComposeProject))},
		{Method: http.MethodPost, Pattern: constants.EndpointComposeProjectDeploy, Handler: http.HandlerFunc(instrument.TracedHandler(contracts.SpanHandlerPrefix+"deploy_compose_project.handler", r.handler.HandleDeployComposeProject))},
		{Method: http.MethodPost, Pattern: constants.EndpointComposeProjectUp, Handler: http.HandlerFunc(instrument.TracedHandler(contracts.SpanHandlerPrefix+"compose_project_up.handler", r.handler.HandleComposeProjectUp))},
		{Method: http.MethodPost, Pattern: constants.EndpointComposeProjectDown, Handler: http.HandlerFunc(instrument.TracedHandler(contracts.SpanHandlerPrefix+"compose_project_down.handler", r.handler.HandleComposeProjectDown))},
		{Method: http.MethodPost, Pattern: constants.EndpointComposeProjectRestart, Handler: http.HandlerFunc(instrument.TracedHandler(contracts.SpanHandlerPrefix+"restart_compose_project.handler", r.handler.HandleRestartComposeProject))},
		{Method: http.MethodPost, Pattern: constants.EndpointComposeProjectValidate, Handler: http.HandlerFunc(instrument.TracedHandler(contracts.SpanHandlerPrefix+"validate_compose_project.handler", r.handler.HandleValidateComposeProject))},
		{Method: http.MethodGet, Pattern: constants.EndpointComposeProjectServices, Handler: http.HandlerFunc(instrument.TracedHandler(contracts.SpanHandlerPrefix+"list_compose_services.handler", r.handler.HandleListComposeServices))},
		{Method: http.MethodGet, Pattern: constants.EndpointComposeProjectLogs, Handler: http.HandlerFunc(instrument.TracedHandler(contracts.SpanHandlerPrefix+"get_compose_project_logs.handler", r.handler.HandleGetComposeProjectLogs))},
		{Method: http.MethodGet, Pattern: constants.EndpointComposeProjectConfig, Handler: http.HandlerFunc(instrument.TracedHandler(contracts.SpanHandlerPrefix+"get_compose_project_config.handler", r.handler.HandleGetComposeProjectConfig))},
	}
}
