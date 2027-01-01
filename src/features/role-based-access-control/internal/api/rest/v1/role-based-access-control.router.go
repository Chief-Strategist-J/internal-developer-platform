package restv1

import (
	"net/http"

	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability/instrument"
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

func (r *RBACRouter) guard(res authz.Resource, act authz.Action, next http.HandlerFunc) http.HandlerFunc {
	return r.rbacMiddle.RequirePermission(res, act, next)
}

func (r *RBACRouter) RegisterRoutes(mux *http.ServeMux) {
	r.registerAuthRoutes(mux)
	r.registerBindingRoutes(mux)
	r.registerRoleRoutes(mux)
	r.registerAccessRoutes(mux)
	r.registerPolicyGovernanceRoutes(mux)
}

func (r *RBACRouter) registerAuthRoutes(mux *http.ServeMux) {
	mux.HandleFunc(constants.EndpointAuthToken, allowMethod(http.MethodPost, r.handler.IssueToken))
	mux.HandleFunc(constants.EndpointAuthMe, r.guard(authz.ResourceAuth, authz.ActionRead, allowMethod(http.MethodGet, r.handler.GetCallerIdentity)))
	mux.HandleFunc(constants.EndpointAuthRevoke, r.guard(authz.ResourceAll, authz.ActionAll, r.wrapIdem(constants.EndpointAuthRevoke, allowMethod(http.MethodPost, r.handler.RevokeSession))))
	mux.HandleFunc(constants.EndpointAuthEvaluate, r.guard(authz.ResourceAuth, authz.ActionRead, allowMethod(http.MethodPost, r.handler.EvaluatePolicy)))
	mux.HandleFunc(constants.EndpointAuthJITGrants, r.guard(authz.ResourceAuth, authz.ActionRead, r.wrapIdem(constants.EndpointAuthJITGrants, r.jitGrantDispatch())))
	mux.HandleFunc(constants.EndpointAuthJITGrantsPrefix, r.guard(authz.ResourceAll, authz.ActionAll, r.wrapIdem(constants.EndpointAuthJITGrantsPrefix, allowMethod(http.MethodPost, r.handler.RevokeJITAccess))))
}

func (r *RBACRouter) jitGrantDispatch() http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		switch req.Method {
		case http.MethodPost:
			r.handler.RequestJITAccess(w, req)
		case http.MethodGet:
			r.handler.ListActiveGrants(w, req)
		default:
			middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodPost)
		}
	}
}

func (r *RBACRouter) registerRoleRoutes(mux *http.ServeMux) {
	list := r.guard(authz.ResourceAuth, authz.ActionRead, r.handler.ListRoles)
	create := r.guard(authz.ResourceAuth, authz.ActionWrite, r.wrapIdem(constants.EndpointAuthRoles, r.handler.CreateRole))
	update := r.guard(authz.ResourceAuth, authz.ActionWrite, r.wrapIdem(constants.EndpointAuthRolesPrefix, r.handler.UpdateRole))
	remove := r.guard(authz.ResourceAuth, authz.ActionWrite, r.wrapIdem(constants.EndpointAuthRolesPrefix, r.handler.DeleteRole))
	mux.HandleFunc(constants.EndpointAuthRoles, func(w http.ResponseWriter, req *http.Request) {
		switch req.Method {
		case http.MethodGet:
			list(w, req)
		case http.MethodPost:
			create(w, req)
		default:
			middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodPost)
		}
	})
	mux.HandleFunc(constants.EndpointAuthRolesPrefix, func(w http.ResponseWriter, req *http.Request) {
		switch req.Method {
		case http.MethodPatch:
			update(w, req)
		case http.MethodDelete:
			remove(w, req)
		default:
			middleware.WriteMethodNotAllowed(w, req, http.MethodDelete, http.MethodPatch)
		}
	})
}

func (r *RBACRouter) registerBindingRoutes(mux *http.ServeMux) {
	mux.HandleFunc(constants.EndpointAuthBindings, r.guard(authz.ResourceAuth, authz.ActionWrite, r.wrapIdem(constants.EndpointAuthBindings, r.bindingDispatch())))
	mux.HandleFunc(constants.EndpointAuthBindingsClaim, r.guard(authz.ResourceAuth, authz.ActionWrite, r.wrapIdem(constants.EndpointAuthBindingsClaim, allowMethod(http.MethodPost, r.handler.ClaimExclusiveRoleBinding))))
	mux.HandleFunc(constants.EndpointAuthBindingsPrefix, r.guard(authz.ResourceAuth, authz.ActionRead, allowMethod(http.MethodGet, r.handler.GetUserRoles)))
}

func (r *RBACRouter) bindingDispatch() http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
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
	}
}

