package restv1

import (
	"maps"
	"net/http"
	"slices"

	contracts "internal-developer-platform/src/features/service-catalog/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

type methodRoutes map[string]http.HandlerFunc

func byMethod(routes methodRoutes) http.HandlerFunc {
	allowed := slices.Sorted(maps.Keys(routes))
	return func(w http.ResponseWriter, r *http.Request) {
		if next, ok := routes[r.Method]; ok {
			next(w, r)
			return
		}
		middleware.WriteMethodNotAllowed(w, r, allowed...)
	}
}

func (r *ServiceCatalogRouter) read(span string, h http.HandlerFunc) http.HandlerFunc {
	return r.guardDomain(authz.ActionRead, instrument.TracedHandler(contracts.SpanHandlerPrefix+span, h))
}

func (r *ServiceCatalogRouter) keyed(action authz.Action, tpl, span string, h http.HandlerFunc) http.HandlerFunc {
	return r.guardDomain(action, r.wrapDomainUnsafe(tpl, instrument.TracedHandler(contracts.SpanHandlerPrefix+span, h)))
}

func (r *ServiceCatalogRouter) remove(span string, h http.HandlerFunc) http.HandlerFunc {
	next := instrument.TracedHandler(contracts.SpanHandlerPrefix+span, h)
	if r.idempMiddle != nil {
		next = r.idempMiddle.Wrap(next)
	}
	return r.guardDomain(authz.ActionDelete, next)
}

func (r *ServiceCatalogRouter) RegisterNetworkDomainRoutes(mux *http.ServeMux, h *NetworkDomainHandler) {
	write := authz.ActionWrite
	mux.HandleFunc(constants.EndpointNetDomains, byMethod(methodRoutes{
		http.MethodGet:  r.read("net_domain_list", h.List),
		http.MethodPost: r.keyed(write, constants.EndpointNetDomains, "net_domain_create", h.Create),
	}))
	mux.HandleFunc(constants.EndpointNetDomainByID, byMethod(methodRoutes{
		http.MethodGet:    r.read("net_domain_get", h.Get),
		http.MethodPatch:  r.keyed(write, constants.EndpointNetDomainByID, "net_domain_update", h.Update),
		http.MethodDelete: r.remove("net_domain_delete", h.Delete),
	}))
	mux.HandleFunc(constants.EndpointNetDomainVerify, byMethod(methodRoutes{
		http.MethodPost: r.keyed(write, constants.EndpointNetDomainVerify, "net_domain_verify", h.Verify),
	}))
	mux.HandleFunc(constants.EndpointNetDomainCertificateStatus, byMethod(methodRoutes{
		http.MethodGet: r.read("net_domain_certificate", h.CertificateStatus),
	}))
	r.registerDNSRoutes(mux, h)
	mux.HandleFunc(contracts.PathDNSSettings, byMethod(methodRoutes{
		http.MethodGet: r.read("dns_settings_get", h.GetDNSSettings),
		http.MethodPut: r.keyed(write, contracts.PathDNSSettings, "dns_settings_put", h.PutDNSSettings),
	}))
}

func (r *ServiceCatalogRouter) registerDNSRoutes(mux *http.ServeMux, h *NetworkDomainHandler) {
	write := authz.ActionWrite
	mux.HandleFunc(constants.EndpointNetDomainRecords, byMethod(methodRoutes{
		http.MethodGet:  r.read("dns_record_list", h.ListRecords),
		http.MethodPost: r.keyed(write, constants.EndpointNetDomainRecords, "dns_record_create", h.CreateRecord),
	}))
	mux.HandleFunc(constants.EndpointNetDomainRecordByID, byMethod(methodRoutes{
		http.MethodPatch:  r.keyed(write, constants.EndpointNetDomainRecordByID, "dns_record_update", h.UpdateRecord),
		http.MethodDelete: r.remove("dns_record_delete", h.DeleteRecord),
	}))
	mux.HandleFunc(constants.EndpointNetDomainGateway, byMethod(methodRoutes{
		http.MethodPost:   r.keyed(write, constants.EndpointNetDomainGateway, "domain_gateway_attach", h.AttachGateway),
		http.MethodDelete: r.remove("domain_gateway_detach", h.DetachGateway),
	}))
}
