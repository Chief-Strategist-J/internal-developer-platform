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
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"internal-developer-platform/src/features/policy-as-code/internal/contracts"
	"internal-developer-platform/src/features/policy-as-code/internal/domain/machines"
	"internal-developer-platform/src/features/policy-as-code/internal/domain/workflows"
	"internal-developer-platform/src/features/policy-as-code/internal/service"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/constants"
	appErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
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

type ResolveViolationResponse struct {
	PolicyID    string `json:"policyId"`
	ViolationID string `json:"violationId"`
	Status      string `json:"status"`
}

type CreatePolicyInput struct {
	PublicID         string                         `json:"publicId,omitempty"`
	Source           contracts.PolicySource         `json:"source"`
	ExternalID       string                         `json:"externalId"`
	CorrelationID    string                         `json:"correlationId,omitempty"`
	Name             string                         `json:"name"`
	Description      string                         `json:"description"`
	EnforcementPoint contracts.EnforcementPoint     `json:"enforcementPoint"`
	Severity         contracts.PolicySeverity       `json:"severity"`
	LifecycleState   contracts.PolicyLifecycleState `json:"lifecycleState,omitempty"`
	RuleExpression   string                         `json:"ruleExpression"`
	Exceptable       bool                           `json:"exceptable"`
	DetectionPair    string                         `json:"detectionPair"`

	AppliesToProviders []string        `json:"appliesToProviders,omitempty"`
	AppliesToTiers     []string        `json:"appliesToTiers,omitempty"`
	Rule               json.RawMessage `json:"rule,omitempty"`
}

func (h *PolicyAsCodeHandler) CreatePolicy(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), "policy.handler.create_policy", func(ctx context.Context) error {
		var dto CreatePolicyInput
		if status, code, err := middleware.DecodeStrictJSON(r, &dto); err != nil {
			middleware.WriteProblem(w, r, status, code, err.Error())
			return err
		}
		if err := middleware.VerifyPrincipalMatch(r, ""); err != nil {
			h.handleError(w, r, err)
			return err
		}
		p := policyRecordFromCreateInput(r, dto)
		created, err := h.service.CreatePolicy(ctx, p)
		if err != nil {
			h.handleError(w, r, err)
			return err
		}
		w.Header().Set(constants.HeaderLocation, constants.EndpointPoliciesPrefix+created.ID)
		writeSuccessResponse(w, r, http.StatusCreated, created)
		return nil
	})
}

func policyRecordFromCreateInput(r *http.Request, dto CreatePolicyInput) contracts.PolicyRecord {
	meta := middleware.ExtractIngressMetadata(r)
	tenantID, _ := middleware.PrincipalTenant(r)
	corrID := dto.CorrelationID
	if corrID == "" {
		corrID = meta.CorrelationID
	}
	return contracts.PolicyRecord{
		PublicID:         dto.PublicID,
		TenantID:         tenantID,
		Source:           dto.Source,
		ExternalID:       dto.ExternalID,
		CorrelationID:    corrID,
		Name:             dto.Name,
		Description:      dto.Description,
		EnforcementPoint: dto.EnforcementPoint,
		Severity:         dto.Severity,
		LifecycleState:   dto.LifecycleState,
		RuleExpression:   dto.RuleExpression,
		Exceptable:       dto.Exceptable,
		DetectionPair:    dto.DetectionPair,

		AppliesToProviders: dto.AppliesToProviders,
		AppliesToTiers:     dto.AppliesToTiers,
		Rule:               dto.Rule,
	}
}

func (h *PolicyAsCodeHandler) GetPolicy(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), "policy.handler.get_policy", func(ctx context.Context) error {
		meta := middleware.ExtractIngressMetadata(r)
		tenantID, err := h.resolveQueryTenant(w, r, meta)
		if err != nil {
			return err
		}
		policyID, err := extractPolicyID(r.URL.Path)
		if err != nil {
			h.writeErrorResponse(w, r, http.StatusBadRequest, constants.ErrCodeValidationFailed, err.Error())
			return err
		}
		record, err := h.service.GetPolicy(ctx, tenantID, policyID)
		if err != nil {
			h.handleError(w, r, err)
			return err
		}
		writeSuccessResponse(w, r, http.StatusOK, record)
		return nil
	})
}