func (r *RBACRouter) registerPolicyGovernanceRoutes(mux *http.ServeMux) {
	mux.HandleFunc(constants.EndpointRBACAuthorize, r.guard(authz.ResourceAuth, authz.ActionRead, allowMethod(http.MethodPost, r.handler.Authorize)))
	mux.HandleFunc(constants.EndpointRBACValidateHierarchy, r.guard(authz.ResourceAuth, authz.ActionWrite, allowMethod(http.MethodPost, r.handler.ValidateRoleHierarchy)))
	mux.HandleFunc(constants.EndpointRBACSidecarEvaluate, r.guard(authz.ResourceAuth, authz.ActionRead, allowMethod(http.MethodPost, instrument.TracedHandler(rbacHandlerSpanPrefix+".evaluate_sidecar_pdp", r.handler.EvaluateSidecarPDP))))
	mux.HandleFunc(constants.EndpointRBACLeastPrivilege, r.guard(authz.ResourceAuth, authz.ActionRead, allowMethod(http.MethodPost, instrument.TracedHandler(rbacHandlerSpanPrefix+".analyze_least_privilege", r.handler.AnalyzeLeastPrivilege))))
	mux.HandleFunc(constants.EndpointRBACLeastPrivPrune, r.guard(authz.ResourceAuth, authz.ActionWrite, r.wrapIdem(constants.EndpointRBACLeastPrivPrune, allowMethod(http.MethodPost, instrument.TracedHandler(rbacHandlerSpanPrefix+".prune_least_privilege", r.handler.PruneLeastPrivilege)))))
	mux.HandleFunc(constants.EndpointRBACEBPFEnforce, r.guard(authz.ResourceAuth, authz.ActionWrite, r.wrapIdem(constants.EndpointRBACEBPFEnforce, allowMethod(http.MethodPost, instrument.TracedHandler(rbacHandlerSpanPrefix+".enforce_ebpf_hook", r.handler.EnforceEBPFHook)))))
	mux.HandleFunc(constants.EndpointRBACLeasesEvaluate, r.guard(authz.ResourceAuth, authz.ActionRead, allowMethod(http.MethodPost, r.handler.EvaluateTaskLease)))
	mux.HandleFunc(constants.EndpointRBACJobsEvaluateDrift, r.guard(authz.ResourceAuth, authz.ActionRead, allowMethod(http.MethodPost, r.handler.EvaluateAsyncJobDrift)))
	mux.HandleFunc(constants.EndpointRBACSessionsStream, r.guard(authz.ResourceInfrastructure, authz.ActionExecute, allowMethod(http.MethodGet, r.handler.StreamTerminalSession)))
}

func (r *RBACRouter) registerAccessRoutes(mux *http.ServeMux) {
	list := r.guard(authz.ResourceAuth, authz.ActionRead, r.handler.ListAccessRequests)
	file := r.guard(authz.ResourceAuth, authz.ActionRead, r.wrapIdem(constants.EndpointAuthAccessRequests, r.handler.FileAccessRequest))
	mux.HandleFunc(constants.EndpointAuthAccessRequests, func(w http.ResponseWriter, req *http.Request) {
		switch req.Method {
		case http.MethodGet:
			list(w, req)
		case http.MethodPost:
			file(w, req)
		default:
			middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodPost)
		}
	})
	post := func(path string, action authz.Action, next http.HandlerFunc) {
		mux.HandleFunc(path, r.guard(authz.ResourceAuth, action, r.wrapIdem(path, allowMethod(http.MethodPost, next))))
	}
	post(constants.EndpointAuthAccessRequestsPrefix, authz.ActionRead, r.handler.DecideAccessRequest)
	post(constants.EndpointAuthJITGrantsExtend, authz.ActionWrite, r.handler.ExtendGuests)
	post(constants.EndpointAuthJITGrantsRevoke, authz.ActionWrite, r.handler.RevokeGuests)
	post(constants.EndpointAuthJITGrantsUndo, authz.ActionWrite, r.handler.UndoGuestExtension)
	mux.HandleFunc(constants.EndpointAuthJITGrantsPreview, r.guard(authz.ResourceAuth, authz.ActionWrite, allowMethod(http.MethodPost, r.handler.PreviewGuestExtension)))
	mux.HandleFunc(constants.EndpointAuthJITGuests, r.guard(authz.ResourceAuth, authz.ActionWrite, allowMethod(http.MethodGet, r.handler.ListGuestGrants)))
	mux.HandleFunc(constants.EndpointAuthAccessSummary, r.guard(authz.ResourceAuth, authz.ActionRead, allowMethod(http.MethodGet, r.handler.AccessSummary)))
	mux.HandleFunc(constants.EndpointAuthAccessSettings, r.guard(authz.ResourceAuth, authz.ActionWrite, r.wrapIdem(constants.EndpointAuthAccessSettings, allowMethod(http.MethodPut, r.handler.SaveAccessSettings))))
}
