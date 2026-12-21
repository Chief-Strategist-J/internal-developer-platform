/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SECRETS MANAGEMENT REST ROUTER (V.3 role 01)

 1. Role:
    - Mounts the management routes behind RBAC (resource "secrets") and required idempotency on writes.
 2. Invariants:
    - Fails closed: without an RBAC middleware every route answers 503.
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

type SecretsRouter struct {
	handler *SecretsHandler
	rbac    *middleware.RBACMiddleware
	idemp   *middleware.IdempotencyMiddleware
}

func NewSecretsRouter(handler *SecretsHandler, rbac *middleware.RBACMiddleware, idemp *middleware.IdempotencyMiddleware) *SecretsRouter {
	return &SecretsRouter{handler: handler, rbac: rbac, idemp: idemp}
}

func (r *SecretsRouter) guard(action authz.Action, next http.HandlerFunc) http.HandlerFunc {
	if r.rbac == nil {
		return func(w http.ResponseWriter, req *http.Request) {
			middleware.WriteProblem(w, req, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", "authorization capability unavailable")
		}
	}
	return r.rbac.RequirePermission(authz.ResourceSecrets, action, next)
}

func (r *SecretsRouter) unsafe(route string, next http.HandlerFunc) http.HandlerFunc {
	return r.guard(commandAction(route), r.idemp.WrapRequired(route, next))
}

func commandAction(route string) authz.Action {
	if route == constants.EndpointSecretsTenantKey || route == constants.EndpointSecretsDatabaseRoles {
		return authz.ActionManageSecrets
	}
	return authz.ActionWrite
}

func (r *SecretsRouter) methodNotAllowed(w http.ResponseWriter, req *http.Request, allowed ...string) {
	r.guard(authz.ActionRead, func(w http.ResponseWriter, req *http.Request) {
		middleware.WriteMethodNotAllowed(w, req, allowed...)
	})(w, req)
}

func (r *SecretsRouter) RegisterRoutes(mux *http.ServeMux) {
	list := r.guard(authz.ActionRead, r.handler.HandleList)
	create := r.unsafe(constants.EndpointSecrets, r.handler.HandleCreate)
	mux.HandleFunc(constants.EndpointSecrets, func(w http.ResponseWriter, req *http.Request) {
		switch req.Method {
		case http.MethodGet:
			list(w, req)
		case http.MethodPost:
			create(w, req)
		default:
			r.methodNotAllowed(w, req, http.MethodGet, http.MethodPost)
		}
	})
	r.registerLeases(mux)
	for _, route := range r.commandRoutes() {
		mux.HandleFunc(route.Pattern, r.postOnly(r.unsafe(route.Pattern, route.Handler.(http.Handler).ServeHTTP)))
	}
}

func (r *SecretsRouter) registerLeases(mux *http.ServeMux) {
	list := r.guard(authz.ActionRead, r.handler.HandleListLeases)
	issue := r.guard(authz.ActionIssueLease, r.idemp.WrapRequired(constants.EndpointSecretsLeases, r.handler.HandleIssueLease))
	retrieve := r.guard(authz.ActionIssueLease, r.idemp.WrapRequired(constants.EndpointSecretsLeaseRetrieve, r.handler.HandleRetrievePassword))
	mux.HandleFunc(constants.EndpointSecretsLeaseRetrieve, r.postOnly(retrieve))
	mux.HandleFunc(constants.EndpointSecretsLeases, func(w http.ResponseWriter, req *http.Request) {
		switch req.Method {
		case http.MethodGet:
			list(w, req)
		case http.MethodPost:
			issue(w, req)
		default:
			r.methodNotAllowed(w, req, http.MethodGet, http.MethodPost)
		}
	})
}

func (r *SecretsRouter) postOnly(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodPost {
			r.methodNotAllowed(w, req, http.MethodPost)
			return
		}
		next(w, req)
	}
}

func (r *SecretsRouter) commandRoutes() []kernel.Route {
	return []kernel.Route{
		{Method: http.MethodPost, Pattern: constants.EndpointSecretsPutVersion, Handler: http.HandlerFunc(r.handler.HandlePutVersion)},
		{Method: http.MethodPost, Pattern: constants.EndpointSecretsRevoke, Handler: http.HandlerFunc(r.handler.HandleRevoke)},
		{Method: http.MethodPost, Pattern: constants.EndpointSecretsTenantKey, Handler: http.HandlerFunc(r.handler.HandleRegisterKey)},
		{Method: http.MethodPost, Pattern: constants.EndpointSecretsDatabaseRoles, Handler: http.HandlerFunc(r.handler.HandleCreateDatabaseRole)},
		{Method: http.MethodPost, Pattern: constants.EndpointSecretsLeaseRenew, Handler: http.HandlerFunc(r.handler.HandleRenewLease)},
		{Method: http.MethodPost, Pattern: constants.EndpointSecretsLeaseRevoke, Handler: http.HandlerFunc(r.handler.HandleRevokeLease)},
	}
}

func (r *SecretsRouter) KernelRoutes() []kernel.Route {
	routes := []kernel.Route{
		{Method: http.MethodGet, Pattern: constants.EndpointSecrets, Handler: r.guard(authz.ActionRead, r.handler.HandleList)},
		{Method: http.MethodPost, Pattern: constants.EndpointSecrets, Handler: r.unsafe(constants.EndpointSecrets, r.handler.HandleCreate)},
		{Method: http.MethodGet, Pattern: constants.EndpointSecretsLeases, Handler: r.guard(authz.ActionRead, r.handler.HandleListLeases)},
		{Method: http.MethodPost, Pattern: constants.EndpointSecretsLeases, Handler: r.guard(authz.ActionIssueLease, r.idemp.WrapRequired(constants.EndpointSecretsLeases, r.handler.HandleIssueLease))},
		{Method: http.MethodPost, Pattern: constants.EndpointSecretsLeaseRetrieve, Handler: r.guard(authz.ActionIssueLease, r.idemp.WrapRequired(constants.EndpointSecretsLeaseRetrieve, r.handler.HandleRetrievePassword))},
	}
	for _, route := range r.commandRoutes() {
		route.Handler = r.unsafe(route.Pattern, route.Handler.(http.Handler).ServeHTTP)
		routes = append(routes, route)
	}
	return routes
}
