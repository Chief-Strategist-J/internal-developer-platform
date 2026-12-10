package restv1

import (
	"net/http"

	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

type ServiceCatalogRouter struct {
	handler     *ServiceCatalogHandler
	rbacMiddle  *middleware.RBACMiddleware
	idempMiddle *middleware.IdempotencyMiddleware
}

func NewServiceCatalogRouter(h *ServiceCatalogHandler, m *middleware.RBACMiddleware) *ServiceCatalogRouter {
	return NewServiceCatalogRouterWithIdempotency(h, m, nil)
}

func NewServiceCatalogRouterWithIdempotency(h *ServiceCatalogHandler, m *middleware.RBACMiddleware, idemp *middleware.IdempotencyMiddleware) *ServiceCatalogRouter {
	return &ServiceCatalogRouter{
		handler:     h,
		rbacMiddle:  m,
		idempMiddle: idemp,
	}
}

func (r *ServiceCatalogRouter) RegisterRoutes(mux *http.ServeMux) {
	servicesHandler := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		switch req.Method {
		case http.MethodPost:
			r.handler.RegisterService(w, req)
		default:
			middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodPost)
		}
	})
	if r.idempMiddle != nil {
		servicesHandler = r.idempMiddle.WrapRequired(constants.EndpointServices, servicesHandler)
	}

	list := http.HandlerFunc(r.handler.ListServices)
	if r.rbacMiddle != nil {
		servicesHandler = r.rbacMiddle.RequirePermission(authz.ResourceServiceCatalog, authz.ActionWrite, servicesHandler)
		list = r.rbacMiddle.RequirePermission(authz.ResourceServiceCatalog, authz.ActionRead, list)
	}
	mux.HandleFunc(constants.EndpointServices, func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodGet {
			list(w, req)
			return
		}
		servicesHandler(w, req)
	})
}