func (h *PolicyAsCodeHandler) ListPolicies(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), "policy.handler.list", func(ctx context.Context) error {
		meta := middleware.ExtractIngressMetadata(r)
		tenantID, err := h.resolveQueryTenant(w, r, meta)
		if err != nil {
			return err
		}
		activeFlag := "false"
		if strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("activeOnly")), "true") {
			activeFlag = "true"
		}
		records, err := h.loadPolicies(ctx, tenantID, activeFlag == "true")
		if err != nil {
			h.handleError(w, r, err)
			return err
		}
		hash := middleware.BuildFilterHash("tenantId="+tenantID, "activeOnly="+activeFlag)
		paged, pageReq, pErr := middleware.PaginateSlice(r.WithContext(ctx), records, func(p contracts.PolicyRecord) string { return p.ID }, hash)
		if pErr != nil {
			h.handleError(w, r, pErr)
			return pErr
		}
		writeSuccessResponse(w, pageReq, http.StatusOK, paged)
		return nil
	})
}

func (h *PolicyAsCodeHandler) loadPolicies(ctx context.Context, tenantID string, activeOnly bool) ([]contracts.PolicyRecord, error) {
	if activeOnly {
		return h.service.ListActivePolicies(ctx, tenantID)
	}
	return h.service.ListPolicies(ctx, tenantID)
}

func decodePolicyPatch(w http.ResponseWriter, r *http.Request) (service.PolicyPatch, error) {
	var patch service.PolicyPatch
	status, code, err := middleware.DecodeStrictJSON(r, &patch)
	if err != nil {
		middleware.WriteProblem(w, r, status, code, err.Error())
	}
	return patch, err
}

func (h *PolicyAsCodeHandler) UpdatePolicy(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), "policy.handler.update_policy", func(ctx context.Context) error {
		tenantID, err := h.resolveQueryTenant(w, r, middleware.ExtractIngressMetadata(r))
		if err != nil {
			return err
		}
		policyID, err := extractPolicyID(r.URL.Path)
		if err != nil {
			h.writeErrorResponse(w, r, http.StatusBadRequest, constants.ErrCodeValidationFailed, err.Error())
			return err
		}
		version, err := ifMatchVersion(r)
		if err != nil {
			h.handleError(w, r, err)
			return err
		}
		patch, err := decodePolicyPatch(w, r)
		if err != nil {
			return err
		}
		updated, err := h.service.UpdatePolicy(ctx, tenantID, policyID, version, patch)
		if err != nil {
			h.handleError(w, r, err)
			return err
		}
		w.Header().Set(constants.HeaderETag, strconv.Quote(strconv.FormatInt(int64(updated.Version), 10)))
		writeSuccessResponse(w, r, http.StatusOK, updated)
		return nil
	})
}

func ifMatchVersion(r *http.Request) (int64, error) {
	raw := strings.Trim(r.Header.Get(constants.HeaderIfMatch), `" `)
	if raw == "" {
		return 0, appErrors.NewPreconditionRequiredError("If-Match header is required")
	}
	version, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || version <= 0 {
		return 0, appErrors.NewValidationError("If-Match must be a positive version number")
	}
	return version, nil
}

func (h *PolicyAsCodeHandler) TransitionLifecycle(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), "policy.handler.transition_lifecycle", func(ctx context.Context) error {
		meta := middleware.ExtractIngressMetadata(r)
		tenantID, err := h.resolveQueryTenant(w, r, meta)
		if err != nil {
			return err
		}
		policyID, err := extractPolicySubID(r.URL.Path, "lifecycle")
		if err != nil {
			h.writeErrorResponse(w, r, http.StatusBadRequest, constants.ErrCodeValidationFailed, err.Error())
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
			h.handleError(w, r, err)
			return err
		}
		writeSuccessResponse(w, r, http.StatusOK, updated)
		return nil
	})
}

func (h *PolicyAsCodeHandler) RequestException(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), "policy.handler.request_exception", func(ctx context.Context) error {
		meta := middleware.ExtractIngressMetadata(r)
		policyID, err := extractPolicySubID(r.URL.Path, "exceptions")
		if err != nil {
			h.writeErrorResponse(w, r, http.StatusBadRequest, constants.ErrCodeValidationFailed, err.Error())
			return err
		}
		exc, err := h.decodeExceptionInput(w, r, meta, policyID)
		if err != nil {
			return err
		}
		saved, err := h.service.RequestException(ctx, exc)
		if err != nil {
			h.handleError(w, r, err)
			return err
		}
		w.Header().Set(constants.HeaderLocation, constants.EndpointPoliciesPrefix+policyID+"/exceptions/"+saved.ID)
		writeSuccessResponse(w, r, http.StatusCreated, saved)
		return nil
	})
}

