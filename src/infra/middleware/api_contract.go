/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SHARED HTTP API CONTRACT V2 ENFORCEMENT (AP-01..AP-88)

 1. Role (Layer 1, G-05):
    - Provides shared RFC 9457 Problem Details error writer (with cataloged type/title/retryable
      and multi-field pointer sorting), AP-30 non-null success envelope writer + Cache-Control,
      AP-06/AP-86 strict closed-schema JSON decoder (depth, array length, MaxBytes, trailing tokens),
      AP-02/AP-20 full verified principal header guard, and AP-31 MethodNotAllowed writer.
 2. Invariants:
    - Zero src/app/ or src/features/ imports; <= 30 lines per function; zero inline comments.
*/
package middleware

import (
	"bytes"
	"encoding/json"
	stdErrors "errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strconv"
	"strings"
	"sync/atomic"

	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/shared/constants"
	sharedErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel"
	"internal-developer-platform/src/shared/types"
	"internal-developer-platform/src/shared/utils"
)

var activeAPIConfig atomic.Pointer[config.APIConfig]

func init() {
	cfg := defaultAPIConfig()
	activeAPIConfig.Store(&cfg)
}

func defaultAPIConfig() config.APIConfig {
	var root config.AppConfig
	root.API.ProblemBaseURI = sharedErrors.DefaultProblemBaseURI
	root.API.Idempotency = config.APIIdempotencyConfig{RetentionSeconds: 86400, LeaseSeconds: 30, RetryAfterSeconds: 1, KeyMaxLength: 128}
	root.API.RequestID = config.APIRequestIDConfig{Format: "^[A-Za-z0-9_.:-]{1,128}$"}
	root.API.Timestamp = config.APITimestampConfig{Precision: "millisecond"}
	root.API.Limits = config.APILimitsConfig{MaxBodyBytes: 1048576, MaxHeaderBytes: 65536, MaxJSONDepth: 32, MaxArrayItems: 1000}
	root.API.RateLimit = config.APIRateLimitConfig{PreAuthRPS: 200, PreAuthBurst: 400, PrincipalRPS: 100, PrincipalBurst: 200, AgentRPS: 60, AgentBurst: 120, RetryAfterSeconds: 1}
	root.API.Page = config.APIPageConfig{DefaultLimit: 50, MaxLimit: 200, CursorSecret: "idp-dev-cursor-hmac-secret-override-in-prod"}
	root.API.Batch = config.APIBatchConfig{MaxItems: 100}
	root.API.CORS = config.APICORSConfig{AllowedOrigins: []string{"https://idp.internal"}}
	root.API.Errors = config.APIErrorsConfig{MaxItems: 50}
	root.API.TX = config.APITXConfig{RetryBudget: 3}
	root.API.Plan = config.APIPlanConfig{TTLSeconds: 900}
	return root.API
}

func ConfigureAPIContract(cfg config.APIConfig) {
	activeAPIConfig.Store(&cfg)
}

func CurrentAPIConfig() config.APIConfig {
	if ptr := activeAPIConfig.Load(); ptr != nil {
		return *ptr
	}
	return defaultAPIConfig()
}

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
	if meta.CorrelationID != "" {
		w.Header().Set(constants.HeaderXCorrelationID, meta.CorrelationID)
	}
}

type emptyObject struct{}

func nonNullData(data any) any {
	if data == nil {
		return emptyObject{}
	}
	rv := reflect.ValueOf(data)
	if rv.Kind() == reflect.Slice && rv.IsNil() {
		return []emptyObject{}
	}
	if rv.Kind() == reflect.Map && rv.IsNil() {
		return emptyObject{}
	}
	return data
}

