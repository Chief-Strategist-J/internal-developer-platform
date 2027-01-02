/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVICE TEMPLATES REST ROUTER (V.3 role 01, G-05, G-06)

 1. Role:
    - Registers /api/v1/service-templates REST endpoints on http.ServeMux.
    - Binds RBACMiddleware (authz.ResourceServiceCatalog) and IdempotencyMiddleware (WrapRequired on POSTs).
 2. Invariants:
    - Zero inline comments below package; <= 30 lines and <= 5 params per function.
*/
package restv1

import (
	"net/http"
	"strings"

	"internal-developer-platform/src/features/service-templates/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

type ServiceTemplatesRouter struct {
	handler     *ServiceTemplatesHandler
	rbacMiddle  *middleware.RBACMiddleware
	idempMiddle *middleware.IdempotencyMiddleware
}

func NewServiceTemplatesRouter(
	h *ServiceTemplatesHandler,
	rbacMW *middleware.RBACMiddleware,
	idempMW *middleware.IdempotencyMiddleware,
) *ServiceTemplatesRouter {
	return &ServiceTemplatesRouter{handler: h, rbacMiddle: rbacMW, idempMiddle: idempMW}
}

func (r *ServiceTemplatesRouter) RegisterRoutes(mux *http.ServeMux) {
	r.registerRoute(mux, contracts.RouteServiceTemplatesLineage, authz.ActionRead, r.buildLineageHandler())
	mux.HandleFunc(contracts.RouteServiceTemplatesInstPrefix, r.buildInstantiationHandler())
	mux.HandleFunc(contracts.RouteServiceTemplatesUpgradesPrefix, r.buildUpgradeHandler())
	mux.HandleFunc(contracts.RouteServiceTemplates, r.buildCollectionHandler())
	mux.HandleFunc(contracts.RouteServiceTemplatesSettings, r.buildSettingsHandler())
	mux.HandleFunc(contracts.RouteServiceTemplatesPrefix, r.buildTemplateSubresourceHandler())
}

func (r *ServiceTemplatesRouter) wrapIdem(routeTpl string, next http.HandlerFunc) http.HandlerFunc {
	if r.idempMiddle == nil {
		return next
	}
	return r.idempMiddle.WrapRequired(routeTpl, next)
}

func (r *ServiceTemplatesRouter) registerRoute(mux *http.ServeMux, pattern string, action authz.Action, h http.HandlerFunc) {
	mux.HandleFunc(pattern, r.withRBAC(action, h))
}

func (r *ServiceTemplatesRouter) withRBAC(action authz.Action, h http.HandlerFunc) http.HandlerFunc {
	if r.rbacMiddle != nil {
		return r.rbacMiddle.RequirePermission(authz.ResourceServiceCatalog, action, h)
	}
	return h
}

func (r *ServiceTemplatesRouter) buildCollectionHandler() http.HandlerFunc {
	readH := r.withRBAC(authz.ActionRead, r.handler.ListTemplates)
	writeH := r.withRBAC(authz.ActionWrite, r.wrapIdem(contracts.RouteServiceTemplates, r.handler.PublishTemplate))
	return func(w http.ResponseWriter, req *http.Request) {
		switch req.Method {
		case http.MethodGet:
			readH(w, req)
		case http.MethodPost:
			writeH(w, req)
		default:
			middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodPost)
		}
	}
}

