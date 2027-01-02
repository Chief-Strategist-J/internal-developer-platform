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
	"compress/gzip"
	"context"
	"encoding/json"
	stdErrors "errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"

	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/shared/constants"
	sharedErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel"
	"internal-developer-platform/src/shared/types"
	"internal-developer-platform/src/shared/utils"
)

var activeAPIConfig atomic.Pointer[config.APIConfig]

func init() {
	cfg := config.DefaultAPIConfig()
	activeAPIConfig.Store(&cfg)
}

func ConfigureAPIContract(cfg config.APIConfig) {
	activeAPIConfig.Store(&cfg)
}

func CurrentAPIConfig() config.APIConfig {
	if ptr := activeAPIConfig.Load(); ptr != nil {
		return *ptr
	}
	return config.DefaultAPIConfig()
}

func setContractHeaders(w http.ResponseWriter, meta utils.IngressMetadata) {
	if meta.TraceID != "" {
		w.Header().Set(constants.HeaderXTraceID, meta.TraceID)
	}
	if meta.Traceparent != "" && w.Header().Get(constants.HeaderTraceparent) == "" {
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
	if w.Header().Get(constants.HeaderCacheControl) == "" {
		w.Header().Set(constants.HeaderCacheControl, constants.CacheControlNoStore)
	}
	if (status == http.StatusCreated || status == http.StatusAccepted) && r != nil && w.Header().Get(constants.HeaderLocation) == "" {
		w.Header().Set(constants.HeaderLocation, r.URL.Path)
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
		w.Header().Set(constants.HeaderETag, fmt.Sprintf(`"%d"`, version))
	}
	WriteSuccessEnvelope(w, r, status, data)
}

func WriteProblem(w http.ResponseWriter, r *http.Request, status int, code, detail string) {
	appErr := &sharedErrors.ApplicationError{StatusCode: status, CanonicalCode: code, Message: detail}
	WriteApplicationProblem(w, r, appErr)
}

func WriteApplicationProblem(w http.ResponseWriter, r *http.Request, appErr *sharedErrors.ApplicationError) {
	cfg := CurrentAPIConfig()
	appErr = withInvalidField(r, appErr)
	meta := ExtractIngressMetadata(r)
	setContractHeaders(w, meta)
	w.Header().Set(constants.HeaderContentType, "application/problem+json")
	w.Header().Set("Cache-Control", "no-store")
	instance := ""
	if r != nil {
		instance = r.URL.Path
	}
	prob := appErr.ToProblemDetailsWithConfig(cfg.ProblemBaseURI, cfg.Errors.MaxItems, instance, meta.TraceID, meta.RequestID)
	prob.CorrelationID = meta.CorrelationID
	applyRetryAfterHeader(w, prob.Status, prob.Code, cfg)
	w.WriteHeader(prob.Status)
	_ = json.NewEncoder(w).Encode(prob)
}

const invalidFieldKey = "decode:invalid-field"

func noteInvalidField(r *http.Request, raw []byte, err error) {
	var path []string
	var detail string
	var typeErr *json.UnmarshalTypeError
	if stdErrors.As(err, &typeErr) && typeErr.Field != "" {
		path, detail = strings.Split(typeErr.Field, "."), "has the wrong type"
	} else if quoted, ok := strings.CutPrefix(err.Error(), "json: unknown field "); ok {
		name, _ := strconv.Unquote(quoted)
		path, detail = []string{name}, "is not a known field"
	}
	var body any
	if len(path) == 0 || json.Unmarshal(raw, &body) != nil {
		return
	}
	if found := jsonPointers(body, "#", nil, path); len(found) == 1 {
		r.Header[invalidFieldKey] = []string{found[0], detail}
	}
}

func jsonPointers(node any, pointer string, keys, want []string) []string {
	var found []string
	switch value := node.(type) {
	case map[string]any:
		for key, child := range value {
			next := append(slices.Clone(keys), key)
			at := pointer + "/" + strings.NewReplacer("~", "~0", "/", "~1").Replace(key)
			if len(next) >= len(want) && slices.EqualFunc(next[len(next)-len(want):], want, strings.EqualFold) {
				found = append(found, at)
			}
			found = append(found, jsonPointers(child, at, next, want)...)
		}
	case []any:
		for i, child := range value {
			found = append(found, jsonPointers(child, pointer+"/"+strconv.Itoa(i), keys, want)...)
		}
	}
	return found
}

func withInvalidField(r *http.Request, appErr *sharedErrors.ApplicationError) *sharedErrors.ApplicationError {
	if r == nil || len(appErr.Fields) > 0 || appErr.CanonicalCode != constants.ErrCodeValidationFailed {
		return appErr
	}
	field := r.Header[invalidFieldKey]
	if len(field) != 2 {
		return appErr
	}
	named := *appErr
	named.Fields = []sharedErrors.ProblemFieldError{{Pointer: field[0], Detail: field[1]}}
	return &named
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
	WriteProblem(w, r, http.StatusMethodNotAllowed, constants.ErrCodeMethodNotAllowed, "This HTTP method is not supported on this resource. Use one of the methods listed in the Allow response header.")
}

const (
	msgPortRejected = "A dependency rejected the request. Change the input to satisfy the rule named in errors[].rule and resend."
	msgPortInvalid  = "A dependency considered the request invalid. Review the request fields against the OpenAPI schema and resend."
	msgPortConflict = "The request conflicts with the current state of the resource. Re-read the resource, re-apply your change and resend."
	msgPortNotFound = "The requested resource was not found for this tenant. Check the identifier and resend."
	msgPortUnknown  = "The operation outcome could not be confirmed; poll the operation status before retrying."
	msgDownstream   = "A required dependency is temporarily unavailable. Wait for the Retry-After interval, then resend the same request unchanged."
	msgOverloaded   = "The service is temporarily overloaded. Back off, wait for the Retry-After interval, then resend the same request unchanged."
	msgDeadline     = "The request deadline passed before the operation finished. Resend the same request unchanged with the same Idempotency-Key."
	msgInternal     = "An unexpected error occurred. Retry later; if it persists, report the traceId to support."
)

func MapErrorToApplicationError(err error) *sharedErrors.ApplicationError {
	if stdErrors.Is(err, context.DeadlineExceeded) {
		return sharedErrors.NewDeadlineExceededError(msgDeadline)
	}
	if appErr, ok := sharedErrors.AsApplicationError(err); ok {
		return appErr
	}
	var portErr *kernel.PortError
	if stdErrors.As(err, &portErr) {
		return mapPortErrorToApplicationError(portErr)
	}
	return sharedErrors.NewInternalError(msgInternal)
}

func WriteError(w http.ResponseWriter, r *http.Request, err error) {
	appErr := MapErrorToApplicationError(err)
	if appErr.StatusCode >= http.StatusInternalServerError {
		logUnmappedCause(r, err)
	}
	WriteApplicationProblem(w, r, appErr)
}

func logUnmappedCause(r *http.Request, err error) {
	if err != nil {
		observability.GetLogger().Error(r.Context(), "request failed", observability.String("error", err.Error()))
	}
}

func WriteDomainError(w http.ResponseWriter, r *http.Request, err error, fallbackStatus int) {
	if _, isApp := sharedErrors.AsApplicationError(err); isApp || stdErrors.Is(err, context.DeadlineExceeded) || isPortError(err) {
		WriteError(w, r, err)
		return
	}
	logUnmappedCause(r, err)
	code := constants.ErrCodeRuleViolated
	msg := http.StatusText(fallbackStatus)
	if fallbackStatus >= http.StatusInternalServerError {
		code = constants.ErrCodeInternalError
		msg = msgInternal
	} else if fallbackStatus == http.StatusBadRequest {
		code = constants.ErrCodeValidationFailed
	} else if fallbackStatus == http.StatusNotFound {
		code = constants.ErrCodeNotFound
	}
	WriteProblem(w, r, fallbackStatus, code, msg)
}

func isPortError(err error) bool {
	var portErr *kernel.PortError
	return stdErrors.As(err, &portErr)
}

func mapPortErrorToApplicationError(portErr *kernel.PortError) *sharedErrors.ApplicationError {
	switch portErr.Kind {
	case kernel.PortErrorUnavailable, kernel.PortErrorCredential, kernel.PortErrorThrottled:
		return sharedErrors.NewDownstreamUnavailableError(msgDownstream)
	case kernel.PortErrorUnknown:
		return &sharedErrors.ApplicationError{StatusCode: http.StatusAccepted, CanonicalCode: "PENDING_CONFIRMATION", Message: msgPortUnknown, Retryable: true}
	case kernel.PortErrorRejected:
		return sharedErrors.NewRuleViolationError("PORT_REJECTED", msgPortRejected)
	case kernel.PortErrorInvalid:
		return sharedErrors.NewInternalError(msgInternal)
	case kernel.PortErrorNotFound:
		return sharedErrors.NewNotFoundError(msgPortNotFound)
	case kernel.PortErrorConflict:
		if portErr.Reason == constants.ErrCodeDuplicateResource {
			return sharedErrors.NewDuplicateResourceError(msgPortConflict, "")
		}
		return sharedErrors.NewConflictError(msgPortConflict)
	default:
		return sharedErrors.NewInternalError(msgInternal)
	}
}

func DecodeStrictJSON(r *http.Request, dst any) (int, string, error) {
	cfg := CurrentAPIConfig()
	ct := strings.TrimSpace(strings.Split(r.Header.Get(constants.HeaderContentType), ";")[0])
	if ct != "" && ct != "application/json" && (r.Method != http.MethodPatch || ct != "application/merge-patch+json") {
		return http.StatusUnsupportedMediaType, constants.ErrCodeUnsupportedMediaType, fmt.Errorf("unsupported content type: %s", ct)
	}
	raw, status, code, err := readBoundedRequestBody(r, cfg.Limits.MaxBodyBytes)
	if err != nil {
		return status, code, err
	}
	if err := validateJSONBounds(raw, cfg.Limits.MaxJSONDepth, cfg.Limits.MaxArrayItems); err != nil {
		return http.StatusBadRequest, constants.ErrCodeValidationFailed, err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		noteInvalidField(r, raw, err)
		return http.StatusBadRequest, constants.ErrCodeValidationFailed, err
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return http.StatusBadRequest, constants.ErrCodeValidationFailed, fmt.Errorf("unexpected trailing JSON payload")
	}
	return 0, "", nil
}

func readBoundedRequestBody(r *http.Request, maxBytes int64) ([]byte, int, string, error) {
	reader := io.Reader(r.Body)
	enc := strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Encoding")))
	switch enc {
	case "", "identity":
	case "gzip":
		gz, err := gzip.NewReader(io.LimitReader(r.Body, maxBytes+1))
		if err != nil {
			return nil, http.StatusBadRequest, constants.ErrCodeValidationFailed, err
		}
		defer func() { _ = gz.Close() }()
		reader = gz
	default:
		return nil, http.StatusUnsupportedMediaType, constants.ErrCodeUnsupportedMediaType, fmt.Errorf("unsupported content encoding: %s", enc)
	}
	raw, err := io.ReadAll(io.LimitReader(reader, maxBytes+1))
	if err != nil {
		var maxErr *http.MaxBytesError
		if stdErrors.As(err, &maxErr) {
			return nil, http.StatusRequestEntityTooLarge, constants.ErrCodePayloadTooLarge, fmt.Errorf("request body exceeds limit")
		}
		return nil, http.StatusBadRequest, constants.ErrCodeValidationFailed, err
	}
	if int64(len(raw)) > maxBytes {
		return nil, http.StatusRequestEntityTooLarge, constants.ErrCodePayloadTooLarge, fmt.Errorf("request body exceeds limit")
	}
	return raw, 0, "", nil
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
		stack, err = advanceJSONBoundsStack(stack, tok, maxDepth, maxItems)
		if err != nil {
			return err
		}
	}
}

