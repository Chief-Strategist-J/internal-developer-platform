/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ENVIRONMENT MANAGEMENT REST HANDLER (V.3 role 02)

 1. Role:
    - Exposes HTTP endpoints for API-driven GCP project onboarding (CREATE_NEW / ATTACH_EXISTING)
      and tenant project listing.
 2. Invariants:
    - Zero business logic; zero inline comments below this header.
*/
package restv1

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"go.opentelemetry.io/otel/trace"

	"internal-developer-platform/src/features/environment-management/internal/contracts"
	"internal-developer-platform/src/features/environment-management/internal/service"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/errors"
)

type apiMeta struct {
	TraceID       string `json:"traceId"`
	RequestID     string `json:"requestId,omitempty"`
	CorrelationID string `json:"correlationId,omitempty"`
	Timestamp     string `json:"timestamp"`
	APIVersion    string `json:"apiVersion"`
}

type apiSuccessEnvelope struct {
	Success    bool    `json:"success"`
	StatusCode int     `json:"statusCode"`
	Data       any     `json:"data"`
	Meta       apiMeta `json:"meta"`
}

type problemFieldError struct {
	Pointer string `json:"pointer,omitempty"`
	Detail  string `json:"detail"`
	Rule    string `json:"rule,omitempty"`
}

type problemDetails struct {
	Type      string              `json:"type"`
	Title     string              `json:"title"`
	Status    int                 `json:"status"`
	Detail    string              `json:"detail"`
	Instance  string              `json:"instance,omitempty"`
	Code      string              `json:"code"`
	Retryable bool                `json:"retryable"`
	TraceID   string              `json:"traceId"`
	RequestID string              `json:"requestId,omitempty"`
	Errors    []problemFieldError `json:"errors,omitempty"`
}

type EnvironmentManagementHandler struct {
	svc *service.EnvironmentManagementService
}

func NewEnvironmentManagementHandler(svc *service.EnvironmentManagementService) *EnvironmentManagementHandler {
	return &EnvironmentManagementHandler{svc: svc}
}

func extractTraceAndReqIDs(r *http.Request) (string, string, string) {
	if r == nil {
		return "", "", ""
	}
	traceID := trace.SpanFromContext(r.Context()).SpanContext().TraceID().String()
	if traceID == "00000000000000000000000000000000" {
		traceID = ""
	}
	reqID := r.Header.Get(constants.HeaderXRequestID)
	corrID := r.Header.Get(constants.HeaderXCorrelationID)
	if corrID == "" {
		corrID = reqID
	}
	return traceID, reqID, corrID
}

func writeCommonTraceHeaders(w http.ResponseWriter, traceID, reqID, corrID string) {
	if traceID != "" {
		w.Header().Set("X-Trace-Id", traceID)
	}
	if reqID != "" {
		w.Header().Set(constants.HeaderXRequestID, reqID)
	}
	if corrID != "" {
		w.Header().Set(constants.HeaderXCorrelationID, corrID)
	}
}

