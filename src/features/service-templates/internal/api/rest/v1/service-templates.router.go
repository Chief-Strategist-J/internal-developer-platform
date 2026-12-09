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
	r.registerRoute(mux, contracts.RouteServiceTemplatesInstPrefix, authz.ActionWrite, r.wrapIdem(contracts.RouteServiceTemplatesInstPrefix, r.buildInstantiationHandler()))
	r.registerRoute(mux, contracts.RouteServiceTemplatesUpgradesPrefix, authz.ActionWrite, r.wrapIdem(contracts.RouteServiceTemplatesUpgradesPrefix, r.buildUpgradeHandler()))
	r.registerRoute(mux, contracts.RouteServiceTemplates, authz.ActionWrite, r.wrapIdem(contracts.RouteServiceTemplates, r.buildCollectionHandler()))
	r.registerRoute(mux, contracts.RouteServiceTemplatesPrefix, authz.ActionWrite, r.wrapIdem(contracts.RouteServiceTemplatesPrefix, r.buildTemplateSubresourceHandler()))
}

func (r *ServiceTemplatesRouter) wrapIdem(routeTpl string, next http.HandlerFunc) http.HandlerFunc {
	if r.idempMiddle == nil {
		return next
	}
	return r.idempMiddle.WrapRequired(routeTpl, next)
}

func (r *ServiceTemplatesRouter) registerRoute(mux *http.ServeMux, pattern string, action authz.Action, h http.HandlerFunc) {
	if r.rbacMiddle != nil {
		mux.HandleFunc(pattern, r.rbacMiddle.RequirePermission(authz.ResourceServiceCatalog, action, h))
		return
	}
	mux.HandleFunc(pattern, h)
}

func (r *ServiceTemplatesRouter) buildCollectionHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		switch req.Method {
		case http.MethodGet:
			r.handler.ListTemplates(w, req)
		case http.MethodPost:
			r.handler.PublishTemplate(w, req)
		default:
			middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodPost)
		}
	}
}

func (r *ServiceTemplatesRouter) buildTemplateSubresourceHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		tail := strings.TrimPrefix(req.URL.Path, contracts.RouteServiceTemplatesPrefix)
		switch {
		case req.Method == http.MethodGet && !strings.Contains(tail, ":"):
			r.handler.GetTemplate(w, req)
		case req.Method == http.MethodPost && strings.HasSuffix(tail, ":lifecycle"):
			r.handler.TransitionLifecycle(w, req)
		case req.Method == http.MethodPost && strings.HasSuffix(tail, ":instantiate"):
			r.handler.InstantiateTemplate(w, req)
		case req.Method == http.MethodPost && strings.HasSuffix(tail, ":upgrade-fleet"):
			r.handler.TriggerFleetUpgrade(w, req)
		default:
			middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodPost)
		}
	}
}

func (r *ServiceTemplatesRouter) buildInstantiationHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		tail := strings.TrimPrefix(req.URL.Path, contracts.RouteServiceTemplatesInstPrefix)
		if req.Method == http.MethodGet && !strings.Contains(tail, ":") {
			r.handler.GetScaffoldRequest(w, req)
			return
		}
		if req.Method == http.MethodPost && strings.HasSuffix(tail, ":workload-status") {
			r.handler.ObserveWorkloadStatus(w, req)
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
	return func(w http.ResponseWriter, req *http.Request) {
		tail := strings.TrimPrefix(req.URL.Path, contracts.RouteServiceTemplatesUpgradesPrefix)
		if req.Method == http.MethodGet && !strings.Contains(tail, ":") {
			r.handler.GetUpgradePR(w, req)
			return
		}
		if req.Method == http.MethodPost && strings.HasSuffix(tail, ":resolve") {
			r.handler.ResolveUpgradePR(w, req)
			return
		}
		middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodPost)
	}
}
