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
	"internal-developer-platform/src/shared/constants"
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

func mapImageSecStatus(err error) int {
	if appErr, ok := errors.AsApplicationError(err); ok {
		return appErr.StatusCode
	}
	switch {
	case errors.IsNotFoundError(err):
		return http.StatusNotFound
	case errors.IsConflictError(err):
		return http.StatusConflict
	case errors.IsUnauthorizedError(err):
		return http.StatusUnauthorized
	case errors.IsForbiddenError(err):
		return http.StatusForbidden
	case strings.Contains(err.Error(), "unavailable") || strings.Contains(err.Error(), "rate limited"):
		return http.StatusServiceUnavailable
	default:
		return http.StatusBadRequest
	}
}

func writeDomainError(w http.ResponseWriter, r *http.Request, err error) error {
	status := mapImageSecStatus(err)
	if status >= 500 {
		observability.GetLogger().Error(r.Context(), "image-security handler server error",
			observability.String("error", err.Error()), observability.Int("http.status_code", status),
			observability.String("http.method", r.Method), observability.String("http.path", r.URL.Path))
	} else {
		observability.GetLogger().Warn(r.Context(), "image-security handler client error",
			observability.String("error", err.Error()), observability.Int("http.status_code", status),
			observability.String("http.method", r.Method), observability.String("http.path", r.URL.Path))
	}
	setSpanHeader(w, r)
	middleware.WriteDomainError(w, r, err, status)
	return err
}

func decodeClosedJSON[T any](w http.ResponseWriter, r *http.Request, dst *T) error {
	if status, code, err := middleware.DecodeStrictJSON(r, dst); err != nil {
		instrument.AddEvent(r.Context(), "validation.result",
			attribute.String("outcome", "invalid_json"),
			attribute.String("error", err.Error()),
		)
		setSpanHeader(w, r)
		middleware.WriteProblem(w, r, status, code, err.Error())
		return instrument.Originate("validation", err)
	}
	return nil
}

const (
	imageScanBlockedLog         = "image scan blocked: dependency unavailable"
	dependencyUnavailableDetail = "a required dependency is unavailable; retry the same request later"
)

func clientDetail(verdict contracts.ImageAdmissionVerdict) string {
	if verdict.BlockReason != "" {
		return verdict.BlockReason
	}
	return dependencyUnavailableDetail
}

func emitVerdictResponse(w http.ResponseWriter, r *http.Request, verdict contracts.ImageAdmissionVerdict, err error) error {
	if err != nil {
		if verdict.ScanStatus == contracts.ScanStatusBlocked {
			setSpanHeader(w, r)
			instrument.Log(r.Context(), observability.LogLevelWarn, imageScanBlockedLog, observability.String("reason", err.Error()))
			middleware.WriteProblem(w, r, http.StatusServiceUnavailable, constants.ErrCodeDependencyUnavailable, clientDetail(verdict))
			return err
		}
		return writeDomainError(w, r, err)
	}
	instrument.SetAttrs(r.Context(),
		attribute.Bool("image.admitted", verdict.Admitted),
		attribute.String("image.scan_status", string(verdict.ScanStatus)),
		attribute.Int("image.prio0_count", verdict.Prio0Count),
	)
	setSpanHeader(w, r)
	if !verdict.Admitted {
		middleware.WriteProblem(w, r, http.StatusUnprocessableEntity, "RULE_VIOLATED", verdict.BlockReason)
		return nil
	}
	middleware.WriteSuccessEnvelope(w, r, http.StatusOK, verdict)
	return nil
}

func (h *ImageSecurityHandler) HandleAssessScan(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), "image-security.assess_admission.handler", func(ctx context.Context) error {
		reqCtx := r.WithContext(ctx)
		var cmd contracts.ImageScanCommand
		if err := decodeClosedJSON(w, reqCtx, &cmd); err != nil {
			return err
		}
		if err := middleware.VerifyPrincipalMatch(reqCtx, cmd.TenantID); err != nil {
			return writeDomainError(w, reqCtx, err)
		}
		instrument.AddEvent(ctx, "validation.result",
			attribute.String("outcome", "json_decoded"),
			attribute.String("image.digest", cmd.ImageDigest),
			attribute.String("namespace", cmd.Namespace),
			attribute.String("tenant.id", cmd.TenantID),
		)
		verdict, err := h.svc.AssessImageAdmission(ctx, cmd)
		return emitVerdictResponse(w, reqCtx, verdict, err)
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
		if err := decodeClosedJSON(w, reqCtx, &req); err != nil {
			return err
		}
		if err := middleware.VerifyPrincipalMatch(reqCtx, req.TenantID); err != nil {
			return writeDomainError(w, reqCtx, err)
		}
		instrument.AddEvent(ctx, "validation.result",
			attribute.String("outcome", "json_decoded"),
			attribute.String("tenant.id", req.TenantID),
		)
		if err := h.svc.CreateWaiver(ctx, req.TenantID, req.ImageDigest, req.Waiver); err != nil {
			return writeDomainError(w, reqCtx, err)
		}
		setSpanHeader(w, reqCtx)
		middleware.WriteSuccessEnvelope(w, reqCtx, http.StatusCreated, map[string]string{"status": "created"})
		return nil
	}, attribute.String("app.feature", "image-security"), attribute.String("app.role", "handler"))
}

