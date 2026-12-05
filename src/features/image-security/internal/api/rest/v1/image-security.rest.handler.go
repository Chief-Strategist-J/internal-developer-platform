/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IMAGE SECURITY REST HANDLER (V.3 role 02, OB v4.0)

 1. Role:
    - Exposes HTTP endpoints for image admission assessment, security waiver creation,
      and runtime digest inventory tracking.
 2. Invariants:
    - Every public handler opens an INTERNAL span named image-security.{op}.handler (OB-10).
    - Three-Step Failure Invariant on every error path: record on span → structured WARN/ERROR
      log → typed return (OB v4.0 Part III, Part IV).
    - X-Trace-Id and X-Span-Id set on every response so callers can quote them (OB-60).
    - writeDomainError does NOT mark the server span ERROR for 4xx per OTel HTTP conventions
      (OB v4.0 Part IV.2 contradiction 3); the deeper span where the error originated carries ERROR.
    - Zero inline comments below this header.
*/
package restv1

import (
	"context"
	"net/http"
	"strings"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/image-security/internal/contracts"
	"internal-developer-platform/src/features/image-security/internal/service"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/errors"
)

type ImageSecurityHandler struct {
	svc *service.ImageSecurityService
}

func NewImageSecurityHandler(svc *service.ImageSecurityService) *ImageSecurityHandler {
	return &ImageSecurityHandler{svc: svc}
}

func setSpanHeader(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Span-Id", instrument.SpanID(r.Context()))
}

func writeDomainError(w http.ResponseWriter, r *http.Request, err error) {
	status := http.StatusBadRequest
	if appErr, ok := errors.AsApplicationError(err); ok {
		status = appErr.StatusCode
	} else {
		switch {
		case errors.IsNotFoundError(err):
			status = http.StatusNotFound
		case errors.IsConflictError(err):
			status = http.StatusConflict
		case errors.IsUnauthorizedError(err):
			status = http.StatusUnauthorized
		case errors.IsForbiddenError(err):
			status = http.StatusForbidden
		case strings.Contains(err.Error(), "unavailable") || strings.Contains(err.Error(), "rate limited"):
			status = http.StatusServiceUnavailable
		}
	}
	logger := observability.GetLogger()
	if status >= 500 {
		logger.Error(r.Context(), "image-security handler server error",
			observability.String("error", err.Error()),
			observability.Int("http.status_code", status),
			observability.String("http.method", r.Method),
			observability.String("http.path", r.URL.Path),
		)
	} else {
		logger.Warn(r.Context(), "image-security handler client error",
			observability.String("error", err.Error()),
			observability.Int("http.status_code", status),
			observability.String("http.method", r.Method),
			observability.String("http.path", r.URL.Path),
		)
	}
	setSpanHeader(w, r)
	middleware.WriteDomainError(w, r, err, status)
}

func decodeClosedJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	if status, code, err := middleware.DecodeStrictJSON(r, dst); err != nil {
		instrument.AddEvent(r.Context(), "validation.result",
			attribute.String("outcome", "invalid_json"),
			attribute.String("error", err.Error()),
		)
		setSpanHeader(w, r)
		middleware.WriteProblem(w, r, status, code, err.Error())
		return false
	}
	return true
}

func emitVerdictResponse(w http.ResponseWriter, r *http.Request, verdict contracts.ImageAdmissionVerdict, err error) {
	if err != nil {
		if verdict.ScanStatus == contracts.ScanStatusBlocked {
			setSpanHeader(w, r)
			middleware.WriteProblem(w, r, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", err.Error())
			return
		}
		writeDomainError(w, r, err)
		return
	}
	instrument.SetAttrs(r.Context(),
		attribute.Bool("image.admitted", verdict.Admitted),
		attribute.String("image.scan_status", string(verdict.ScanStatus)),
		attribute.Int("image.prio0_count", verdict.Prio0Count),
	)
	setSpanHeader(w, r)
	if !verdict.Admitted {
		middleware.WriteProblem(w, r, http.StatusUnprocessableEntity, "RULE_VIOLATED", verdict.BlockReason)
		return
	}
	middleware.WriteSuccessEnvelope(w, r, http.StatusOK, verdict)
}

func (h *ImageSecurityHandler) HandleAssessScan(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), "image-security.assess_admission.handler", func(ctx context.Context) error {
		reqCtx := r.WithContext(ctx)
		var cmd contracts.ImageScanCommand
		if !decodeClosedJSON(w, reqCtx, &cmd) {
			return nil
		}
		if err := middleware.VerifyPrincipalMatch(reqCtx, cmd.TenantID); err != nil {
			writeDomainError(w, reqCtx, err)
			return nil
		}
		instrument.AddEvent(ctx, "validation.result",
			attribute.String("outcome", "json_decoded"),
			attribute.String("image.digest", cmd.ImageDigest),
			attribute.String("namespace", cmd.Namespace),
			attribute.String("tenant.id", cmd.TenantID),
		)
		verdict, err := h.svc.AssessImageAdmission(ctx, cmd)
		emitVerdictResponse(w, reqCtx, verdict, err)
		return nil
	}, attribute.String("app.feature", "image-security"), attribute.String("app.role", "handler"))
}