func writeEnvelope(w http.ResponseWriter, r *http.Request, status int, data any) {
	traceID, reqID, corrID := extractTraceAndReqIDs(r)
	writeCommonTraceHeaders(w, traceID, reqID, corrID)
	if (status == http.StatusCreated || status == http.StatusAccepted) && r != nil {
		w.Header().Set("Location", r.URL.Path)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(apiSuccessEnvelope{
		Success:    true,
		StatusCode: status,
		Data:       data,
		Meta: apiMeta{
			TraceID:       traceID,
			RequestID:     reqID,
			CorrelationID: corrID,
			Timestamp:     time.Now().UTC().Format(time.RFC3339Nano),
			APIVersion:    "v1",
		},
	})
}

func writeVersionedEnvelope(w http.ResponseWriter, r *http.Request, status int, data any, version int) {
	if version > 0 {
		w.Header().Set("ETag", fmt.Sprintf(`"%d"`, version))
	}
	writeEnvelope(w, r, status, data)
}

func writeProblem(w http.ResponseWriter, r *http.Request, status int, code, detail string) {
	traceID, reqID, corrID := extractTraceAndReqIDs(r)
	writeCommonTraceHeaders(w, traceID, reqID, corrID)
	w.Header().Set("Content-Type", "application/problem+json")
	w.Header().Set("Cache-Control", "no-store")
	instance := ""
	if r != nil {
		instance = r.URL.Path
	}
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(problemDetails{
		Type:      "https://errors.platform.internal/problems/" + strings.ToLower(strings.ReplaceAll(code, "_", "-")),
		Title:     http.StatusText(status),
		Status:    status,
		Detail:    detail,
		Instance:  instance,
		Code:      code,
		Retryable: status == http.StatusTooManyRequests || status == http.StatusServiceUnavailable,
		TraceID:   traceID,
		RequestID: reqID,
	})
}

func mapStatusAndCode(err error, fallback int) (int, string) {
	switch {
	case errors.IsNotFoundError(err):
		return http.StatusNotFound, "NOT_FOUND"
	case errors.IsConflictError(err):
		return http.StatusConflict, "STATE_CONFLICT"
	case errors.IsUnauthorizedError(err):
		return http.StatusUnauthorized, "UNAUTHENTICATED"
	case errors.IsForbiddenError(err):
		return http.StatusForbidden, "FORBIDDEN"
	case strings.Contains(err.Error(), "unavailable") || strings.Contains(err.Error(), "rate limited"):
		return http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE"
	case fallback == http.StatusUnprocessableEntity:
		return http.StatusUnprocessableEntity, "RULE_VIOLATED"
	default:
		return fallback, "VALIDATION_FAILED"
	}
}

func writeDomainError(w http.ResponseWriter, r *http.Request, err error) {
	status, code := mapStatusAndCode(err, http.StatusBadRequest)
	writeProblem(w, r, status, code, err.Error())
}

func decodeStrictJSON(r *http.Request, dst any) (int, string, error) {
	ct := strings.TrimSpace(strings.Split(r.Header.Get("Content-Type"), ";")[0])
	if ct != "" && ct != "application/json" && (r.Method != http.MethodPatch || ct != "application/merge-patch+json") {
		return http.StatusUnsupportedMediaType, "UNSUPPORTED_MEDIA_TYPE", fmt.Errorf("unsupported content type: %s", ct)
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return http.StatusBadRequest, "VALIDATION_FAILED", err
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return http.StatusBadRequest, "VALIDATION_FAILED", fmt.Errorf("unexpected trailing JSON payload")
	}
	return 0, "", nil
}

func verifyPrincipalMatch(r *http.Request, bodyTenant string) error {
	sub := middleware.GetSubjectFromContext(r.Context())
	if sub == nil {
		return nil
	}
	hdrTenant := strings.TrimSpace(r.Header.Get(constants.HeaderXTenantID))
	if hdrTenant != "" && sub.TenantID != "" && hdrTenant != sub.TenantID {
		return errors.NewForbiddenError("X-Tenant-Id does not match verified credential")
	}
	if bodyTenant != "" && sub.TenantID != "" && bodyTenant != sub.TenantID {
		return errors.NewForbiddenError("body tenant_ref does not match verified credential")
	}
	return nil
}

func (h *EnvironmentManagementHandler) HandleInitializeProject(w http.ResponseWriter, r *http.Request) {
	var cmd contracts.InitializeProjectCommand
	if st, code, err := decodeStrictJSON(r, &cmd); err != nil {
		writeProblem(w, r, st, code, err.Error())
		return
	}
	if err := verifyPrincipalMatch(r, cmd.TenantID); err != nil {
		writeProblem(w, r, http.StatusForbidden, "TENANT_MISMATCH", err.Error())
		return
	}
	rec, err := h.svc.InitializeProject(r.Context(), cmd)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	writeEnvelope(w, r, http.StatusCreated, rec)
}

func (h *EnvironmentManagementHandler) HandleListProjects(w http.ResponseWriter, r *http.Request) {
	tenantID := strings.TrimSpace(r.URL.Query().Get("tenantId"))
	if err := verifyPrincipalMatch(r, tenantID); err != nil {
		writeProblem(w, r, http.StatusForbidden, "TENANT_MISMATCH", err.Error())
		return
	}
	items, err := h.svc.ListProjects(r.Context(), tenantID)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	writeEnvelope(w, r, http.StatusOK, map[string]any{"items": items})
}
