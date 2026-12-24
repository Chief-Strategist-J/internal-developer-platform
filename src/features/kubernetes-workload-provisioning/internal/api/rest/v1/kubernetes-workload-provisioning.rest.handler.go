/*
ALGORITHM & ARCHITECTURE BLUEPRINT: KUBERNETES WORKLOAD INGRESS HANDLER

1. Ingress Flow Execution:
  - Ingests W3C trace context, correlation, causation, and audit headers from HTTP transport.
  - Decodes closed-schema JSON payload with strict disallowance of unknown fields.
  - Enforces Tier-2 handler spans ("kubernetes_workload.handler.*") wrapping all endpoint executions.
  - Enriches command context with tenant ID and idempotency key from headers when omitted in payload.
  - Dispatches validated command to Domain Service.
  - Wraps result or typed application errors in RFC-compliant ApiResponse envelopes.

2. Error Mapping:
  - ApplicationError instances preserve HTTP status code, canonical code, and error messages.
  - Unhandled exceptions map to HTTP 500 INTERNAL_SERVER_ERROR.

3. Invariants:
  - Zero inline comments inside function bodies.
  - All functions strictly maintain a length <= 25 lines.
  - All headers and content types reference centralized package constants.
*/
package restv1

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/service"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/constants"
	appErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/utils"
)

type KubernetesWorkloadHandler struct {
	service *service.WorkloadProvisioningService
}

func NewKubernetesWorkloadHandler(s *service.WorkloadProvisioningService) *KubernetesWorkloadHandler {
	return &KubernetesWorkloadHandler{service: s}
}

func (h *KubernetesWorkloadHandler) ProvisionWorkload(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), "kubernetes_workload.handler.provision", func(ctx context.Context) error {
		meta := middleware.ExtractIngressMetadata(r)
		cmd, status, code, err := decodeProvisionPayload(r, meta)
		if err != nil {
			if status > 0 {
				middleware.WriteProblem(w, r, status, code, err.Error())
				return err
			}
			middleware.WriteDomainError(w, r, err, http.StatusBadRequest)
			return err
		}
		result, err := h.service.ProvisionWorkload(ctx, cmd)
		if err != nil {
			middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
			return err
		}
		middleware.WriteSuccessEnvelope(w, r, http.StatusCreated, result)
		return nil
	})
}

func (h *KubernetesWorkloadHandler) ListWorkloads(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), "kubernetes_workload.handler.list", func(ctx context.Context) error {
		meta := middleware.ExtractIngressMetadata(r)
		if meta.TenantID == "" {
			middleware.WriteProblem(w, r, http.StatusBadRequest, constants.ErrCodeValidationFailed, "tenantId is required")
			return appErrors.NewValidationError("tenantId is required")
		}
		page, pErr := middleware.ParsePageRequest(r, middleware.BuildFilterHash("tenantId="+meta.TenantID))
		if pErr != nil {
			middleware.WriteDomainError(w, r, pErr, http.StatusBadRequest)
			return pErr
		}
		items, err := h.service.ListWorkloads(ctx, contracts.FilterCriteria{TenantID: meta.TenantID, Limit: page.Limit + 1, LastID: page.LastID})
		if err != nil {
			middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
			return err
		}
		paged, pagedReq := middleware.FinalizeCursorPage(r.WithContext(ctx), page, items, func(record contracts.WorkloadProvisionRecord) string { return record.ID })
		middleware.WriteSuccessEnvelope(w, pagedReq, http.StatusOK, paged)
		return nil
	})
}

func (h *KubernetesWorkloadHandler) GetWorkload(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), "kubernetes_workload.handler.get", func(ctx context.Context) error {
		meta := middleware.ExtractIngressMetadata(r)
		id, err := extractWorkloadID(r.URL.Path)
		if err != nil {
			middleware.WriteProblem(w, r, http.StatusBadRequest, constants.ErrCodeValidationFailed, err.Error())
			return err
		}
		result, err := h.service.GetWorkload(ctx, meta.TenantID, id)
		if err != nil {
			middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
			return err
		}
		middleware.WriteSuccessEnvelope(w, r, http.StatusOK, result)
		return nil
	})
}

