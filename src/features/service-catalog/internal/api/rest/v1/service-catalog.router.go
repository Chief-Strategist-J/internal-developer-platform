package restv1

import (
	"net/http"

	contracts "internal-developer-platform/src/features/service-catalog/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability/instrument"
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
	register := instrument.TracedHandler(contracts.SpanHandlerPrefix+"register", r.handler.RegisterService)
	servicesHandler := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		switch req.Method {
		case http.MethodPost:
			register(w, req)
		default:
			middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodPost)
		}
	})
	if r.idempMiddle != nil {
		servicesHandler = r.idempMiddle.WrapRequired(constants.EndpointServices, servicesHandler)
	}

	list := instrument.TracedHandler(contracts.SpanHandlerPrefix+"list", r.handler.ListServices)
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
	r.registerDomainRoutes(mux)
}

func (r *ServiceCatalogRouter) guardDomain(action authz.Action, next http.HandlerFunc) http.HandlerFunc {
	if r.rbacMiddle == nil {
		return next
	}
	return r.rbacMiddle.RequirePermission(authz.ResourceServiceCatalog, action, next)
}

func (r *ServiceCatalogRouter) wrapDomainUnsafe(tpl string, next http.HandlerFunc) http.HandlerFunc {
	if r.idempMiddle == nil {
		return next
	}
	return r.idempMiddle.WrapRequired(tpl, next)
}

func (r *ServiceCatalogRouter) registerDomainRoutes(mux *http.ServeMux) {
	mux.HandleFunc(constants.EndpointAppDomains, func(w http.ResponseWriter, req *http.Request) {
		switch req.Method {
		case http.MethodGet:
			r.guardDomain(authz.ActionRead, instrument.TracedHandler(contracts.SpanHandlerPrefix+"domain_list", r.handler.ListAppDomains))(w, req)
		case http.MethodPost:
			r.guardDomain(authz.ActionWrite, r.wrapDomainUnsafe(constants.EndpointAppDomains, instrument.TracedHandler(contracts.SpanHandlerPrefix+"domain_create", r.handler.CreateAppDomain)))(w, req)
		default:
			middleware.WriteMethodNotAllowed(w, req, http.MethodGet, http.MethodPost)
		}
	})
	mux.HandleFunc(constants.EndpointAppDomainByID, func(w http.ResponseWriter, req *http.Request) {
		switch req.Method {
		case http.MethodPatch:
			r.guardDomain(authz.ActionWrite, r.wrapDomainUnsafe(constants.EndpointAppDomainByID, instrument.TracedHandler(contracts.SpanHandlerPrefix+"domain_update", r.handler.UpdateAppDomain)))(w, req)
		case http.MethodDelete:
			r.guardDomain(authz.ActionWrite, r.wrapDomainUnsafe(constants.EndpointAppDomainByID, instrument.TracedHandler(contracts.SpanHandlerPrefix+"domain_delete", r.handler.DeleteAppDomain)))(w, req)
		default:
			middleware.WriteMethodNotAllowed(w, req, http.MethodPatch, http.MethodDelete)
		}
	})
	r.registerSSLRoutes(mux)
}

func (r *ServiceCatalogRouter) registerSSLRoutes(mux *http.ServeMux) {
	mux.HandleFunc(constants.EndpointAppDomainVerify, r.singleDomainMethod(http.MethodPost, r.guardDomain(authz.ActionWrite, r.wrapDomainUnsafe(constants.EndpointAppDomainVerify, instrument.TracedHandler(contracts.SpanHandlerPrefix+"domain_verify", r.handler.VerifyAppDomain)))))
	mux.HandleFunc(constants.EndpointAppDomainSSLIssue, r.singleDomainMethod(http.MethodPost, r.guardDomain(authz.ActionWrite, r.wrapDomainUnsafe(constants.EndpointAppDomainSSLIssue, instrument.TracedHandler(contracts.SpanHandlerPrefix+"certificate_issue", r.handler.IssueDomainCertificate)))))
	mux.HandleFunc(constants.EndpointAppDomainSSL, r.singleDomainMethod(http.MethodGet, r.guardDomain(authz.ActionRead, instrument.TracedHandler(contracts.SpanHandlerPrefix+"certificate_get", r.handler.GetDomainCertificate))))
	mux.HandleFunc(constants.EndpointAppDomainSSLRenew, r.singleDomainMethod(http.MethodPost, r.guardDomain(authz.ActionWrite, r.wrapDomainUnsafe(constants.EndpointAppDomainSSLRenew, instrument.TracedHandler(contracts.SpanHandlerPrefix+"certificate_renew", r.handler.RenewDomainCertificate)))))
}

func (r *ServiceCatalogRouter) singleDomainMethod(method string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		if req.Method != method {
			middleware.WriteMethodNotAllowed(w, req, method)
			return
		}
		next(w, req)
	}
}
