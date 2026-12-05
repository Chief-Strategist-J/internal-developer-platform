/*
ALGORITHM & ARCHITECTURE BLUEPRINT: POLICY-AS-CODE REST INGRESS HANDLER

1. Ingress Flow Execution:
  - Ingests W3C traceparent, correlation, causation, and tenant headers.
  - Enforces Tier-2 handler spans ("policy.handler.*") wrapping all endpoint executions.
  - Dispatches to PolicyAsCodeService under child span.
  - Returns typed ApiResponse envelopes with no inline comments inside function bodies.
  - Adheres strictly to 06-writing-conditions.md and 4-performance-and-durability.md.
*/
package restv1

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"internal-developer-platform/src/features/policy-as-code/internal/contracts"
	"internal-developer-platform/src/features/policy-as-code/internal/domain/machines"
	"internal-developer-platform/src/features/policy-as-code/internal/domain/workflows"
	"internal-developer-platform/src/features/policy-as-code/internal/service"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/shared/constants"
	appErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/utils"
)

type PolicyAsCodeHandler struct {
	service *service.PolicyAsCodeService
}

func NewPolicyAsCodeHandler(s *service.PolicyAsCodeService) *PolicyAsCodeHandler {
	return &PolicyAsCodeHandler{service: s}
}

type LifecycleTransitionRequest struct {
	Event            string `json:"event"`
	ActiveViolations int    `json:"activeViolations"`
}

func (h *PolicyAsCodeHandler) CreatePolicy(w http.ResponseWriter, r *http.Request) {
	_ = observability.WithSpan(r.Context(), "policy.handler.create_policy", func(ctx context.Context) error {
		meta := middleware.ExtractIngressMetadata(r)
		var p contracts.PolicyRecord
		if status, code, err := middleware.DecodeStrictJSON(r, &p); err != nil {
			middleware.WriteProblem(w, r, status, code, err.Error())
			return err
		}

		if (p.TenantID == "") && (meta.TenantID != "") {
			p.TenantID = meta.TenantID
		}
		if err := middleware.VerifyPrincipalMatch(r, p.TenantID); err != nil {
			h.handleError(w, r, meta, err)
			return err
		}
		if (p.CorrelationID == "") && (meta.CorrelationID != "") {
			p.CorrelationID = meta.CorrelationID
		}

		created, err := h.service.CreatePolicy(ctx, p)
		if err != nil {
			h.handleError(w, r, meta, err)
			return err
		}

		h.writeSuccessResponse(w, r, http.StatusCreated, created, meta)
		return nil
	})
}

func (h *PolicyAsCodeHandler) GetPolicy(w http.ResponseWriter, r *http.Request) {
	_ = observability.WithSpan(r.Context(), "policy.handler.get_policy", func(ctx context.Context) error {
		meta := middleware.ExtractIngressMetadata(r)
		tenantID := r.URL.Query().Get("tenantId")
		if tenantID == "" {
			tenantID = meta.TenantID
		}
		if tenantID == "" {
			err := appErrors.NewValidationError("tenantId query parameter or header is required")
			h.handleError(w, r, meta, err)
			return err
		}

		policyID, err := extractPolicyID(r.URL.Path)
		if err != nil {
			h.writeErrorResponse(w, r, http.StatusBadRequest, constants.ErrCodeValidationFailed, err.Error(), meta)
			return err
		}

		record, err := h.service.GetPolicy(ctx, tenantID, policyID)
		if err != nil {
			h.handleError(w, r, meta, err)
			return err
		}

		h.writeSuccessResponse(w, r, http.StatusOK, record, meta)
		return nil
	})
}