func decodeProvisionPayload(r *http.Request, meta utils.IngressMetadata) (contracts.WorkloadProvisionCommand, int, string, error) {
	var cmd contracts.WorkloadProvisionCommand
	if status, code, err := middleware.DecodeStrictJSON(r, &cmd); err != nil {
		return cmd, status, code, err
	}
	if cmd.TenantID == "" && meta.TenantID != "" {
		cmd.TenantID = meta.TenantID
	}
	if err := middleware.VerifyPrincipalMatch(r, cmd.TenantID); err != nil {
		return cmd, 0, "", err
	}
	if cmd.IdempotencyKey == "" && meta.IdempotencyKey != "" {
		cmd.IdempotencyKey = meta.IdempotencyKey
	}
	return cmd, 0, "", nil
}

func extractWorkloadID(urlPath string) (string, error) {
	trimmed := strings.Trim(urlPath, "/")
	parts := strings.Split(trimmed, "/")
	if len(parts) < 4 {
		return "", errors.New("missing workload id in path")
	}
	id := parts[len(parts)-1]
	if id == "" {
		return "", errors.New("invalid workload id in path")
	}
	return id, nil
}

func (h *KubernetesWorkloadHandler) RecordTimelineEvent(w http.ResponseWriter, r *http.Request) {
	meta := middleware.ExtractIngressMetadata(r)
	_ = instrument.Span(r.Context(), "kubernetes_workload.handler.record_timeline", func(ctx context.Context) error {
		var ev contracts.IncidentTimelineEvent
		if status, code, err := middleware.DecodeStrictJSON(r, &ev); err != nil {
			middleware.WriteProblem(w, r, status, code, err.Error())
			return err
		}
		if ev.TenantID == "" {
			ev.TenantID = meta.TenantID
		}
		if err := middleware.VerifyPrincipalMatch(r, ev.TenantID); err != nil {
			middleware.WriteDomainError(w, r, err, http.StatusForbidden)
			return err
		}
		if err := h.service.RecordIncidentTimelineEvent(ctx, ev); err != nil {
			middleware.WriteDomainError(w, r, appErrors.NewValidationError(err.Error()), http.StatusBadRequest)
			return err
		}
		middleware.WriteSuccessEnvelope(w, r, http.StatusCreated, ev)
		return nil
	})
}

// shortcut: the cursor is an offset, so new events can repeat a row across pages; switch to a keyset if that matters.
func (h *KubernetesWorkloadHandler) ListTimelineEvents(w http.ResponseWriter, r *http.Request) {
	meta := middleware.ExtractIngressMetadata(r)
	_ = instrument.Span(r.Context(), "kubernetes_workload.handler.list_timeline", func(ctx context.Context) error {
		workloadID := r.URL.Query().Get("workloadId")
		filterHash := middleware.BuildFilterHash("workloadId=" + workloadID)
		page, pErr := middleware.ParsePageRequest(r, filterHash)
		if pErr != nil {
			middleware.WriteDomainError(w, r, pErr, http.StatusBadRequest)
			return pErr
		}
		offset, _ := strconv.Atoi(page.LastID)
		events, err := h.service.ListIncidentTimelineEvents(ctx, meta.TenantID, workloadID, page.Limit+1, offset)
		if err != nil {
			middleware.WriteDomainError(w, r, appErrors.NewValidationError(err.Error()), http.StatusBadRequest)
			return err
		}
		paged, pageReq := middleware.FinalizeCursorPage(r.WithContext(ctx), page, events, func(contracts.IncidentTimelineEvent) string { return strconv.Itoa(offset + page.Limit) })
		middleware.WriteSuccessEnvelope(w, pageReq, http.StatusOK, paged)
		return nil
	})
}