func WriteSuccessEnvelope(w http.ResponseWriter, r *http.Request, status int, data any) {
	meta := ExtractIngressMetadata(r)
	setContractHeaders(w, meta)
	if w.Header().Get("Cache-Control") == "" {
		w.Header().Set("Cache-Control", "no-store")
	}
	if (status == http.StatusCreated || status == http.StatusAccepted) && r != nil && w.Header().Get("Location") == "" {
		w.Header().Set("Location", r.URL.Path)
	}
	w.Header().Set(constants.HeaderContentType, constants.ContentTypeJSON)
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(types.ApiResponse{
		Success:    true,
		StatusCode: status,
		Data:       nonNullData(data),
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
	appErr := &sharedErrors.ApplicationError{StatusCode: status, CanonicalCode: code, Message: detail}
	WriteApplicationProblem(w, r, appErr)
}

func WriteApplicationProblem(w http.ResponseWriter, r *http.Request, appErr *sharedErrors.ApplicationError) {
	cfg := CurrentAPIConfig()
	meta := ExtractIngressMetadata(r)
	setContractHeaders(w, meta)
	w.Header().Set(constants.HeaderContentType, "application/problem+json")
	w.Header().Set("Cache-Control", "no-store")
	instance := ""
	if r != nil {
		instance = r.URL.Path
	}
	prob := appErr.ToProblemDetailsWithConfig(cfg.ProblemBaseURI, cfg.Errors.MaxItems, instance, meta.TraceID, meta.RequestID)
	applyRetryAfterHeader(w, prob.Status, prob.Code, cfg)
	w.WriteHeader(prob.Status)
	_ = json.NewEncoder(w).Encode(prob)
}

func applyRetryAfterHeader(w http.ResponseWriter, status int, code string, cfg config.APIConfig) {
	if w.Header().Get(constants.HeaderRetryAfter) != "" {
		return
	}
	switch {
	case code == constants.ErrCodeIdempotencyInProgress:
		w.Header().Set(constants.HeaderRetryAfter, strconv.Itoa(cfg.Idempotency.RetryAfterSeconds))
	case status == http.StatusTooManyRequests || status == http.StatusServiceUnavailable:
		w.Header().Set(constants.HeaderRetryAfter, strconv.Itoa(cfg.RateLimit.RetryAfterSeconds))
	}
}

func WriteMethodNotAllowed(w http.ResponseWriter, r *http.Request, allowed ...string) {
	if len(allowed) > 0 {
		w.Header().Set("Allow", strings.Join(allowed, ", "))
	}
	WriteProblem(w, r, http.StatusMethodNotAllowed, constants.ErrCodeMethodNotAllowed, "method not allowed on this resource")
}

func WriteDomainError(w http.ResponseWriter, r *http.Request, err error, fallbackStatus int) {
	if appErr, ok := sharedErrors.AsApplicationError(err); ok {
		WriteApplicationProblem(w, r, appErr)
		return
	}
	var portErr *kernel.PortError
	if stdErrors.As(err, &portErr) {
		WriteApplicationProblem(w, r, mapPortErrorToApplicationError(portErr))
		return
	}
	code := constants.ErrCodeRuleViolated
	msg := err.Error()
	if fallbackStatus >= http.StatusInternalServerError {
		code = constants.ErrCodeInternalError
		msg = "internal server error"
	} else if fallbackStatus == http.StatusBadRequest {
		code = constants.ErrCodeValidationFailed
	} else if fallbackStatus == http.StatusNotFound {
		code = constants.ErrCodeNotFound
	}
	WriteProblem(w, r, fallbackStatus, code, msg)
}

func mapPortErrorToApplicationError(portErr *kernel.PortError) *sharedErrors.ApplicationError {
	switch portErr.Kind {
	case kernel.PortErrorUnavailable:
		return sharedErrors.NewDownstreamUnavailableError("downstream dependency unavailable")
	case kernel.PortErrorRejected:
		return sharedErrors.NewRuleViolationError("PORT_REJECTED", portErr.Message)
	case kernel.PortErrorNotFound:
		return sharedErrors.NewNotFoundError("requested resource was not found")
	case kernel.PortErrorConflict:
		return sharedErrors.NewConflictError(portErr.Message)
	default:
		return sharedErrors.NewInternalError("internal server error")
	}
}

func DecodeStrictJSON(r *http.Request, dst any) (int, string, error) {
	cfg := CurrentAPIConfig()
	ct := strings.TrimSpace(strings.Split(r.Header.Get(constants.HeaderContentType), ";")[0])
	if ct != "" && ct != "application/json" && (r.Method != http.MethodPatch || ct != "application/merge-patch+json") {
		return http.StatusUnsupportedMediaType, constants.ErrCodeUnsupportedMediaType, fmt.Errorf("unsupported content type: %s", ct)
	}
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		var maxErr *http.MaxBytesError
		if stdErrors.As(err, &maxErr) {
			return http.StatusRequestEntityTooLarge, constants.ErrCodePayloadTooLarge, fmt.Errorf("request body exceeds limit")
		}
		return http.StatusBadRequest, constants.ErrCodeValidationFailed, err
	}
	if int64(len(raw)) > cfg.Limits.MaxBodyBytes {
		return http.StatusRequestEntityTooLarge, constants.ErrCodePayloadTooLarge, fmt.Errorf("request body exceeds limit")
	}
	if err := validateJSONBounds(raw, cfg.Limits.MaxJSONDepth, cfg.Limits.MaxArrayItems); err != nil {
		return http.StatusBadRequest, constants.ErrCodeValidationFailed, err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return http.StatusBadRequest, constants.ErrCodeValidationFailed, err
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return http.StatusBadRequest, constants.ErrCodeValidationFailed, fmt.Errorf("unexpected trailing JSON payload")
	}
	return 0, "", nil
}

func validateJSONBounds(raw []byte, maxDepth, maxItems int) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	var stack []int
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if delim, ok := tok.(json.Delim); ok {
			if delim == '{' || delim == '[' {
				stack = append(stack, 0)
				if len(stack) > maxDepth {
					return fmt.Errorf("json nesting depth exceeds limit %d", maxDepth)
				}
			} else if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
			continue
		}
		if len(stack) > 0 {
			stack[len(stack)-1]++
			if stack[len(stack)-1] > maxItems {
				return fmt.Errorf("json collection items exceed limit %d", maxItems)
			}
		}
	}
}

