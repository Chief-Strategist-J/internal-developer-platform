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
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

type DeploymentOrchestratorRouter struct {
	handler     *DeploymentOrchestratorHandler
	rbacMiddle  *middleware.RBACMiddleware
	idempMiddle *middleware.IdempotencyMiddleware
	decisions   *DecisionRecordHandler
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
	r.registerInventory(mux)
	r.registerSettings(mux)
	r.registerDeploymentCollection(mux)
	r.registerDeploymentByID(mux)
	r.registerAppsAndDeployRoutes(mux)
	r.registerBuildsAndComposeRoutes(mux)
	r.registerDecisionRoutes(mux)
}

func (r *DeploymentOrchestratorRouter) registerInventory(mux *http.ServeMux) {
	listWorkloads := r.guard(authz.ActionRead, r.handler.HandleListWorkloads)
	teardown := r.guard(authz.ActionWrite, r.handler.HandleTeardownWorkload)
	mux.HandleFunc(constants.EndpointDeploymentWorkloads, func(w http.ResponseWriter, req *http.Request) {
		switch req.Method {
		case http.MethodGet:
			listWorkloads(w, req)
		case http.MethodDelete:
			teardown(w, req)
		default:
			middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodDelete)
		}
	})
	mux.HandleFunc(constants.EndpointDeploymentImages, onlyGet(r.guard(authz.ActionRead, r.handler.HandleListImages)))
	mux.HandleFunc(constants.EndpointDeploymentBuildOptions, onlyGet(r.guard(authz.ActionRead, r.handler.HandleBuildOptions)))
}

func (r *DeploymentOrchestratorRouter) registerDeploymentCollection(mux *http.ServeMux) {
	create := r.guard(authz.ActionWrite, r.wrapUnsafe(r.handler.HandleCreateDeployment))
	list := r.guard(authz.ActionRead, r.handler.HandleListDeployments)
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
}

func (r *DeploymentOrchestratorRouter) registerDeploymentByID(mux *http.ServeMux) {
	getByID := r.guard(authz.ActionRead, r.handler.HandleGetDeploymentByID)
	rollback := r.guard(authz.ActionWrite, r.wrapUnsafe(r.handler.HandleRollbackDeployment))
	deleteImage := r.guard(authz.ActionWrite, r.handler.HandleDeleteRunImage)
	byID := prefixHandler(rollback, getByID)
	mux.HandleFunc(constants.EndpointDeploymentsPrefix, func(w http.ResponseWriter, req *http.Request) {
		if !strings.HasSuffix(req.URL.Path, constants.EndpointDeploymentImageSuffix) {
			byID(w, req)
			return
		}
		if req.Method != http.MethodDelete {
			middleware.WriteMethodNotAllowed(w, req, http.MethodDelete)
			return
		}
		deleteImage(w, req)
	})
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
