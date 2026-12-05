package restv1

import (
	"net/http"

	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

type RBACRouter struct {
	handler     *RBACHandler
	rbacMiddle  *middleware.RBACMiddleware
	idempMiddle *middleware.IdempotencyMiddleware
}

func NewRBACRouter(h *RBACHandler, m *middleware.RBACMiddleware) *RBACRouter {
	return NewRBACRouterWithIdempotency(h, m, nil)
}

func NewRBACRouterWithIdempotency(h *RBACHandler, m *middleware.RBACMiddleware, idemp *middleware.IdempotencyMiddleware) *RBACRouter {
	return &RBACRouter{
		handler:     h,
		rbacMiddle:  m,
		idempMiddle: idemp,
	}
}

func (r *RBACRouter) wrapIdem(routeTpl string, next http.HandlerFunc) http.HandlerFunc {
	if r.idempMiddle == nil {
		return next
	}
	return r.idempMiddle.WrapRequired(routeTpl, next)
}

func allowMethod(method string, fn http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		if req.Method == method {
			fn(w, req)
			return
		}
		middleware.WriteMethodNotAllowed(w, req, method)
	}
}

func (r *RBACRouter) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc(constants.EndpointAuthToken, allowMethod(http.MethodPost, r.handler.IssueToken))

	mux.HandleFunc(constants.EndpointAuthMe, r.rbacMiddle.RequirePermission(
		authz.ResourceAuth,
		authz.ActionRead,
		allowMethod(http.MethodGet, r.handler.GetCallerIdentity),
	))

	mux.HandleFunc(constants.EndpointAuthRevoke, r.rbacMiddle.RequirePermission(
		authz.ResourceAll,
		authz.ActionAll,
		r.wrapIdem(constants.EndpointAuthRevoke, allowMethod(http.MethodPost, r.handler.RevokeSession)),
	))

	mux.HandleFunc(constants.EndpointAuthEvaluate, r.rbacMiddle.RequirePermission(
		authz.ResourceAuth,
		authz.ActionRead,
		allowMethod(http.MethodPost, r.handler.EvaluatePolicy),
	))

	jitHandler := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		switch req.Method {
		case http.MethodPost:
			r.handler.RequestJITAccess(w, req)
		case http.MethodGet:
			r.handler.ListActiveGrants(w, req)
		default:
			middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodPost)
		}
	})
	mux.HandleFunc(constants.EndpointAuthJITGrants, r.rbacMiddle.RequirePermission(
		authz.ResourceAuth,
		authz.ActionRead,
		r.wrapIdem(constants.EndpointAuthJITGrants, jitHandler),
	))

	mux.HandleFunc(constants.EndpointAuthJITGrantsPrefix, r.rbacMiddle.RequirePermission(
		authz.ResourceAll,
		authz.ActionAll,
		r.wrapIdem(constants.EndpointAuthJITGrantsPrefix, allowMethod(http.MethodPost, r.handler.RevokeJITAccess)),
	))

	bindingHandler := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		switch req.Method {
		case http.MethodPost:
			r.handler.BindUserRole(w, req)
		case http.MethodDelete:
			r.handler.UnbindUserRole(w, req)
		case http.MethodGet:
			r.handler.GetUserRoles(w, req)
		default:
			middleware.WriteMethodNotAllowed(w, req, http.MethodDelete, http.MethodGet, http.MethodPost)
		}
	})
	mux.HandleFunc(constants.EndpointAuthBindings, r.rbacMiddle.RequirePermission(
		authz.ResourceAuth,
		authz.ActionWrite,
		r.wrapIdem(constants.EndpointAuthBindings, bindingHandler),
	))

	mux.HandleFunc(constants.EndpointAuthBindingsClaim, r.rbacMiddle.RequirePermission(
		authz.ResourceAuth,
		authz.ActionWrite,
		r.wrapIdem(constants.EndpointAuthBindingsClaim, allowMethod(http.MethodPost, r.handler.ClaimExclusiveRoleBinding)),
	))

	mux.HandleFunc(constants.EndpointAuthBindingsPrefix, r.rbacMiddle.RequirePermission(
		authz.ResourceAuth,
		authz.ActionRead,
		allowMethod(http.MethodGet, r.handler.GetUserRoles),
	))

	mux.HandleFunc(constants.EndpointRBACAuthorize, r.rbacMiddle.RequirePermission(
		authz.ResourceAuth,
		authz.ActionRead,
		allowMethod(http.MethodPost, r.handler.Authorize),
	))

	mux.HandleFunc(constants.EndpointRBACValidateHierarchy, r.rbacMiddle.RequirePermission(
		authz.ResourceAuth,
		authz.ActionWrite,
		allowMethod(http.MethodPost, r.handler.ValidateRoleHierarchy),
	))

	mux.HandleFunc(constants.EndpointRBACSidecarEvaluate, r.rbacMiddle.RequirePermission(
		authz.ResourceAuth,
		authz.ActionRead,
		allowMethod(http.MethodPost, r.handler.EvaluateSidecarPDP),
	))

	mux.HandleFunc(constants.EndpointRBACLeastPrivilege, r.rbacMiddle.RequirePermission(
		authz.ResourceAuth,
		authz.ActionRead,
		allowMethod(http.MethodPost, r.handler.AnalyzeLeastPrivilege),
	))

	mux.HandleFunc(constants.EndpointRBACLeastPrivPrune, r.rbacMiddle.RequirePermission(
		authz.ResourceAuth,
		authz.ActionWrite,
		r.wrapIdem(constants.EndpointRBACLeastPrivPrune, allowMethod(http.MethodPost, r.handler.PruneLeastPrivilege)),
	))

	mux.HandleFunc(constants.EndpointRBACEBPFEnforce, r.rbacMiddle.RequirePermission(
		authz.ResourceAuth,
		authz.ActionWrite,
		r.wrapIdem(constants.EndpointRBACEBPFEnforce, allowMethod(http.MethodPost, r.handler.EnforceEBPFHook)),
	))

	mux.HandleFunc(constants.EndpointRBACLeasesEvaluate, r.rbacMiddle.RequirePermission(
		authz.ResourceAuth,
		authz.ActionRead,
		allowMethod(http.MethodPost, r.handler.EvaluateTaskLease),
	))

	mux.HandleFunc(constants.EndpointRBACJobsEvaluateDrift, r.rbacMiddle.RequirePermission(
		authz.ResourceAuth,
		authz.ActionRead,
		allowMethod(http.MethodPost, r.handler.EvaluateAsyncJobDrift),
	))

	mux.HandleFunc(constants.EndpointRBACSessionsStream, r.rbacMiddle.RequirePermission(
		authz.ResourceInfrastructure,
		authz.ActionExecute,
		allowMethod(http.MethodGet, r.handler.StreamTerminalSession),
	))
}