func (h *PolicyAsCodeHandler) decodeExceptionInput(w http.ResponseWriter, r *http.Request, meta utils.IngressMetadata, policyID string) (contracts.PolicyExceptionRecord, error) {
	var exc contracts.PolicyExceptionRecord
	if status, code, err := middleware.DecodeStrictJSON(r, &exc); err != nil {
		middleware.WriteProblem(w, r, status, code, err.Error())
		return exc, err
	}
	exc.PolicyID = policyID
	if (exc.TenantID == "") && (meta.TenantID != "") {
		exc.TenantID = meta.TenantID
	}
	if err := middleware.VerifyPrincipalMatch(r, exc.TenantID); err != nil {
		h.handleError(w, r, err)
		return exc, err
	}
	return exc, nil
}

// EvaluateAdmissionRequest carries the workload only: policies, exceptions, role and clock are the server's.
// CallerRole and Timestamp are still accepted from older clients and ignored.
type EvaluateAdmissionRequest struct {
	TenantID     string
	Namespace    string
	WorkloadID   string
	ResourceJSON string
	CallerRole   json.RawMessage
	Timestamp    json.RawMessage
}

func (h *PolicyAsCodeHandler) EvaluateAdmission(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), "policy.handler.evaluate_admission", func(ctx context.Context) error {
		meta := middleware.ExtractIngressMetadata(r)
		var req EvaluateAdmissionRequest
		if status, code, err := middleware.DecodeStrictJSON(r, &req); err != nil {
			middleware.WriteProblem(w, r, status, code, err.Error())
			return err
		}
		input := workflows.AdmissionEvaluationInput{
			TenantID: req.TenantID, Namespace: req.Namespace, WorkloadID: req.WorkloadID, ResourceJSON: req.ResourceJSON,
		}
		if middleware.IsPlatformPrincipal(r) {
			input.CallerRole = authz.RolePlatformAdmin
		}
		if (input.TenantID == "") && (meta.TenantID != "") {
			input.TenantID = meta.TenantID
		}
		if err := middleware.VerifyPrincipalMatch(r, input.TenantID); err != nil {
			h.handleError(w, r, err)
			return err
		}
		verdict, err := h.service.EvaluateAdmission(ctx, input)
		if err != nil {
			h.handleError(w, r, err)
			return err
		}
		writeSuccessResponse(w, r, http.StatusOK, verdict)
		return nil
	})
}

type ResolveViolationRequest struct {
	Version int64 `json:"version"`
}

func (h *PolicyAsCodeHandler) ListViolations(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), "policy.handler.list_violations", func(ctx context.Context) error {
		meta := middleware.ExtractIngressMetadata(r)
		tenantID, err := h.resolveQueryTenant(w, r, meta)
		if err != nil {
			return err
		}
		policyID, err := extractPolicySubID(r.URL.Path, "violations")
		if err != nil {
			h.writeErrorResponse(w, r, http.StatusBadRequest, constants.ErrCodeValidationFailed, err.Error())
			return err
		}
		violations, err := h.service.ListActiveViolations(ctx, tenantID, policyID)
		if err != nil {
			h.handleError(w, r, err)
			return err
		}
		paged, pageReq, pErr := middleware.PaginateSlice(r.WithContext(ctx), violations, func(v contracts.PolicyViolationRecord) string { return v.ID }, middleware.BuildFilterHash("policyId="+policyID, "tenantId="+tenantID))
		if pErr != nil {
			h.handleError(w, r, pErr)
			return pErr
		}
		writeSuccessResponse(w, pageReq, http.StatusOK, paged)
		return nil
	})
}

func (h *PolicyAsCodeHandler) ResolveViolation(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), "policy.handler.resolve_violation", func(ctx context.Context) error {
		meta := middleware.ExtractIngressMetadata(r)
		tenantID, err := h.resolveQueryTenant(w, r, meta)
		if err != nil {
			return err
		}
		policyID, violationID, err := extractPolicyViolationResolveIDs(r.URL.Path)
		if err != nil {
			h.writeErrorResponse(w, r, http.StatusBadRequest, constants.ErrCodeValidationFailed, err.Error())
			return err
		}
		var req ResolveViolationRequest
		if status, code, err := middleware.DecodeStrictJSON(r, &req); err != nil {
			middleware.WriteProblem(w, r, status, code, err.Error())
			return err
		}
		if err := h.service.ResolveViolation(ctx, tenantID, violationID, req.Version); err != nil {
			h.handleError(w, r, err)
			return err
		}
		writeSuccessResponse(w, r, http.StatusOK, ResolveViolationResponse{PolicyID: policyID, ViolationID: violationID, Status: "RESOLVED"})
		return nil
	})
}

