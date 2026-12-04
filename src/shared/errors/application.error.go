package errors

import (
	stdErrors "errors"
	"strings"
)

type ProblemFieldError struct {
	Pointer string `json:"pointer,omitempty"`
	Detail  string `json:"detail"`
	Rule    string `json:"rule,omitempty"`
}

type ProblemDetails struct {
	Type      string              `json:"type"`
	Title     string              `json:"title"`
	Status    int                 `json:"status"`
	Detail    string              `json:"detail"`
	Instance  string              `json:"instance,omitempty"`
	Code      string              `json:"code"`
	Retryable bool                `json:"retryable"`
	TraceID   string              `json:"traceId"`
	RequestID string              `json:"requestId,omitempty"`
	Errors    []ProblemFieldError `json:"errors,omitempty"`
}

type ApplicationError struct {
	StatusCode    int
	CanonicalCode string
	Message       string
	Retryable     bool
	RuleID        string
}

func (e *ApplicationError) Error() string {
	return e.Message
}

func (e *ApplicationError) ToProblemDetails(instance, traceID, requestID string) ProblemDetails {
	code := e.CanonicalCode
	if code == "" {
		code = "INTERNAL_ERROR"
	}
	var fieldErrs []ProblemFieldError
	if e.RuleID != "" {
		fieldErrs = []ProblemFieldError{{Detail: e.Message, Rule: e.RuleID}}
	}
	return ProblemDetails{
		Type:      "https://errors.platform.internal/problems/" + strings.ToLower(strings.ReplaceAll(code, "_", "-")),
		Title:     statusTitle(e.StatusCode),
		Status:    e.StatusCode,
		Detail:    e.Message,
		Instance:  instance,
		Code:      code,
		Retryable: e.Retryable,
		TraceID:   traceID,
		RequestID: requestID,
		Errors:    fieldErrs,
	}
}

func statusTitle(code int) string {
	switch code {
	case 400:
		return "Bad Request"
	case 401:
		return "Unauthorized"
	case 403:
		return "Forbidden"
	case 404:
		return "Not Found"
	case 405:
		return "Method Not Allowed"
	case 409:
		return "Conflict"
	case 412:
		return "Precondition Failed"
	case 415:
		return "Unsupported Media Type"
	case 422:
		return "Unprocessable Entity"
	case 428:
		return "Precondition Required"
	case 429:
		return "Too Many Requests"
	case 502:
		return "Bad Gateway"
	case 503:
		return "Service Unavailable"
	case 504:
		return "Gateway Timeout"
	default:
		return "Internal Server Error"
	}
}

func AsApplicationError(err error) (*ApplicationError, bool) {
	var appErr *ApplicationError
	if stdErrors.As(err, &appErr) {
		return appErr, true
	}
	return nil, false
}

func NewRuleViolationError(ruleID, message string) *ApplicationError {
	return &ApplicationError{
		StatusCode:    422,
		CanonicalCode: "RULE_VIOLATED",
		Message:       message,
		Retryable:     false,
		RuleID:        ruleID,
	}
}

func NewPreconditionRequiredError(message string) *ApplicationError {
	return &ApplicationError{
		StatusCode:    428,
		CanonicalCode: "PRECONDITION_REQUIRED",
		Message:       message,
		Retryable:     false,
	}
}

func NewPreconditionFailedError(message string) *ApplicationError {
	return &ApplicationError{
		StatusCode:    412,
		CanonicalCode: "PRECONDITION_FAILED",
		Message:       message,
		Retryable:     false,
	}
}

func NewValidationError(message string) *ApplicationError {
	return &ApplicationError{
		StatusCode:    400,
		CanonicalCode: "VALIDATION_FAILED",
		Message:       message,
		Retryable:     false,
	}
}

func NewNotFoundError(message string) *ApplicationError {
	return &ApplicationError{
		StatusCode:    404,
		CanonicalCode: "RESOURCE_NOT_FOUND",
		Message:       message,
		Retryable:     false,
	}
}

func NewConflictError(message string) *ApplicationError {
	return &ApplicationError{
		StatusCode:    409,
		CanonicalCode: "CONFLICT",
		Message:       message,
		Retryable:     false,
	}
}

func NewUnauthorizedError(message string) *ApplicationError {
	return &ApplicationError{
		StatusCode:    401,
		CanonicalCode: "UNAUTHORIZED",
		Message:       message,
		Retryable:     false,
	}
}

func NewForbiddenError(message string) *ApplicationError {
	return &ApplicationError{
		StatusCode:    403,
		CanonicalCode: "FORBIDDEN",
		Message:       message,
		Retryable:     false,
	}
}

func NewDownstreamUnavailableError(message string) *ApplicationError {
	return &ApplicationError{
		StatusCode:    503,
		CanonicalCode: "DOWNSTREAM_UNAVAILABLE",
		Message:       message,
		Retryable:     true,
	}
}

func NewDownstreamRateLimitedError(message string) *ApplicationError {
	return &ApplicationError{
		StatusCode:    429,
		CanonicalCode: "DOWNSTREAM_RATE_LIMITED",
		Message:       message,
		Retryable:     true,
	}
}

func NewDeadlineExceededError(message string) *ApplicationError {
	return &ApplicationError{
		StatusCode:    504,
		CanonicalCode: "DEADLINE_EXCEEDED",
		Message:       message,
		Retryable:     false,
	}
}

func NewInternalError(message string, cause ...error) *ApplicationError {
	errMsg := message
	if len(cause) > 0 && cause[0] != nil {
		errMsg = message + ": " + cause[0].Error()
	}
	return &ApplicationError{
		StatusCode:    500,
		CanonicalCode: "INTERNAL_ERROR",
		Message:       errMsg,
		Retryable:     false,
	}
}

func IsConflictError(err error) bool {
	var appErr *ApplicationError
	if stdErrors.As(err, &appErr) {
		return appErr.StatusCode == 409
	}
	return false
}

func IsNotFoundError(err error) bool {
	var appErr *ApplicationError
	if stdErrors.As(err, &appErr) {
		return appErr.StatusCode == 404
	}
	return false
}

func IsUnauthorizedError(err error) bool {
	var appErr *ApplicationError
	if stdErrors.As(err, &appErr) {
		return appErr.StatusCode == 401
	}
	return false
}

func IsForbiddenError(err error) bool {
	var appErr *ApplicationError
	if stdErrors.As(err, &appErr) {
		return appErr.StatusCode == 403
	}
	return false
}