func advanceJSONBoundsStack(stack []int, tok any, maxDepth, maxItems int) ([]int, error) {
	if delim, ok := tok.(json.Delim); ok {
		if delim == '{' || delim == '[' {
			stack = append(stack, 0)
			if len(stack) > maxDepth {
				return nil, fmt.Errorf("json nesting depth exceeds limit %d", maxDepth)
			}
			return stack, nil
		}
		if len(stack) > 0 {
			stack = stack[:len(stack)-1]
		}
		return stack, nil
	}
	if len(stack) > 0 {
		stack[len(stack)-1]++
		if stack[len(stack)-1] > maxItems {
			return nil, fmt.Errorf("json collection items exceed limit %d", maxItems)
		}
	}
	return stack, nil
}

func VerifyPrincipalMatch(r *http.Request, bodyTenant string) error {
	sub := GetSubjectFromContext(r.Context())
	if sub == nil {
		return sharedErrors.NewUnauthorizedError(msgAuthenticationFailed)
	}
	if hdrTenant := strings.TrimSpace(r.Header.Get(constants.HeaderXTenantID)); hdrTenant != "" && sub.TenantID != "" && hdrTenant != sub.TenantID {
		return sharedErrors.NewTenantMismatchError("X-Tenant-Id names a different tenant than the verified credential. The tenant is always taken from the credential: remove the header or send your own tenant id.")
	}
	if bodyTenant != "" && sub.TenantID != "" && bodyTenant != sub.TenantID {
		return sharedErrors.NewTenantMismatchError("The tenant in the request body differs from the verified credential. Omit the tenant field or use your own tenant id.")
	}
	if hdrUser := strings.TrimSpace(r.Header.Get(constants.HeaderXUserID)); hdrUser != "" && sub.ID != "" && hdrUser != sub.ID {
		return sharedErrors.NewTenantMismatchError("X-User-Id differs from the verified credential. The user is always taken from the credential: remove the header.")
	}
	if hdrActor := strings.TrimSpace(r.Header.Get(constants.HeaderXAuditActorID)); hdrActor != "" && sub.ID != "" && hdrActor != sub.ID {
		return sharedErrors.NewTenantMismatchError("X-Audit-Actor-Id differs from the verified credential. The actor is always taken from the credential: remove the header.")
	}
	if hdrClient := strings.TrimSpace(r.Header.Get(constants.HeaderXClientID)); hdrClient != "" && sub.ID != "" && !strings.EqualFold(hdrClient, sub.ID) {
		return sharedErrors.NewTenantMismatchError("X-Client-Id differs from the verified credential. The client is always taken from the credential: remove the header.")
	}
	return nil
}