func (h *ImageSecurityHandler) HandleCreateWaiver(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), "image-security.create_waiver.handler", func(ctx context.Context) error {
		reqCtx := r.WithContext(ctx)
		var req struct {
			TenantID    string                            `json:"tenantId"`
			ImageDigest string                            `json:"imageDigest"`
			Waiver      contracts.SecurityExceptionWaiver `json:"waiver"`
		}
		if !decodeClosedJSON(w, reqCtx, &req) {
			return nil
		}
		if err := middleware.VerifyPrincipalMatch(reqCtx, req.TenantID); err != nil {
			writeDomainError(w, reqCtx, err)
			return nil
		}
		instrument.AddEvent(ctx, "validation.result",
			attribute.String("outcome", "json_decoded"),
			attribute.String("tenant.id", req.TenantID),
		)
		if err := h.svc.CreateWaiver(ctx, req.TenantID, req.ImageDigest, req.Waiver); err != nil {
			writeDomainError(w, reqCtx, err)
			return nil
		}
		setSpanHeader(w, reqCtx)
		middleware.WriteSuccessEnvelope(w, reqCtx, http.StatusCreated, map[string]string{"status": "created"})
		return nil
	}, attribute.String("app.feature", "image-security"), attribute.String("app.role", "handler"))
}

func (h *ImageSecurityHandler) HandleInventory(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), "image-security.inventory.handler", func(ctx context.Context) error {
		reqCtx := r.WithContext(ctx)
		if r.Method == http.MethodGet {
			tenantID := strings.TrimSpace(r.URL.Query().Get("tenantId"))
			instrument.SetAttrs(ctx, attribute.String("tenant.id", tenantID), attribute.String("http.method", "GET"))
			items, err := h.svc.ListRuntimeInventory(ctx, tenantID)
			if err != nil {
				writeDomainError(w, reqCtx, err)
				return nil
			}
			instrument.SetAttrs(ctx, attribute.Int("result.count", len(items)))
			setSpanHeader(w, reqCtx)
			middleware.WriteSuccessEnvelope(w, reqCtx, http.StatusOK, map[string]any{"items": items})
			return nil
		}
		var entry contracts.RuntimeDigestInventoryEntry
		if !decodeClosedJSON(w, reqCtx, &entry) {
			return nil
		}
		if err := middleware.VerifyPrincipalMatch(reqCtx, entry.TenantID); err != nil {
			writeDomainError(w, reqCtx, err)
			return nil
		}
		instrument.AddEvent(ctx, "validation.result",
			attribute.String("outcome", "json_decoded"),
			attribute.String("tenant.id", entry.TenantID),
		)
		if err := h.svc.RecordRuntimeInventory(ctx, entry); err != nil {
			writeDomainError(w, reqCtx, err)
			return nil
		}
		setSpanHeader(w, reqCtx)
		middleware.WriteSuccessEnvelope(w, reqCtx, http.StatusCreated, map[string]string{"status": "recorded"})
		return nil
	}, attribute.String("app.feature", "image-security"), attribute.String("app.role", "handler"))
}

func (h *ImageSecurityHandler) HandleInventoryByDigest(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), "image-security.inventory_by_digest.handler", func(ctx context.Context) error {
		reqCtx := r.WithContext(ctx)
		tenantID := strings.TrimSpace(r.URL.Query().Get("tenantId"))
		digest := strings.TrimSpace(r.URL.Query().Get("digest"))
		instrument.SetAttrs(ctx,
			attribute.String("tenant.id", tenantID),
			attribute.String("image.digest", digest),
		)
		items, err := h.svc.FindWorkloadsByDigest(ctx, tenantID, digest)
		if err != nil {
			writeDomainError(w, reqCtx, err)
			return nil
		}
		instrument.SetAttrs(ctx, attribute.Int("result.count", len(items)))
		setSpanHeader(w, reqCtx)
		middleware.WriteSuccessEnvelope(w, reqCtx, http.StatusOK, map[string]any{"digest": digest, "workloads": items})
		return nil
	}, attribute.String("app.feature", "image-security"), attribute.String("app.role", "handler"))
}