func (h *PolicyAsCodeHandler) ListActivePolicies(w http.ResponseWriter, r *http.Request) {
	_ = observability.WithSpan(r.Context(), "policy.handler.list_active", func(ctx context.Context) error {
		meta := middleware.ExtractIngressMetadata(r)
		tenantID := r.URL.Query().Get("tenantId")
		if tenantID == "" {
			tenantID = meta.TenantID
		}
		if tenantID == "" {
			err := appErrors.NewValidationError("tenantId query parameter or header is required")
			h.handleError(w, r, meta, err)
			return err
		}

		records, err := h.service.ListActivePolicies(ctx, tenantID)
		if err != nil {
			h.handleError(w, r, meta, err)
			return err
		}

		paged, pageReq, pErr := middleware.PaginateSlice(r.WithContext(ctx), records, func(p contracts.PolicyRecord) string { return p.ID }, middleware.BuildFilterHash("tenantId="+tenantID))
		if pErr != nil {
			h.handleError(w, r, meta, pErr)
			return pErr
		}

		h.writeSuccessResponse(w, pageReq, http.StatusOK, paged, meta)
		return nil
	})
}

func (h *PolicyAsCodeHandler) TransitionLifecycle(w http.ResponseWriter, r *http.Request) {
	_ = observability.WithSpan(r.Context(), "policy.handler.transition_lifecycle", func(ctx context.Context) error {
		meta := middleware.ExtractIngressMetadata(r)
		tenantID := r.URL.Query().Get("tenantId")
		if tenantID == "" {
			tenantID = meta.TenantID
		}
		if tenantID == "" {
			err := appErrors.NewValidationError("tenantId is required")
			h.handleError(w, r, meta, err)
			return err
		}

		policyID, err := extractPolicySubID(r.URL.Path, "lifecycle")
		if err != nil {
			h.writeErrorResponse(w, r, http.StatusBadRequest, constants.ErrCodeValidationFailed, err.Error(), meta)
			return err
		}

		var req LifecycleTransitionRequest
		if status, code, err := middleware.DecodeStrictJSON(r, &req); err != nil {
			middleware.WriteProblem(w, r, status, code, err.Error())
			return err
		}

		event := machines.PolicyLifecycleEvent(strings.ToUpper(strings.TrimSpace(req.Event)))
		updated, err := h.service.TransitionPolicyLifecycle(ctx, tenantID, policyID, event, req.ActiveViolations)
		if err != nil {
			h.handleError(w, r, meta, err)
			return err
		}

		h.writeSuccessResponse(w, r, http.StatusOK, updated, meta)
		return nil
	})
}

func (h *PolicyAsCodeHandler) RequestException(w http.ResponseWriter, r *http.Request) {
	_ = observability.WithSpan(r.Context(), "policy.handler.request_exception", func(ctx context.Context) error {
		meta := middleware.ExtractIngressMetadata(r)
		policyID, err := extractPolicySubID(r.URL.Path, "exceptions")
		if err != nil {
			h.writeErrorResponse(w, r, http.StatusBadRequest, constants.ErrCodeValidationFailed, err.Error(), meta)
			return err
		}

		var exc contracts.PolicyExceptionRecord
		if status, code, err := middleware.DecodeStrictJSON(r, &exc); err != nil {
			middleware.WriteProblem(w, r, status, code, err.Error())
			return err
		}

		exc.PolicyID = policyID
		if (exc.TenantID == "") && (meta.TenantID != "") {
			exc.TenantID = meta.TenantID
		}
		if err := middleware.VerifyPrincipalMatch(r, exc.TenantID); err != nil {
			h.handleError(w, r, meta, err)
			return err
		}

		saved, err := h.service.RequestException(ctx, exc)
		if err != nil {
			h.handleError(w, r, meta, err)
			return err
		}

		h.writeSuccessResponse(w, r, http.StatusCreated, saved, meta)
		return nil
	})
}