type inventoryItemsPayload struct {
	Items []contracts.RuntimeDigestInventoryEntry `json:"items"`
}

type digestWorkloadsPayload struct {
	Digest    string                                  `json:"digest"`
	Workloads []contracts.RuntimeDigestInventoryEntry `json:"workloads"`
}

type digestVEXPayload struct {
	Digest        string                   `json:"digest"`
	VEXStatements []contracts.VEXStatement `json:"vexStatements"`
}

type quarantineResponsePayload struct {
	Status            string                                  `json:"status"`
	AffectedWorkloads []contracts.RuntimeDigestInventoryEntry `json:"affectedWorkloads"`
}

type rescanResponsePayload struct {
	Status         string `json:"status"`
	RescannedCount int    `json:"rescannedCount"`
}

func (h *ImageSecurityHandler) HandleInventory(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), "image-security.inventory.handler", func(ctx context.Context) error {
		reqCtx := r.WithContext(ctx)
		if r.Method == http.MethodGet {
			return h.getInventory(w, reqCtx, ctx)
		}
		return h.recordInventory(w, reqCtx, ctx)
	}, attribute.String("app.feature", "image-security"), attribute.String("app.role", "handler"))
}

func (h *ImageSecurityHandler) getInventory(w http.ResponseWriter, reqCtx *http.Request, ctx context.Context) error {
	tenantID := strings.TrimSpace(reqCtx.URL.Query().Get("tenantId"))
	if err := middleware.VerifyPrincipalMatch(reqCtx, tenantID); err != nil {
		return writeDomainError(w, reqCtx, err)
	}
	instrument.SetAttrs(ctx, attribute.String("tenant.id", tenantID), attribute.String("http.method", "GET"))
	page, pErr := middleware.ParsePageRequest(reqCtx, middleware.BuildFilterHash("tenantId="+tenantID))
	if pErr != nil {
		return writeDomainError(w, reqCtx, pErr)
	}
	items, err := h.svc.PageRuntimeInventory(ctx, tenantID, page.LastID, page.Limit+1)
	if err != nil {
		return writeDomainError(w, reqCtx, err)
	}
	paged, pageReq := middleware.FinalizeCursorPage(reqCtx, page, items, func(e contracts.RuntimeDigestInventoryEntry) string { return e.ID })
	instrument.SetAttrs(ctx, attribute.Int("result.count", len(paged)))
	setSpanHeader(w, pageReq)
	middleware.WriteSuccessEnvelope(w, pageReq, http.StatusOK, inventoryItemsPayload{Items: paged})
	return nil
}

func (h *ImageSecurityHandler) recordInventory(w http.ResponseWriter, reqCtx *http.Request, ctx context.Context) error {
	var entry contracts.RuntimeDigestInventoryEntry
	if err := decodeClosedJSON(w, reqCtx, &entry); err != nil {
		return err
	}
	if err := middleware.VerifyPrincipalMatch(reqCtx, entry.TenantID); err != nil {
		return writeDomainError(w, reqCtx, err)
	}
	instrument.AddEvent(ctx, "validation.result", attribute.String("outcome", "json_decoded"), attribute.String("tenant.id", entry.TenantID))
	if err := h.svc.RecordRuntimeInventory(ctx, entry); err != nil {
		return writeDomainError(w, reqCtx, err)
	}
	setSpanHeader(w, reqCtx)
	middleware.WriteSuccessEnvelope(w, reqCtx, http.StatusCreated, map[string]string{"status": "recorded"})
	return nil
}

func (h *ImageSecurityHandler) HandleInventoryByDigest(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), "image-security.inventory_by_digest.handler", func(ctx context.Context) error {
		reqCtx := r.WithContext(ctx)
		tenantID := strings.TrimSpace(r.URL.Query().Get("tenantId"))
		if err := middleware.VerifyPrincipalMatch(reqCtx, tenantID); err != nil {
			return writeDomainError(w, reqCtx, err)
		}
		digest := strings.TrimSpace(r.URL.Query().Get("digest"))
		instrument.SetAttrs(ctx, attribute.String("tenant.id", tenantID), attribute.String("image.digest", digest))
		items, err := h.svc.FindWorkloadsByDigest(ctx, tenantID, digest)
		if err != nil {
			return writeDomainError(w, reqCtx, err)
		}
		instrument.SetAttrs(ctx, attribute.Int("result.count", len(items)))
		setSpanHeader(w, reqCtx)
		middleware.WriteSuccessEnvelope(w, reqCtx, http.StatusOK, digestWorkloadsPayload{Digest: digest, Workloads: items})
		return nil
	}, attribute.String("app.feature", "image-security"), attribute.String("app.role", "handler"))
}