func (h *ImageSecurityHandler) HandleVEX(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), "image-security.vex.handler", func(ctx context.Context) error {
		reqCtx := r.WithContext(ctx)
		if r.Method == http.MethodGet {
			tenantID := strings.TrimSpace(r.URL.Query().Get("tenantId"))
			digest := strings.TrimSpace(r.URL.Query().Get("digest"))
			items, err := h.svc.ListActiveVEXByDigest(ctx, tenantID, digest)
			if err != nil {
				writeDomainError(w, reqCtx, err)
				return nil
			}
			setSpanHeader(w, reqCtx)
			middleware.WriteSuccessEnvelope(w, reqCtx, http.StatusOK, map[string]any{"digest": digest, "vexStatements": items})
			return nil
		}
		var req struct {
			TenantID string                 `json:"tenantId"`
			VEX      contracts.VEXStatement `json:"vex"`
		}
		if !decodeClosedJSON(w, reqCtx, &req) {
			return nil
		}
		if err := middleware.VerifyPrincipalMatch(reqCtx, req.TenantID); err != nil {
			writeDomainError(w, reqCtx, err)
			return nil
		}
		if err := h.svc.SaveVEXStatement(ctx, req.TenantID, req.VEX); err != nil {
			writeDomainError(w, reqCtx, err)
			return nil
		}
		setSpanHeader(w, reqCtx)
		middleware.WriteSuccessEnvelope(w, reqCtx, http.StatusCreated, map[string]string{"status": "created"})
		return nil
	}, attribute.String("app.feature", "image-security"), attribute.String("app.role", "handler"))
}

func (h *ImageSecurityHandler) HandleQuarantine(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), "image-security.quarantine.handler", func(ctx context.Context) error {
		reqCtx := r.WithContext(ctx)
		var req struct {
			TenantID    string `json:"tenantId"`
			ImageDigest string `json:"imageDigest"`
			Reason      string `json:"reason"`
			PlaybookRef string `json:"playbookRef"`
			RevokedBy   string `json:"revokedBy"`
		}
		if !decodeClosedJSON(w, reqCtx, &req) {
			return nil
		}
		if err := middleware.VerifyPrincipalMatch(reqCtx, req.TenantID); err != nil {
			writeDomainError(w, reqCtx, err)
			return nil
		}
		affected, err := h.svc.QuarantineDigest(ctx, req.TenantID, req.ImageDigest, req.Reason, req.PlaybookRef, req.RevokedBy)
		if err != nil {
			writeDomainError(w, reqCtx, err)
			return nil
		}
		setSpanHeader(w, reqCtx)
		middleware.WriteSuccessEnvelope(w, reqCtx, http.StatusOK, map[string]any{"status": "quarantined", "affectedWorkloads": affected})
		return nil
	}, attribute.String("app.feature", "image-security"), attribute.String("app.role", "handler"))
}

func (h *ImageSecurityHandler) HandleTriggerRescan(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), "image-security.trigger_rescan.handler", func(ctx context.Context) error {
		reqCtx := r.WithContext(ctx)
		tenantID := strings.TrimSpace(r.URL.Query().Get("tenantId"))
		if tenantID == "" {
			tenantID = "default"
		}
		count, err := h.svc.TriggerStaleRescan(ctx, tenantID, 0)
		if err != nil {
			writeDomainError(w, reqCtx, err)
			return nil
		}
		setSpanHeader(w, reqCtx)
		middleware.WriteSuccessEnvelope(w, reqCtx, http.StatusOK, map[string]any{"status": "completed", "rescannedCount": count})
		return nil
	}, attribute.String("app.feature", "image-security"), attribute.String("app.role", "handler"))
}

func (h *ImageSecurityHandler) handleAssessWithMode(w http.ResponseWriter, r *http.Request, spanName, mode string) {
	_ = instrument.Span(r.Context(), spanName, func(ctx context.Context) error {
		reqCtx := r.WithContext(ctx)
		var cmd contracts.ImageScanCommand
		if !decodeClosedJSON(w, reqCtx, &cmd) {
			return nil
		}
		if err := middleware.VerifyPrincipalMatch(reqCtx, cmd.TenantID); err != nil {
			writeDomainError(w, reqCtx, err)
			return nil
		}
		verdict, err := h.svc.AssessImageAdmissionWithMode(ctx, cmd, mode)
		emitVerdictResponse(w, reqCtx, verdict, err)
		return nil
	}, attribute.String("app.feature", "image-security"), attribute.String("app.role", "handler"))
}

func (h *ImageSecurityHandler) HandleAssessSelfHosted(w http.ResponseWriter, r *http.Request) {
	h.handleAssessWithMode(w, r, "image-security.assess_self_hosted.handler", "self-hosted")
}

func (h *ImageSecurityHandler) HandleAssessCloudGCP(w http.ResponseWriter, r *http.Request) {
	h.handleAssessWithMode(w, r, "image-security.assess_cloud_gcp.handler", "gcp-artifact-analysis")
}

func (h *ImageSecurityHandler) HandleBackends(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), "image-security.backends.handler", func(ctx context.Context) error {
		reqCtx := r.WithContext(ctx)
		setSpanHeader(w, reqCtx)
		middleware.WriteSuccessEnvelope(w, reqCtx, http.StatusOK, h.svc.BackendStatus())
		return nil
	}, attribute.String("app.feature", "image-security"), attribute.String("app.role", "handler"))
}