func (h *PolicyAsCodeHandler) EvaluateAdmission(w http.ResponseWriter, r *http.Request) {
	_ = observability.WithSpan(r.Context(), "policy.handler.evaluate_admission", func(ctx context.Context) error {
		meta := middleware.ExtractIngressMetadata(r)
		var input workflows.AdmissionEvaluationInput
		if status, code, err := middleware.DecodeStrictJSON(r, &input); err != nil {
			middleware.WriteProblem(w, r, status, code, err.Error())
			return err
		}

		if (input.TenantID == "") && (meta.TenantID != "") {
			input.TenantID = meta.TenantID
		}
		if err := middleware.VerifyPrincipalMatch(r, input.TenantID); err != nil {
			h.handleError(w, r, meta, err)
			return err
		}

		verdict, err := h.service.EvaluateAdmission(ctx, input)
		if err != nil {
			h.handleError(w, r, meta, err)
			return err
		}

		h.writeSuccessResponse(w, r, http.StatusOK, verdict, meta)
		return nil
	})
}

type ResolveViolationRequest struct {
	Version int64 `json:"version"`
}

func (h *PolicyAsCodeHandler) ListViolations(w http.ResponseWriter, r *http.Request) {
	_ = observability.WithSpan(r.Context(), "policy.handler.list_violations", func(ctx context.Context) error {
		meta := middleware.ExtractIngressMetadata(r)
		tenantID := r.URL.Query().Get("tenantId")
		if tenantID == "" {
			tenantID = meta.TenantID
		}
		if tenantID == "" {
			err := appErrors.NewValidationError("tenantId is required")
			h.handleError(w, r, meta, err)
			return err
		}

		policyID, err := extractPolicySubID(r.URL.Path, "violations")
		if err != nil {
			h.writeErrorResponse(w, r, http.StatusBadRequest, constants.ErrCodeValidationFailed, err.Error(), meta)
			return err
		}

		violations, err := h.service.ListActiveViolations(ctx, tenantID, policyID)
		if err != nil {
			h.handleError(w, r, meta, err)
			return err
		}

		paged, pageReq, pErr := middleware.PaginateSlice(r.WithContext(ctx), violations, func(v contracts.PolicyViolationRecord) string { return v.ID }, middleware.BuildFilterHash("policyId="+policyID, "tenantId="+tenantID))
		if pErr != nil {
			h.handleError(w, r, meta, pErr)
			return pErr
		}

		h.writeSuccessResponse(w, pageReq, http.StatusOK, paged, meta)
		return nil
	})
}

func (h *PolicyAsCodeHandler) ResolveViolation(w http.ResponseWriter, r *http.Request) {
	_ = observability.WithSpan(r.Context(), "policy.handler.resolve_violation", func(ctx context.Context) error {
		meta := middleware.ExtractIngressMetadata(r)
		tenantID := r.URL.Query().Get("tenantId")
		if tenantID == "" {
			tenantID = meta.TenantID
		}
		if tenantID == "" {
			err := appErrors.NewValidationError("tenantId is required")
			h.handleError(w, r, meta, err)
			return err
		}

		policyID, violationID, err := extractPolicyViolationResolveIDs(r.URL.Path)
		if err != nil {
			h.writeErrorResponse(w, r, http.StatusBadRequest, constants.ErrCodeValidationFailed, err.Error(), meta)
			return err
		}

		var req ResolveViolationRequest
		if status, code, err := middleware.DecodeStrictJSON(r, &req); err != nil {
			middleware.WriteProblem(w, r, status, code, err.Error())
			return err
		}

		err = h.service.ResolveViolation(ctx, tenantID, violationID, req.Version)
		if err != nil {
			h.handleError(w, r, meta, err)
			return err
		}

		h.writeSuccessResponse(w, r, http.StatusOK, map[string]string{
			"policyId":    policyID,
			"violationId": violationID,
			"status":      "RESOLVED",
		}, meta)
		return nil
	})
}

