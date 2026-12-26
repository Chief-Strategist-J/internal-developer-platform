/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT STRATEGIES REST ROUTER (V.3 role 01)

1. Purpose:
   - Registers deployment strategies HTTP routes under ServeMux.
   - Enforces RBAC & Idempotency middleware integration.
2. Invariants:
   - Zero inline comments below header.
*/

package restv1

import (
	"net/http"

	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/kernel"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

type DeploymentStrategiesRouter struct {
	handler     *DeploymentStrategiesHandler
	rbacMiddle  *middleware.RBACMiddleware
	idempMiddle *middleware.IdempotencyMiddleware
	apps        *AppRolloutHandler
}

func NewDeploymentStrategiesRouter(
	handler *DeploymentStrategiesHandler,
	rbacM *middleware.RBACMiddleware,
	idempM *middleware.IdempotencyMiddleware,
) *DeploymentStrategiesRouter {
	return &DeploymentStrategiesRouter{
		handler:     handler,
		rbacMiddle:  rbacM,
		idempMiddle: idempM,
	}
}

func (r *DeploymentStrategiesRouter) RegisterRoutes(mux *http.ServeMux) {
	r.registerAppRollouts(mux)
	plansHandler := r.plansHTTPHandler()
	rolloutsHandler := r.rolloutsHTTPHandler()
	if r.idempMiddle != nil {
		plansHandler = r.idempMiddle.WrapRequired(constants.EndpointDeploymentStrategiesPlans, plansHandler)
		rolloutsHandler = r.idempMiddle.WrapRequired(constants.EndpointDeploymentStrategiesRollouts, rolloutsHandler)
	}
	if r.rbacMiddle != nil {
		mux.HandleFunc(constants.EndpointDeploymentStrategiesCatalog, r.rbacMiddle.RequirePermission(authz.ResourceInfrastructure, authz.ActionRead, r.handler.HandleListCatalog))
		mux.HandleFunc(constants.EndpointDeploymentStrategiesPlans, r.guardedPlans(plansHandler))
		start := r.rbacMiddle.RequirePermission(authz.ResourceInfrastructure, authz.ActionWrite, rolloutsHandler)
		list := r.rbacMiddle.RequirePermission(authz.ResourceInfrastructure, authz.ActionRead, r.handler.HandleListRollouts)
		mux.HandleFunc(constants.EndpointDeploymentStrategiesRollouts, func(w http.ResponseWriter, req *http.Request) {
			if req.Method == http.MethodGet {
				list(w, req)
				return
			}
			start(w, req)
		})
		read := r.rbacMiddle.RequirePermission(authz.ResourceInfrastructure, authz.ActionRead, rolloutsHandler)
		mux.HandleFunc(constants.EndpointDeploymentStrategiesPrefix, func(w http.ResponseWriter, req *http.Request) {
			if req.Method == http.MethodGet {
				read(w, req)
				return
			}
			start(w, req)
		})
		return
	}
	mux.HandleFunc(constants.EndpointDeploymentStrategiesCatalog, r.handler.HandleListCatalog)
	mux.HandleFunc(constants.EndpointDeploymentStrategiesPlans, plansHandler)
	mux.HandleFunc(constants.EndpointDeploymentStrategiesRollouts, rolloutsHandler)
	mux.HandleFunc(constants.EndpointDeploymentStrategiesPrefix, rolloutsHandler)
}

func (r *DeploymentStrategiesRouter) guardedPlans(create http.HandlerFunc) http.HandlerFunc {
	write := r.rbacMiddle.RequirePermission(authz.ResourceInfrastructure, authz.ActionWrite, create)
	list := r.rbacMiddle.RequirePermission(authz.ResourceInfrastructure, authz.ActionRead, r.handler.HandleListPlans)
	return func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodGet {
			list(w, req)
			return
		}
		write(w, req)
	}
}

func (r *DeploymentStrategiesRouter) plansHTTPHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		switch req.Method {
		case http.MethodPost:
			r.handler.HandleCreatePlan(w, req)
		case http.MethodGet:
			r.handler.HandleListPlans(w, req)
		default:
			middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodPost)
		}
	}
}

func (r *DeploymentStrategiesRouter) rolloutsHTTPHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		switch req.Method {
		case http.MethodPost:
			r.handler.HandleStartRollout(w, req)
		case http.MethodGet:
			r.handler.HandleGetRollout(w, req)
		default:
			middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodPost)
		}
	}
}

func (r *DeploymentStrategiesRouter) KernelRoutes() []kernel.Route {
	return append(r.appRolloutRoutes(), []kernel.Route{
		{Method: http.MethodPost, Pattern: constants.EndpointDeploymentStrategiesPlans, Handler: http.HandlerFunc(r.handler.HandleCreatePlan)},
		{Method: http.MethodGet, Pattern: constants.EndpointDeploymentStrategiesPlans, Handler: http.HandlerFunc(r.handler.HandleListPlans)},
		{Method: http.MethodGet, Pattern: constants.EndpointDeploymentStrategiesCatalog, Handler: http.HandlerFunc(r.handler.HandleListCatalog)},
		{Method: http.MethodPost, Pattern: constants.EndpointDeploymentStrategiesRollouts, Handler: http.HandlerFunc(r.handler.HandleStartRollout)},
		{Method: http.MethodGet, Pattern: constants.EndpointDeploymentStrategiesRollouts, Handler: http.HandlerFunc(r.handler.HandleListRollouts)},
		{Method: http.MethodGet, Pattern: constants.EndpointDeploymentStrategiesRollout, Handler: http.HandlerFunc(r.handler.HandleGetRollout)},
	}...)
}
