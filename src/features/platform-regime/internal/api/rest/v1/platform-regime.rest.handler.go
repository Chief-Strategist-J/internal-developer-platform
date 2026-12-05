/*
ALGORITHM & ARCHITECTURE BLUEPRINT: PLATFORM REGIME REST HANDLER

1. Ingress Flow Execution:
  - Ingests W3C traceparent, correlation, causation, and tenant headers.
  - Decodes closed-schema JSON payload for POST /api/v1/regimes.
  - Enforces Tier-2 handler spans ("platform_regime.handler.*") wrapping all endpoint executions.
  - Dispatches to PlatformRegimeService under child span.
  - Returns typed ApiResponse envelopes with no comments inside function bodies.
*/
package restv1

import (
	"context"
	"net/http"

	"internal-developer-platform/src/features/platform-regime/internal/contracts"
	"internal-developer-platform/src/features/platform-regime/internal/service"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability"
	appErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/utils"
)

type PlatformRegimeHandler struct {
	service *service.PlatformRegimeService
}

func NewPlatformRegimeHandler(s *service.PlatformRegimeService) *PlatformRegimeHandler {
	return &PlatformRegimeHandler{service: s}
}

func (h *PlatformRegimeHandler) RegisterRegimePolicy(w http.ResponseWriter, r *http.Request) {
	_ = observability.WithSpan(r.Context(), "platform_regime.handler.register_policy", func(ctx context.Context) error {
		meta := middleware.ExtractIngressMetadata(r)
		cmd, status, code, err := decodeRegimePayload(r, meta)
		if err != nil {
			if status > 0 {
				middleware.WriteProblem(w, r, status, code, err.Error())
				return err
			}
			middleware.WriteDomainError(w, r, err, http.StatusBadRequest)
			return err
		}

		record, err := h.service.RegisterRegimePolicy(ctx, cmd)
		if err != nil {
			middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
			return err
		}

		middleware.WriteSuccessEnvelope(w, r, http.StatusCreated, record)
		return nil
	})
}

func (h *PlatformRegimeHandler) GetActiveRegimePolicy(w http.ResponseWriter, r *http.Request) {
	_ = observability.WithSpan(r.Context(), "platform_regime.handler.get_active_policy", func(ctx context.Context) error {
		meta := middleware.ExtractIngressMetadata(r)
		tenantID := r.URL.Query().Get("tenantId")
		if tenantID == "" {
			tenantID = meta.TenantID
		}
		if tenantID == "" {
			err := appErrors.NewValidationError("tenantId query parameter or header is required")
			middleware.WriteDomainError(w, r, err, http.StatusBadRequest)
			return err
		}

		record, err := h.service.GetActiveRegimePolicy(ctx, tenantID)
		if err != nil {
			middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
			return err
		}

		middleware.WriteSuccessEnvelope(w, r, http.StatusOK, record)
		return nil
	})
}

func decodeRegimePayload(r *http.Request, meta utils.IngressMetadata) (contracts.CreateRegimePolicyCommand, int, string, error) {
	var cmd contracts.CreateRegimePolicyCommand
	if status, code, err := middleware.DecodeStrictJSON(r, &cmd); err != nil {
		return cmd, status, code, err
	}
	if cmd.TenantID == "" {
		cmd.TenantID = meta.TenantID
	}
	if err := middleware.VerifyPrincipalMatch(r, cmd.TenantID); err != nil {
		return cmd, 0, "", err
	}
	if cmd.CorrelationID == "" {
		cmd.CorrelationID = meta.CorrelationID
	}
	if err := contracts.ValidateCreateRegimePolicyCommand(cmd); err != nil {
		return cmd, 0, "", err
	}
	return cmd, 0, "", nil
}