func VerifyPrincipalMatch(r *http.Request, bodyTenant string) error {
	sub := GetSubjectFromContext(r.Context())
	if sub == nil {
		return nil
	}
	if hdrTenant := strings.TrimSpace(r.Header.Get(constants.HeaderXTenantID)); hdrTenant != "" && sub.TenantID != "" && hdrTenant != sub.TenantID {
		return sharedErrors.NewTenantMismatchError("x-tenant-id does not match verified credential")
	}
	if bodyTenant != "" && sub.TenantID != "" && bodyTenant != sub.TenantID {
		return sharedErrors.NewTenantMismatchError("tenant does not match verified credential")
	}
	if hdrUser := strings.TrimSpace(r.Header.Get(constants.HeaderXUserID)); hdrUser != "" && sub.ID != "" && hdrUser != sub.ID {
		return sharedErrors.NewTenantMismatchError("x-user-id does not match verified credential")
	}
	if hdrActor := strings.TrimSpace(r.Header.Get(constants.HeaderXAuditActorID)); hdrActor != "" && sub.ID != "" && hdrActor != sub.ID {
		return sharedErrors.NewTenantMismatchError("x-audit-actor-id does not match verified credential")
	}
	if hdrClient := strings.TrimSpace(r.Header.Get(constants.HeaderXClientID)); hdrClient != "" && sub.ID != "" && !strings.EqualFold(hdrClient, sub.ID) && sub.ClientType == "service" {
		return sharedErrors.NewTenantMismatchError("x-client-id does not match verified credential")
	}
	return nil
}
