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

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/platform-regime/internal/contracts"
	"internal-developer-platform/src/features/platform-regime/internal/service"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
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
	_ = instrument.Span(r.Context(), "platform_regime.handler.register_policy", func(ctx context.Context) error {
		w.Header().Set("X-Span-Id", instrument.SpanID(ctx))
		meta := middleware.ExtractIngressMetadata(r)
		cmd, err := parseRegimePayload(ctx, w, r, meta)
		if err != nil {
			return err
		}
		instrument.SetAttrs(ctx, attribute.String("tenant.id", cmd.TenantID))
		record, err := h.service.RegisterRegimePolicy(ctx, cmd)
		if err != nil {
			middleware.WriteDomainError(w, r.WithContext(ctx), err, http.StatusInternalServerError)
			return err
		}
		middleware.WriteSuccessEnvelope(w, r.WithContext(ctx), http.StatusCreated, record)
		return nil
	})
}

func (h *PlatformRegimeHandler) GetActiveRegimePolicy(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), "platform_regime.handler.get_active_policy", func(ctx context.Context) error {
		w.Header().Set("X-Span-Id", instrument.SpanID(ctx))
		meta := middleware.ExtractIngressMetadata(r)
		tenantID, err := resolveActiveTenantID(r, meta)
		if err != nil {
			middleware.WriteDomainError(w, r.WithContext(ctx), err, http.StatusBadRequest)
			return instrument.Originate(observability.ErrorKind(err), err)
		}
		instrument.SetAttrs(ctx, attribute.String("tenant.id", tenantID))
		record, err := h.service.GetActiveRegimePolicy(ctx, tenantID)
		if err != nil {
			middleware.WriteDomainError(w, r.WithContext(ctx), err, http.StatusInternalServerError)
			return err
		}
		middleware.WriteSuccessEnvelope(w, r.WithContext(ctx), http.StatusOK, record)
		return nil
	})
}

func parseRegimePayload(ctx context.Context, w http.ResponseWriter, r *http.Request, meta utils.IngressMetadata) (cmd contracts.CreateRegimePolicyCommand, err error) {
	err = instrument.SpanWithDepth(ctx, "platform_regime.schema.from_api", instrument.D2, func(ctx context.Context) error {
		decoded, status, code, decodeErr := decodeRegimePayload(r.WithContext(ctx), meta)
		cmd = decoded
		instrument.AddEvent(ctx, "validation.result", attribute.Bool("valid", decodeErr == nil))
		if decodeErr != nil {
			writeRegimeDecodeError(w, r.WithContext(ctx), status, code, decodeErr)
		}
		return instrument.Originate(observability.ErrorKind(decodeErr), decodeErr)
	})
	return cmd, err
}

func writeRegimeDecodeError(w http.ResponseWriter, r *http.Request, status int, code string, err error) {
	if status > 0 {
		middleware.WriteProblem(w, r, status, code, err.Error())
		return
	}
	middleware.WriteDomainError(w, r, err, http.StatusBadRequest)
}

func resolveActiveTenantID(r *http.Request, meta utils.IngressMetadata) (string, error) {
	tenantID := r.URL.Query().Get("tenantId")
	if tenantID == "" {
		tenantID = meta.TenantID
	}
	if tenantID == "" {
		return "", appErrors.NewValidationError("tenantId query parameter or header is required")
	}
	if err := middleware.VerifyPrincipalMatch(r, tenantID); err != nil {
		return "", err
	}
	return tenantID, nil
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