func (r *ServiceTemplatesRouter) buildTemplateSubresourceHandler() http.HandlerFunc {
	getH := r.withRBAC(authz.ActionRead, r.handler.GetTemplate)
	lcH := r.withRBAC(authz.ActionWrite, r.wrapIdem(contracts.RouteServiceTemplatesPrefix+":lifecycle", r.handler.TransitionLifecycle))
	instH := r.withRBAC(authz.ActionWrite, r.wrapIdem(contracts.RouteServiceTemplatesPrefix+":instantiate", r.handler.InstantiateTemplate))
	upgH := r.withRBAC(authz.ActionWrite, r.wrapIdem(contracts.RouteServiceTemplatesPrefix+":upgrade-fleet", r.handler.TriggerFleetUpgrade))
	return func(w http.ResponseWriter, req *http.Request) {
		tail := strings.TrimPrefix(req.URL.Path, contracts.RouteServiceTemplatesPrefix)
		switch {
		case req.Method == http.MethodGet && !strings.Contains(tail, ":"):
			getH(w, req)
		case req.Method == http.MethodPost && strings.HasSuffix(tail, ":lifecycle"):
			lcH(w, req)
		case req.Method == http.MethodPost && strings.HasSuffix(tail, ":instantiate"):
			instH(w, req)
		case req.Method == http.MethodPost && strings.HasSuffix(tail, ":upgrade-fleet"):
			upgH(w, req)
		default:
			middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodPost)
		}
	}
}

func (r *ServiceTemplatesRouter) buildInstantiationHandler() http.HandlerFunc {
	getH := r.withRBAC(authz.ActionRead, r.handler.GetScaffoldRequest)
	obsH := r.withRBAC(authz.ActionWrite, r.wrapIdem(contracts.RouteServiceTemplatesInstPrefix+":workload-status", r.handler.ObserveWorkloadStatus))
	return func(w http.ResponseWriter, req *http.Request) {
		tail := strings.TrimPrefix(req.URL.Path, contracts.RouteServiceTemplatesInstPrefix)
		if req.Method == http.MethodGet && !strings.Contains(tail, ":") {
			getH(w, req)
			return
		}
		if req.Method == http.MethodPost && strings.HasSuffix(tail, ":workload-status") {
			obsH(w, req)
			return
		}
		middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodPost)
	}
}

func (r *ServiceTemplatesRouter) buildLineageHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodGet {
			r.handler.ListLineage(w, req)
			return
		}
		middleware.WriteMethodNotAllowed(w, req, http.MethodGet)
	}
}

func (r *ServiceTemplatesRouter) buildUpgradeHandler() http.HandlerFunc {
	getH := r.withRBAC(authz.ActionRead, r.handler.GetUpgradePR)
	resH := r.withRBAC(authz.ActionWrite, r.wrapIdem(contracts.RouteServiceTemplatesUpgradesPrefix+":resolve", r.handler.ResolveUpgradePR))
	return func(w http.ResponseWriter, req *http.Request) {
		tail := strings.TrimPrefix(req.URL.Path, contracts.RouteServiceTemplatesUpgradesPrefix)
		if req.Method == http.MethodGet && !strings.Contains(tail, ":") {
			getH(w, req)
			return
		}
		if req.Method == http.MethodPost && strings.HasSuffix(tail, ":resolve") {
			resH(w, req)
			return
		}
		middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodPost)
	}
}

func (r *ServiceTemplatesRouter) buildSettingsHandler() http.HandlerFunc {
	readH := r.withRBAC(authz.ActionRead, r.handler.GetPolicySettings)
	writeH := r.withRBAC(authz.ActionWrite, r.requireTenantAdmin(r.handler.SavePolicySettings))
	return func(w http.ResponseWriter, req *http.Request) {
		switch req.Method {
		case http.MethodGet:
			readH(w, req)
		case http.MethodPut:
			writeH(w, req)
		default:
			middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodPut)
		}
	}
}

func (r *ServiceTemplatesRouter) requireTenantAdmin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		if r.rbacMiddle == nil || !r.rbacMiddle.Allows(req.Context(), middleware.GetSubjectFromContext(req.Context()), authz.ResourceAuth, authz.ActionWrite) {
			middleware.WriteProblem(w, req, http.StatusForbidden, constants.ErrCodeForbidden, contracts.MsgPolicyAdmin)
			return
		}
		next(w, req)
	}
}
