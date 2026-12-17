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
			w.Header().Set("Allow", http.MethodGet+", "+http.MethodPut)
			http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
		}
	})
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
	return []kernel.Route{
		{Method: http.MethodGet, Pattern: constants.EndpointDeploymentWorkloads, Handler: http.HandlerFunc(r.handler.HandleListWorkloads)},
		{Method: http.MethodGet, Pattern: constants.EndpointDeploymentBuildOptions, Handler: http.HandlerFunc(r.handler.HandleBuildOptions)},
		{Method: http.MethodGet, Pattern: constants.EndpointDeploymentSettings, Handler: http.HandlerFunc(r.handler.HandleGetSettings)},
		{Method: http.MethodPut, Pattern: constants.EndpointDeploymentSettings, Handler: http.HandlerFunc(r.handler.HandleUpdateSettings)},
		{Method: http.MethodPost, Pattern: constants.EndpointDeployments, Handler: http.HandlerFunc(r.handler.HandleCreateDeployment)},
		{Method: http.MethodGet, Pattern: constants.EndpointDeployments, Handler: http.HandlerFunc(r.handler.HandleListDeployments)},
		{Method: http.MethodPost, Pattern: constants.EndpointDeploymentsPrefix + "{id}" + constants.EndpointDeploymentRollbackSuffix, Handler: http.HandlerFunc(r.handler.HandleRollbackDeployment)},
		{Method: http.MethodGet, Pattern: constants.EndpointDeploymentsPrefix + "{id}", Handler: http.HandlerFunc(r.handler.HandleGetDeploymentByID)},
	}
}