func (h *PolicyAsCodeHandler) ExecuteAuditScan(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), "policy.handler.execute_audit_scan", func(ctx context.Context) error {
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
			h.handleError(w, r, err)
			return err
		}
		report, err := h.service.ExecuteAuditScan(ctx, input)
		if err != nil {
			h.handleError(w, r, err)
			return err
		}
		writeSuccessResponse(w, r, http.StatusOK, report)
		return nil
	})
}

type ReconcileExceptionsResponse struct {
	ReconciledCount int `json:"reconciledCount"`
}

func (h *PolicyAsCodeHandler) ReconcileExceptions(w http.ResponseWriter, r *http.Request) {
	_ = instrument.Span(r.Context(), "policy.handler.reconcile_exceptions", func(ctx context.Context) error {
		meta := middleware.ExtractIngressMetadata(r)
		tenantID, err := h.resolveQueryTenant(w, r, meta)
		if err != nil {
			return err
		}
		count, err := h.service.ReconcileExpiredExceptions(ctx, tenantID)
		if err != nil {
			h.handleError(w, r, err)
			return err
		}
		writeSuccessResponse(w, r, http.StatusOK, ReconcileExceptionsResponse{ReconciledCount: count})
		return nil
	})
}

func (h *PolicyAsCodeHandler) resolveQueryTenant(w http.ResponseWriter, r *http.Request, meta utils.IngressMetadata) (string, error) {
	tenantID := r.URL.Query().Get("tenantId")
	if tenantID == "" {
		tenantID = meta.TenantID
	}
	if tenantID == "" {
		tenantID, _ = middleware.PrincipalTenant(r)
	}
	if tenantID == "" {
		err := appErrors.NewValidationError("tenantId is required")
		h.handleError(w, r, err)
		return "", err
	}
	if err := middleware.VerifyPrincipalMatch(r, tenantID); err != nil {
		h.handleError(w, r, err)
		return "", err
	}
	return tenantID, nil
}

func (h *PolicyAsCodeHandler) handleError(w http.ResponseWriter, r *http.Request, err error) {
	middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
}

func writeSuccessResponse[T any](w http.ResponseWriter, r *http.Request, status int, data T) {
	middleware.WriteSuccessEnvelope(w, r, status, data)
}

func (h *PolicyAsCodeHandler) writeErrorResponse(w http.ResponseWriter, r *http.Request, status int, code, msg string) {
	middleware.WriteProblem(w, r, status, code, msg)
}

func extractPolicyID(urlPath string) (string, error) {
	trimmed := strings.Trim(urlPath, "/")
	parts := strings.Split(trimmed, "/")
	if len(parts) < 4 {
		return "", appErrors.NewValidationError("missing policy id in path")
	}
	id := parts[len(parts)-1]
	if id == "" {
		return "", appErrors.NewValidationError("invalid policy id in path")
	}
	return id, nil
}

func extractPolicySubID(urlPath string, expectedSub string) (string, error) {
	trimmed := strings.Trim(urlPath, "/")
	parts := strings.Split(trimmed, "/")
	if len(parts) < 5 {
		return "", appErrors.NewValidationError("missing policy id in path")
	}
	if parts[len(parts)-1] != expectedSub {
		return "", appErrors.NewValidationError("invalid sub-resource path")
	}
	id := parts[len(parts)-2]
	if id == "" {
		return "", appErrors.NewValidationError("invalid policy id in path")
	}
	return id, nil
}

func extractPolicyViolationResolveIDs(urlPath string) (string, string, error) {
	trimmed := strings.Trim(urlPath, "/")
	parts := strings.Split(trimmed, "/")
	if len(parts) < 7 {
		return "", "", appErrors.NewValidationError("invalid violation resolve path")
	}
	if parts[len(parts)-1] != "resolve" || parts[len(parts)-3] != "violations" {
		return "", "", appErrors.NewValidationError("invalid violation resolve path")
	}
	policyID := parts[len(parts)-4]
	violationID := parts[len(parts)-2]
	if policyID == "" || violationID == "" {
		return "", "", appErrors.NewValidationError("missing policy or violation id in path")
	}
	return policyID, violationID, nil
}
