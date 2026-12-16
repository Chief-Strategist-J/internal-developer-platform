// Package handlers provides HTTP REST handlers for Service Catalog.
//
// Architectural Blueprint:
// - Step 02 Handler: Ingress delivery boundary for Service Catalog.
// - Spawns Tier-2 handler child spans via observability.WithSpan.
// - 100% comment-free function bodies.
package restv1

import (
	"context"
	"net/http"

	"go.opentelemetry.io/otel/attribute"

	catalogContracts "internal-developer-platform/src/features/service-catalog/internal/contracts"
	catalogService "internal-developer-platform/src/features/service-catalog/internal/service"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability"
)

type ServiceCatalogHandler struct {
	service *catalogService.ServiceCatalogService
}

func NewServiceCatalogHandler(s *catalogService.ServiceCatalogService) *ServiceCatalogHandler {
	return &ServiceCatalogHandler{service: s}
}

func (h *ServiceCatalogHandler) ListServices(w http.ResponseWriter, r *http.Request) {
	_ = observability.WithSpan(r.Context(), "service_catalog.handler.list", func(ctx context.Context) error {
		if err := middleware.VerifyPrincipalMatch(r, ""); err != nil {
			middleware.WriteDomainError(w, r, err, http.StatusForbidden)
			return err
		}
		result, err := h.service.ListServices(ctx, middleware.GetSubjectFromContext(r.Context()).TenantID)
		if err != nil {
			middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
			return err
		}
		middleware.WriteSuccessEnvelope(w, r, http.StatusOK, result)
		return nil
	}, attribute.String("http.method", r.Method))
}

func (h *ServiceCatalogHandler) RegisterService(w http.ResponseWriter, r *http.Request) {
	_ = observability.WithSpan(r.Context(), "service_catalog.handler.register", func(ctx context.Context) error {
		var input catalogContracts.RegisterServiceInput
		if status, code, err := middleware.DecodeStrictJSON(r, &input); err != nil {
			middleware.WriteProblem(w, r, status, code, err.Error())
			return err
		}
		if matchErr := middleware.VerifyPrincipalMatch(r, input.TenantID); matchErr != nil {
			middleware.WriteDomainError(w, r, matchErr, http.StatusForbidden)
			return matchErr
		}

		result, err := h.service.RegisterService(ctx, input)
		if err != nil {
			middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
			return err
		}

		middleware.WriteSuccessEnvelope(w, r, http.StatusCreated, result)
		return nil
	}, attribute.String("http.method", r.Method))
}
