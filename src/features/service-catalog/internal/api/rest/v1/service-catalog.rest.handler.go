// Package handlers provides HTTP REST handlers for Service Catalog.
//
// Architectural Blueprint:
// - Step 02 Handler: Ingress delivery boundary for Service Catalog.
// - Handler spans are opened by instrument.TracedHandler in the router.
// - 100% comment-free function bodies.
package restv1

import (
	"context"
	"net/http"

	catalogContracts "internal-developer-platform/src/features/service-catalog/internal/contracts"
	catalogService "internal-developer-platform/src/features/service-catalog/internal/service"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/constants"
)

type ServiceCatalogHandler struct {
	service *catalogService.ServiceCatalogService
}

func NewServiceCatalogHandler(s *catalogService.ServiceCatalogService) *ServiceCatalogHandler {
	return &ServiceCatalogHandler{service: s}
}

func parseTracedPage(r *http.Request, filterHash string) (middleware.PageRequest, error) {
	return instrument.SpanResultWithDepth(r.Context(), catalogContracts.SpanSchemaPrefix+"page_request", instrument.D2, func(context.Context) (middleware.PageRequest, error) {
		return middleware.ParsePageRequest(r, filterHash)
	})
}

func (h *ServiceCatalogHandler) ListServices(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := resolveDomainTenant(w, r)
	if !ok {
		return
	}
	pageReq, err := parseTracedPage(r, middleware.BuildFilterHash("tenantId="+tenantID))
	if err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusBadRequest)
		return
	}
	result, err := h.service.ListServicesPage(r.Context(), tenantID, pageReq.LastID, pageReq.Limit+1)
	if err != nil {
		writeDomainErr(w, r, err)
		return
	}
	paged, pagedReq := middleware.FinalizeCursorPage(r, pageReq, result, func(d catalogContracts.ServiceDescriptor) string { return d.ID })
	middleware.WriteSuccessEnvelope(w, pagedReq, http.StatusOK, paged)
}

func (h *ServiceCatalogHandler) RegisterService(w http.ResponseWriter, r *http.Request) {
	var input catalogContracts.RegisterServiceInput
	if !decodeClosedDomainJSON(w, r, &input) {
		return
	}
	if err := checkPrincipal(r, input.TenantID); err != nil {
		middleware.WriteDomainError(w, r, err, http.StatusForbidden)
		return
	}
	result, err := h.service.RegisterService(r.Context(), input)
	if err != nil {
		writeDomainErr(w, r, err)
		return
	}
	w.Header().Set(constants.HeaderLocation, constants.EndpointServices+"/"+result.ID)
	middleware.WriteSuccessEnvelope(w, r, http.StatusCreated, result)
}
