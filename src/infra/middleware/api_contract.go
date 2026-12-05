/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SHARED HTTP API CONTRACT V2 ENFORCEMENT (AP-01..AP-42)

 1. Role (Layer 1, G-05):
    - Provides shared RFC 9457 Problem Details error writer, AP-30 success envelope writer,
      closed-schema JSON decoder (DisallowUnknownFields + trailing token check + 415 Content-Type check),
      verified credential tenant-mismatch guard, and trace/correlation/ETag header propagation.
 2. Invariants:
    - Zero src/app/ or src/features/ imports; <= 30 lines per function; zero inline comments.
*/
package middleware

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"internal-developer-platform/src/shared/constants"
	sharedErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/types"
	"internal-developer-platform/src/shared/utils"
)

func setContractHeaders(w http.ResponseWriter, meta utils.IngressMetadata) {
	if meta.TraceID != "" {
		w.Header().Set("X-Trace-Id", meta.TraceID)
	}
	if meta.Traceparent != "" {
		w.Header().Set(constants.HeaderTraceparent, meta.Traceparent)
	}
	if meta.RequestID != "" {
		w.Header().Set(constants.HeaderXRequestID, meta.RequestID)
	}
	corr := meta.CorrelationID
	if corr == "" {
		corr = meta.RequestID
	}
	if corr != "" {
		w.Header().Set(constants.HeaderXCorrelationID, corr)
	}
}

func WriteSuccessEnvelope(w http.ResponseWriter, r *http.Request, status int, data any) {
	meta := ExtractIngressMetadata(r)
	setContractHeaders(w, meta)
	if (status == http.StatusCreated || status == http.StatusAccepted) && r != nil {
		w.Header().Set("Location", r.URL.Path)
	}
	w.Header().Set(constants.HeaderContentType, constants.ContentTypeJSON)
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(types.ApiResponse{
		Success:    true,
		StatusCode: status,
		Data:       data,
		Meta:       utils.BuildResponseMeta(meta),
	})
}

func WriteVersionedSuccessEnvelope(w http.ResponseWriter, r *http.Request, status int, data any, version int64) {
	if version > 0 {
		w.Header().Set("ETag", fmt.Sprintf(`"%d"`, version))
	}
	WriteSuccessEnvelope(w, r, status, data)
}

func WriteProblem(w http.ResponseWriter, r *http.Request, status int, code, detail string) {
	meta := ExtractIngressMetadata(r)
	setContractHeaders(w, meta)
	w.Header().Set(constants.HeaderContentType, "application/problem+json")
	w.Header().Set("Cache-Control", "no-store")
	instance := ""
	if r != nil {
		instance = r.URL.Path
	}
	appErr := &sharedErrors.ApplicationError{
		StatusCode:    status,
		CanonicalCode: code,
		Message:       detail,
		Retryable:     status == http.StatusTooManyRequests || status == http.StatusServiceUnavailable,
	}
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(appErr.ToProblemDetails(instance, meta.TraceID, meta.RequestID))
}

func WriteDomainError(w http.ResponseWriter, r *http.Request, err error, fallbackStatus int) {
	if appErr, ok := sharedErrors.AsApplicationError(err); ok {
		WriteProblem(w, r, appErr.StatusCode, appErr.CanonicalCode, appErr.Message)
		return
	}
	code := "RULE_VIOLATED"
	if fallbackStatus >= 500 {
		code = "INTERNAL_ERROR"
	} else if fallbackStatus == http.StatusBadRequest {
		code = "VALIDATION_FAILED"
	} else if fallbackStatus == http.StatusNotFound {
		code = "NOT_FOUND"
	}
	WriteProblem(w, r, fallbackStatus, code, err.Error())
}

func DecodeStrictJSON(r *http.Request, dst any) (int, string, error) {
	ct := strings.TrimSpace(strings.Split(r.Header.Get(constants.HeaderContentType), ";")[0])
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

func VerifyPrincipalMatch(r *http.Request, bodyTenant string) error {
	sub := GetSubjectFromContext(r.Context())
	if sub == nil {
		return nil
	}
	hdrTenant := strings.TrimSpace(r.Header.Get(constants.HeaderXTenantID))
	if hdrTenant != "" && sub.TenantID != "" && hdrTenant != sub.TenantID {
		return sharedErrors.NewForbiddenError("x-tenant-id does not match verified credential")
	}
	if bodyTenant != "" && sub.TenantID != "" && bodyTenant != sub.TenantID {
		return sharedErrors.NewForbiddenError("tenant does not match verified credential")
	}
	return nil
}
