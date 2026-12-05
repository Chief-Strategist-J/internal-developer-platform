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
			middleware.WriteMethodNotAllowed(w, req, http.MethodPost)
		}
	})
	if r.idempMiddle != nil {
		servicesHandler = r.idempMiddle.WrapRequired(constants.EndpointServices, servicesHandler)
	}

	if r.rbacMiddle != nil {
		mux.HandleFunc(constants.EndpointServices, r.rbacMiddle.RequirePermission(
			authz.ResourceServiceCatalog,
			authz.ActionWrite,
			servicesHandler,
		))
	} else {
		mux.HandleFunc(constants.EndpointServices, servicesHandler)
	}
}