func (h *PolicyAsCodeHandler) ExecuteAuditScan(w http.ResponseWriter, r *http.Request) {
	_ = observability.WithSpan(r.Context(), "policy.handler.execute_audit_scan", func(ctx context.Context) error {
		meta := middleware.ExtractIngressMetadata(r)
		var input workflows.AuditScanInput
		if status, code, err := middleware.DecodeStrictJSON(r, &input); err != nil {
			middleware.WriteProblem(w, r, status, code, err.Error())
			return err
		}

		if (input.TenantID == "") && (meta.TenantID != "") {
			input.TenantID = meta.TenantID
		}
		if err := middleware.VerifyPrincipalMatch(r, input.TenantID); err != nil {
			h.handleError(w, r, meta, err)
			return err
		}

		report, err := h.service.ExecuteAuditScan(ctx, input)
		if err != nil {
			h.handleError(w, r, meta, err)
			return err
		}

		h.writeSuccessResponse(w, r, http.StatusOK, report, meta)
		return nil
	})
}

type ReconcileExceptionsResponse struct {
	ReconciledCount int `json:"reconciledCount"`
}

func (h *PolicyAsCodeHandler) ReconcileExceptions(w http.ResponseWriter, r *http.Request) {
	_ = observability.WithSpan(r.Context(), "policy.handler.reconcile_exceptions", func(ctx context.Context) error {
		meta := middleware.ExtractIngressMetadata(r)
		tenantID := r.URL.Query().Get("tenantId")
		if tenantID == "" {
			tenantID = meta.TenantID
		}
		if tenantID == "" {
			err := appErrors.NewValidationError("tenantId is required")
			h.handleError(w, r, meta, err)
			return err
		}

		count, err := h.service.ReconcileExpiredExceptions(ctx, tenantID)
		if err != nil {
			h.handleError(w, r, meta, err)
			return err
		}

		h.writeSuccessResponse(w, r, http.StatusOK, ReconcileExceptionsResponse{ReconciledCount: count}, meta)
		return nil
	})
}

func (h *PolicyAsCodeHandler) handleError(w http.ResponseWriter, r *http.Request, _ utils.IngressMetadata, err error) {
	middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
}

func (h *PolicyAsCodeHandler) writeSuccessResponse(w http.ResponseWriter, r *http.Request, status int, data any, _ utils.IngressMetadata) {
	middleware.WriteSuccessEnvelope(w, r, status, data)
}

func (h *PolicyAsCodeHandler) writeErrorResponse(w http.ResponseWriter, r *http.Request, status int, code, msg string, _ utils.IngressMetadata) {
	middleware.WriteProblem(w, r, status, code, msg)
}

func extractPolicyID(urlPath string) (string, error) {
	trimmed := strings.Trim(urlPath, "/")
	parts := strings.Split(trimmed, "/")
	if len(parts) < 4 {
		return "", errors.New("missing policy id in path")
	}
	id := parts[len(parts)-1]
	if id == "" {
		return "", errors.New("invalid policy id in path")
	}
	return id, nil
}

func extractPolicySubID(urlPath string, expectedSub string) (string, error) {
	trimmed := strings.Trim(urlPath, "/")
	parts := strings.Split(trimmed, "/")
	if len(parts) < 5 {
		return "", errors.New("missing policy id in path")
	}
	if parts[len(parts)-1] != expectedSub {
		return "", errors.New("invalid sub-resource path")
	}
	id := parts[len(parts)-2]
	if id == "" {
		return "", errors.New("invalid policy id in path")
	}
	return id, nil
}

func extractPolicyViolationResolveIDs(urlPath string) (string, string, error) {
	trimmed := strings.Trim(urlPath, "/")
	parts := strings.Split(trimmed, "/")
	if len(parts) < 7 {
		return "", "", errors.New("invalid violation resolve path")
	}
	if parts[len(parts)-1] != "resolve" || parts[len(parts)-3] != "violations" {
		return "", "", errors.New("invalid violation resolve path")
	}
	policyID := parts[len(parts)-4]
	violationID := parts[len(parts)-2]
	if policyID == "" || violationID == "" {
		return "", "", errors.New("missing policy or violation id in path")
	}
	return policyID, violationID, nil
}