func (h *ImageSecurityHandler) HandleVEX(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), "image-security.vex.handler", func(ctx context.Context) error {
		reqCtx := r.WithContext(ctx)
		if r.Method == http.MethodGet {
			return h.getVEX(w, reqCtx, ctx)
		}
		return h.saveVEX(w, reqCtx, ctx)
	}, attribute.String("app.feature", "image-security"), attribute.String("app.role", "handler"))
}

func (h *ImageSecurityHandler) getVEX(w http.ResponseWriter, reqCtx *http.Request, ctx context.Context) error {
	tenantID := strings.TrimSpace(reqCtx.URL.Query().Get("tenantId"))
	if err := middleware.VerifyPrincipalMatch(reqCtx, tenantID); err != nil {
		return writeDomainError(w, reqCtx, err)
	}
	digest := strings.TrimSpace(reqCtx.URL.Query().Get("digest"))
	items, err := h.svc.ListActiveVEXByDigest(ctx, tenantID, digest)
	if err != nil {
		return writeDomainError(w, reqCtx, err)
	}
	setSpanHeader(w, reqCtx)
	middleware.WriteSuccessEnvelope(w, reqCtx, http.StatusOK, digestVEXPayload{Digest: digest, VEXStatements: items})
	return nil
}

func (h *ImageSecurityHandler) saveVEX(w http.ResponseWriter, reqCtx *http.Request, ctx context.Context) error {
	var req struct {
		TenantID string                 `json:"tenantId"`
		VEX      contracts.VEXStatement `json:"vex"`
	}
	if err := decodeClosedJSON(w, reqCtx, &req); err != nil {
		return err
	}
	if err := middleware.VerifyPrincipalMatch(reqCtx, req.TenantID); err != nil {
		return writeDomainError(w, reqCtx, err)
	}
	if err := h.svc.SaveVEXStatement(ctx, req.TenantID, req.VEX); err != nil {
		return writeDomainError(w, reqCtx, err)
	}
	setSpanHeader(w, reqCtx)
	middleware.WriteSuccessEnvelope(w, reqCtx, http.StatusCreated, map[string]string{"status": "created"})
	return nil
}

func (h *ImageSecurityHandler) HandleQuarantine(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), "image-security.quarantine.handler", func(ctx context.Context) error {
		reqCtx := r.WithContext(ctx)
		var req contracts.QuarantineRequest
		if err := decodeClosedJSON(w, reqCtx, &req); err != nil {
			return err
		}
		if err := middleware.VerifyPrincipalMatch(reqCtx, req.TenantID); err != nil {
			return writeDomainError(w, reqCtx, err)
		}
		affected, err := h.svc.QuarantineDigest(ctx, req)
		if err != nil {
			return writeDomainError(w, reqCtx, err)
		}
		setSpanHeader(w, reqCtx)
		middleware.WriteSuccessEnvelope(w, reqCtx, http.StatusOK, quarantineResponsePayload{Status: "quarantined", AffectedWorkloads: affected})
		return nil
	}, attribute.String("app.feature", "image-security"), attribute.String("app.role", "handler"))
}

func (h *ImageSecurityHandler) HandleTriggerRescan(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), "image-security.trigger_rescan.handler", func(ctx context.Context) error {
		reqCtx := r.WithContext(ctx)
		tenantID := strings.TrimSpace(r.URL.Query().Get("tenantId"))
		if err := middleware.VerifyPrincipalMatch(reqCtx, tenantID); err != nil {
			return writeDomainError(w, reqCtx, err)
		}
		if sub := middleware.GetSubjectFromContext(reqCtx.Context()); sub != nil && sub.TenantID != "" {
			tenantID = sub.TenantID
		}
		if tenantID == "" {
			return writeDomainError(w, reqCtx, errors.NewValidationError("tenantId is required"))
		}
		count, err := h.svc.TriggerStaleRescan(ctx, tenantID, 0)
		if err != nil {
			return writeDomainError(w, reqCtx, err)
		}
		setSpanHeader(w, reqCtx)
		middleware.WriteSuccessEnvelope(w, reqCtx, http.StatusOK, rescanResponsePayload{Status: "completed", RescannedCount: count})
		return nil
	}, attribute.String("app.feature", "image-security"), attribute.String("app.role", "handler"))
}

func (h *ImageSecurityHandler) handleAssessWithMode(w http.ResponseWriter, r *http.Request, spanName, mode string) {
	_ = instrument.Span(r.Context(), spanName, func(ctx context.Context) error {
		reqCtx := r.WithContext(ctx)
		var cmd contracts.ImageScanCommand
		if err := decodeClosedJSON(w, reqCtx, &cmd); err != nil {
			return err
		}
		if err := middleware.VerifyPrincipalMatch(reqCtx, cmd.TenantID); err != nil {
			return writeDomainError(w, reqCtx, err)
		}
		verdict, err := h.svc.AssessImageAdmissionWithMode(ctx, cmd, mode)
		return emitVerdictResponse(w, reqCtx, verdict, err)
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
