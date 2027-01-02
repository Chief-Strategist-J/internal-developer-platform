package errors

import (
	stdErrors "errors"
	"runtime"
	"sort"
	"strings"
)

const DefaultProblemBaseURI = "https://errors.platform.internal/problems"

type ProblemFieldError struct {
	Pointer string `json:"pointer,omitempty"`
	Detail  string `json:"detail"`
	Rule    string `json:"rule,omitempty"`
}

type ProblemDetails struct {
	Type          string              `json:"type"`
	Title         string              `json:"title"`
	Status        int                 `json:"status"`
	Detail        string              `json:"detail"`
	Instance      string              `json:"instance,omitempty"`
	Code          string              `json:"code"`
	Retryable     bool                `json:"retryable"`
	TraceID       string              `json:"traceId"`
	RequestID     string              `json:"requestId,omitempty"`
	Existing      map[string]any      `json:"existing,omitempty"`
	CorrelationID string              `json:"correlationId,omitempty"`
	Truncated     bool                `json:"truncated,omitempty"`
	Errors        []ProblemFieldError `json:"errors,omitempty"`
}

type ProblemSpec struct {
	Status    int
	Title     string
	Retryable bool
}

type ApplicationError struct {
	StatusCode    int
	CanonicalCode string
	Message       string
	Retryable     bool
	RuleID        string
	ExistingID    string
	Fields        []ProblemFieldError
	callers       []uintptr
}

const stackDepth = 16

func stacked(e *ApplicationError) *ApplicationError {
	pcs := make([]uintptr, stackDepth)
	e.callers = pcs[:runtime.Callers(3, pcs)]
	return e
}

func (e *ApplicationError) Callers() []uintptr { return e.callers }

func (e *ApplicationError) Error() string {
	return e.Message
}

var catalogSpecs = map[string]ProblemSpec{
	"VALIDATION_FAILED":                  {Status: 400, Title: "Request validation failed", Retryable: false},
	"IDEMPOTENCY_KEY_MISSING":            {Status: 400, Title: "Idempotency-Key header is required", Retryable: false},
	"CURSOR_INVALID":                     {Status: 400, Title: "Pagination cursor is invalid", Retryable: false},
	"API_VERSION_MISMATCH":               {Status: 400, Title: "Header X-Api-Version does not match route version", Retryable: false},
	"UNAUTHENTICATED":                    {Status: 401, Title: "Authentication credential missing or invalid", Retryable: false},
	"FORBIDDEN":                          {Status: 403, Title: "Operation not permitted for principal", Retryable: false},
	"TENANT_MISMATCH":                    {Status: 403, Title: "Request tenant or actor conflicts with verified credential", Retryable: false},
	"NOT_FOUND":                          {Status: 404, Title: "Requested resource was not found", Retryable: false},
	"METHOD_NOT_ALLOWED":                 {Status: 405, Title: "HTTP method not allowed on route", Retryable: false},
	"NOT_ACCEPTABLE":                     {Status: 406, Title: "Requested response media type not acceptable", Retryable: false},
	"IDEMPOTENCY_IN_PROGRESS":            {Status: 409, Title: "Idempotent request is already in progress", Retryable: true},
	"STATE_CONFLICT":                     {Status: 409, Title: "Resource state conflict", Retryable: false},
	"DUPLICATE_RESOURCE":                 {Status: 409, Title: "Resource with natural key already exists", Retryable: false},
	"GONE":                               {Status: 410, Title: "Resource or API version is permanently gone", Retryable: false},
	"PRECONDITION_FAILED":                {Status: 412, Title: "The resource changed since you read it", Retryable: false},
	"PAYLOAD_TOO_LARGE":                  {Status: 413, Title: "Request body exceeds declared size limit", Retryable: false},
	"UNSUPPORTED_MEDIA_TYPE":             {Status: 415, Title: "Unsupported Content-Type media type", Retryable: false},
	"ROLLOUT_ALREADY_ROLLING_BACK":       {Status: 409, Title: "A rollback is already in progress for this rollout", Retryable: false},
	"ROLLBACK_TERMINAL":                  {Status: 409, Title: "Rollback is already in a terminal state", Retryable: false},
	"IDEMPOTENCY_KEY_REUSED":             {Status: 422, Title: "Idempotency-Key reused with different request payload", Retryable: false},
	"RULE_VIOLATED":                      {Status: 422, Title: "Business or policy rule violated", Retryable: false},
	"PLAN_LIMIT_REACHED":                 {Status: 422, Title: "Plan or tenant quota limit reached", Retryable: false},
	"BUILD_WORKFLOW_MISSING":             {Status: 422, Title: "Repository has no IDP build workflow", Retryable: false},
	"PRECONDITION_REQUIRED":              {Status: 428, Title: "If-Match header is required for versioned write", Retryable: false},
	"RATE_LIMITED":                       {Status: 429, Title: "Request rate limit exceeded", Retryable: true},
	"HEADERS_TOO_LARGE":                  {Status: 431, Title: "Request header fields exceed declared size limit", Retryable: false},
	"AUDIT_EVENT_INVALID":                {Status: 400, Title: "Audit event is invalid", Retryable: false},
	"AUDIT_APPEND_ONLY":                  {Status: 409, Title: "Audit records are append-only", Retryable: false},
	"AUDIT_EVENT_DUPLICATE":              {Status: 409, Title: "Audit event already recorded", Retryable: false},
	"AUDIT_TX_REQUIRED":                  {Status: 500, Title: "Tier-0 audit append requires the caller transaction", Retryable: false},
	"AUDIT_INTERNAL":                     {Status: 500, Title: "Unexpected audit trail error", Retryable: false},
	"AUDIT_STORE_DISABLED":               {Status: 503, Title: "Audit store is disabled", Retryable: true},
	"INTERNAL_ERROR":                     {Status: 500, Title: "Unexpected internal server error", Retryable: false},
	"DEPENDENCY_UNAVAILABLE":             {Status: 503, Title: "Downstream dependency unavailable", Retryable: true},
	"OVERLOADED":                         {Status: 503, Title: "Service temporarily overloaded", Retryable: true},
	"PENDING_CONFIRMATION":               {Status: 202, Title: "Operation outcome pending confirmation", Retryable: true},
	"DEADLINE_EXCEEDED":                  {Status: 504, Title: "Request deadline exceeded before any effect started", Retryable: true},
	"SCI_INVALID":                        {Status: 400, Title: "Source control request is invalid", Retryable: false},
	"SCI_UNSUPPORTED_PROVIDER":           {Status: 400, Title: "Source control provider is not supported", Retryable: false},
	"SCI_UNSUPPORTED_AUTH":               {Status: 400, Title: "Authentication scheme is not supported by provider", Retryable: false},
	"SCI_UNSUPPORTED_CI":                 {Status: 400, Title: "CI system is not supported", Retryable: false},
	"SCI_WEBHOOK_UNAUTHORIZED":           {Status: 401, Title: "Webhook signature or timestamp rejected", Retryable: false},
	"SCI_HOST_NOT_ALLOWED":               {Status: 403, Title: "Provider host is blocked by tenant egress policy", Retryable: false},
	"SCI_NOT_FOUND":                      {Status: 404, Title: "Source control resource not found", Retryable: false},
	"SCI_DUPLICATE":                      {Status: 409, Title: "Source control resource already exists", Retryable: false},
	"SCI_VERSION_CONFLICT":               {Status: 412, Title: "Source control resource version changed concurrently", Retryable: false},
	"SCI_ILLEGAL_TRANSITION":             {Status: 409, Title: "Source control state transition is not permitted", Retryable: false},
	"SCI_STALE_BASE":                     {Status: 409, Title: "Target branch moved and change could not be applied", Retryable: false},
	"SCI_CONNECTION_INACTIVE":            {Status: 409, Title: "Source control connection is not active", Retryable: false},
	"SCI_ALREADY_TERMINAL":               {Status: 409, Title: "Source control resource is already in a terminal state", Retryable: false},
	"SCI_WEBHOOK_TOO_LARGE":              {Status: 413, Title: "Webhook payload exceeds size limit", Retryable: false},
	"SCI_SECRET_UNRESOLVED":              {Status: 422, Title: "Credential reference did not resolve in secrets-management", Retryable: false},
	"SCI_CREDENTIAL_REJECTED":            {Status: 422, Title: "Provider rejected the connection credential", Retryable: false},
	"SCI_REPOSITORY_NOT_ACCESSIBLE":      {Status: 422, Title: "Repository is not accessible with the connection credential", Retryable: false},
	"SCI_INSUFFICIENT_SCOPE":             {Status: 422, Title: "Connection credential lacks required capability", Retryable: false},
	"SCI_PROTECTED_BRANCH":               {Status: 422, Title: "Direct write to a protected branch is forbidden", Retryable: false},
	"SCI_LIMIT_REACHED":                  {Status: 422, Title: "Source control resource limit reached", Retryable: false},
	"SCI_REPOSITORY_NOT_REGISTERED":      {Status: 422, Title: "Target repository is not registered", Retryable: false},
	"SCI_PIPELINE_NOT_FOUND":             {Status: 422, Title: "CI pipeline or workflow was not found on provider", Retryable: false},
	"SCI_IDEMPOTENCY_REUSED":             {Status: 422, Title: "Operation ledger key reused with different parameters", Retryable: false},
	"SCI_THROTTLED":                      {Status: 503, Title: "Provider rate limit reached", Retryable: true},
	"SCI_WEBHOOK_THROTTLED":              {Status: 429, Title: "Webhook rate limit reached", Retryable: true},
	"SCI_PROVIDER_UNAVAILABLE":           {Status: 503, Title: "Source control provider is unavailable", Retryable: true},
	"SCI_OUTCOME_UNKNOWN":                {Status: 503, Title: "Source control provider outcome is unknown", Retryable: true},
	"SCI_KILL_SWITCH":                    {Status: 503, Title: "Source control integration outbound calls are disabled", Retryable: true},
	"SCI_RESPONSE_TOO_LARGE":             {Status: 503, Title: "Source control provider response exceeded size ceiling", Retryable: true},
	"IAC_RUN_IN_PROGRESS":                {Status: 409, Title: "Another Terraform run is active in this workspace", Retryable: false},
	"IAC_PLAN_EXPIRED":                   {Status: 410, Title: "The plan has expired and cannot be applied", Retryable: false},
	"IAC_PLAN_SUPERSEDED":                {Status: 409, Title: "The plan was superseded by a newer configuration or plan", Retryable: false},
	"IAC_PLAN_STATE_MISMATCH":            {Status: 409, Title: "Workspace state or configuration changed since the plan was made", Retryable: false},
	"IAC_APPROVAL_REQUIRED":              {Status: 422, Title: "The plan has not been approved", Retryable: false},
	"IAC_SELF_APPROVAL_FORBIDDEN":        {Status: 403, Title: "The plan requester cannot approve or reject their own plan", Retryable: false},
	"IAC_DESTROY_AUTHORIZATION_REQUIRED": {Status: 403, Title: "Destroy in this environment needs extra authorisation", Retryable: false},
	"IAC_POLICY_VIOLATION":               {Status: 422, Title: "The plan violates a blocking policy", Retryable: false},
	"IAC_CONNECTION_INVALID":             {Status: 422, Title: "The cloud connection is not valid or not ACTIVE", Retryable: false},
	"IAC_CONNECTION_IN_USE":              {Status: 409, Title: "The cloud connection is used by active workspaces", Retryable: false},
	"IAC_TEMPLATE_VERSION_DEPRECATED":    {Status: 422, Title: "The template or module version is deprecated", Retryable: false},
	"IAC_PROJECT_ARCHIVED":               {Status: 409, Title: "The infrastructure project is archived", Retryable: false},
	"IAC_PROJECT_NOT_EMPTY":              {Status: 409, Title: "The project still has workspaces that are not archived", Retryable: false},
	"IAC_WORKSPACE_HAS_RESOURCES":        {Status: 409, Title: "The workspace still manages cloud resources", Retryable: false},
	"IAC_TARGET_IN_USE":                  {Status: 409, Title: "The infrastructure target is referenced by a deployment", Retryable: false},
}

func CatalogProblemSpec(code string) (ProblemSpec, bool) {
	spec, ok := catalogSpecs[normalizeCatalogCode(code)]
	return spec, ok
}

func normalizeCatalogCode(code string) string {
	switch code {
	case "", "INTERNAL_SERVER_ERROR":
		return "INTERNAL_ERROR"
	case "RESOURCE_NOT_FOUND":
		return "NOT_FOUND"
	case "CONFLICT":
		return "STATE_CONFLICT"
	case "UNAUTHORIZED":
		return "UNAUTHENTICATED"
	case "INVALID_PAYLOAD":
		return "VALIDATION_FAILED"
	case "DOWNSTREAM_UNAVAILABLE", "SERVICE_UNAVAILABLE":
		return "DEPENDENCY_UNAVAILABLE"
	case "DOWNSTREAM_RATE_LIMITED":
		return "RATE_LIMITED"
	default:
		if _, ok := catalogSpecs[code]; ok {
			return code
		}
		return "INTERNAL_ERROR"
	}
}

func (e *ApplicationError) ToProblemDetails(instance, traceID, requestID string) ProblemDetails {
	return e.ToProblemDetailsWithConfig(DefaultProblemBaseURI, 50, instance, traceID, requestID)
}

func (e *ApplicationError) ToProblemDetailsWithConfig(baseURI string, maxItems int, instance, traceID, requestID string) ProblemDetails {
	code := normalizeCatalogCode(e.CanonicalCode)
	spec, _ := catalogSpecs[code]
	status := e.StatusCode
	if status == 0 {
		status = spec.Status
	}
	if baseURI == "" {
		baseURI = DefaultProblemBaseURI
	}
	fieldErrs, truncated := buildSortedFieldErrors(e, maxItems)
	detail := e.Message
	if status >= 500 {
		detail = maskedServerDetail(code, spec)
	} else if revealsInternals(detail) {
		detail = spec.Title
	}
	return ProblemDetails{
		Type:  strings.TrimRight(baseURI, "/") + "/" + strings.ToLower(strings.ReplaceAll(code, "_", "-")),
		Title: spec.Title, Status: status, Detail: detail, Instance: instance, Code: code,
		Retryable: spec.Retryable || e.Retryable, TraceID: traceID, RequestID: requestID,
		Existing: existingObject(e.ExistingID), Truncated: truncated, Errors: fieldErrs,
	}
}

var serverClientActions = map[string]string{
	"INTERNAL_ERROR":         "An unexpected error occurred and nothing is revealed about its cause. Retry later; if it persists, report the traceId to support.",
	"DEPENDENCY_UNAVAILABLE": "A required dependency is temporarily unavailable. Wait for the Retry-After interval, then resend the same request unchanged with the same Idempotency-Key.",
	"OVERLOADED":             "The service is temporarily overloaded. Back off, wait for the Retry-After interval, then resend the same request unchanged.",
	"DEADLINE_EXCEEDED":      "The request deadline passed before the operation finished. Resend the same request unchanged with the same Idempotency-Key.",
}

func maskedServerDetail(code string, spec ProblemSpec) string {
	if action, ok := serverClientActions[code]; ok {
		return action
	}
	return spec.Title + ". Retry later; if it persists, report the traceId to support."
}

func buildSortedFieldErrors(e *ApplicationError, maxItems int) ([]ProblemFieldError, bool) {
	if len(e.Fields) == 0 && e.RuleID == "" {
		return nil, false
	}
	out := make([]ProblemFieldError, 0, len(e.Fields)+1)
	if len(e.Fields) > 0 {
		out = append(out, e.Fields...)
	} else {
		out = append(out, ProblemFieldError{Detail: e.Message, Rule: e.RuleID})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Pointer == out[j].Pointer {
			return out[i].Rule < out[j].Rule
		}
		return out[i].Pointer < out[j].Pointer
	})
	if maxItems > 0 && len(out) > maxItems {
		return out[:maxItems], true
	}
	return out, false
}

func AsApplicationError(err error) (*ApplicationError, bool) {
	var appErr *ApplicationError
	if stdErrors.As(err, &appErr) {
		return appErr, true
	}
	return nil, false
}

func NewRuleViolationError(ruleID, message string) *ApplicationError {
	return stacked(&ApplicationError{StatusCode: 422, CanonicalCode: "RULE_VIOLATED", Message: message, RuleID: ruleID})
}

const (
	bodyPointerPrefix  = "#/"
	queryPointerPrefix = "/query/"
)

// At names the request body fields the error is about.
func (e *ApplicationError) At(fields ...string) *ApplicationError {
	return e.pointedAt(bodyPointerPrefix, fields)
}

// AtQuery names the query parameters the error is about.
func (e *ApplicationError) AtQuery(names ...string) *ApplicationError {
	return e.pointedAt(queryPointerPrefix, names)
}

func (e *ApplicationError) pointedAt(prefix string, names []string) *ApplicationError {
	e.Fields = make([]ProblemFieldError, 0, len(names))
	for _, name := range names {
		e.Fields = append(e.Fields, ProblemFieldError{Pointer: prefix + name, Detail: e.Message, Rule: e.RuleID})
	}
	return e
}

func NewPreconditionRequiredError(message string) *ApplicationError {
	return stacked(&ApplicationError{StatusCode: 428, CanonicalCode: "PRECONDITION_REQUIRED", Message: message})
}

func NewPreconditionFailedError(message string) *ApplicationError {
	return stacked(&ApplicationError{StatusCode: 412, CanonicalCode: "PRECONDITION_FAILED", Message: message})
}

func NewValidationError(message string, fields ...ProblemFieldError) *ApplicationError {
	return stacked(&ApplicationError{StatusCode: 400, CanonicalCode: "VALIDATION_FAILED", Message: message, Fields: fields})
}

func NewCursorInvalidError(message string) *ApplicationError {
	return stacked(&ApplicationError{StatusCode: 400, CanonicalCode: "CURSOR_INVALID", Message: message})
}

func NewAPIVersionMismatchError(message string) *ApplicationError {
	return stacked(&ApplicationError{StatusCode: 400, CanonicalCode: "API_VERSION_MISMATCH", Message: message})
}

func NewIdempotencyKeyMissingError(message string) *ApplicationError {
	return stacked(&ApplicationError{StatusCode: 400, CanonicalCode: "IDEMPOTENCY_KEY_MISSING", Message: message})
}

func NewIdempotencyInProgressError(message string) *ApplicationError {
	return stacked(&ApplicationError{StatusCode: 409, CanonicalCode: "IDEMPOTENCY_IN_PROGRESS", Message: message, Retryable: true})
}

func NewIdempotencyKeyReusedError(message string) *ApplicationError {
	return stacked(&ApplicationError{StatusCode: 422, CanonicalCode: "IDEMPOTENCY_KEY_REUSED", Message: message})
}

func NewNotFoundError(message string) *ApplicationError {
	return stacked(&ApplicationError{StatusCode: 404, CanonicalCode: "NOT_FOUND", Message: message})
}

func NewConflictError(message string) *ApplicationError {
	return stacked(&ApplicationError{StatusCode: 409, CanonicalCode: "STATE_CONFLICT", Message: message})
}

func NewDuplicateResourceError(message, existingPublicID string) *ApplicationError {
	return stacked(&ApplicationError{StatusCode: 409, CanonicalCode: "DUPLICATE_RESOURCE", Message: message, ExistingID: existingPublicID})
}

func NewUnauthorizedError(message string) *ApplicationError {
	return stacked(&ApplicationError{StatusCode: 401, CanonicalCode: "UNAUTHENTICATED", Message: message})
}

func NewForbiddenError(message string) *ApplicationError {
	return stacked(&ApplicationError{StatusCode: 403, CanonicalCode: "FORBIDDEN", Message: message})
}

func NewTenantMismatchError(message string) *ApplicationError {
	return stacked(&ApplicationError{StatusCode: 403, CanonicalCode: "TENANT_MISMATCH", Message: message})
}

func NewPlanLimitReachedError(ruleID, message string) *ApplicationError {
	return stacked(&ApplicationError{StatusCode: 422, CanonicalCode: "PLAN_LIMIT_REACHED", Message: message, RuleID: ruleID})
}

func NewDownstreamUnavailableError(message string) *ApplicationError {
	return stacked(&ApplicationError{StatusCode: 503, CanonicalCode: "DEPENDENCY_UNAVAILABLE", Message: message, Retryable: true})
}

func NewOverloadedError(message string) *ApplicationError {
	return stacked(&ApplicationError{StatusCode: 503, CanonicalCode: "OVERLOADED", Message: message, Retryable: true})
}

func NewDownstreamRateLimitedError(message string) *ApplicationError {
	return stacked(&ApplicationError{StatusCode: 503, CanonicalCode: "OVERLOADED", Message: message, Retryable: true})
}

func NewDeadlineExceededError(message string) *ApplicationError {
	return stacked(&ApplicationError{StatusCode: 504, CanonicalCode: "DEADLINE_EXCEEDED", Message: message, Retryable: true})
}

func NewInternalError(message string, cause ...error) *ApplicationError {
	errMsg := message
	if len(cause) > 0 && cause[0] != nil {
		errMsg = message + ": " + cause[0].Error()
	}
	return stacked(&ApplicationError{StatusCode: 500, CanonicalCode: "INTERNAL_ERROR", Message: errMsg})
}

func IsValidationError(err error) bool {
	var appErr *ApplicationError
	if stdErrors.As(err, &appErr) {
		return appErr.CanonicalCode == "VALIDATION_FAILED"
	}
	return false
}

func IsConflictError(err error) bool {
	var appErr *ApplicationError
	if stdErrors.As(err, &appErr) {
		return appErr.StatusCode == 409
	}
	return false
}

func IsDownstreamUnavailableError(err error) bool {
	var appErr *ApplicationError
	if stdErrors.As(err, &appErr) {
		return appErr.StatusCode == 503 && appErr.CanonicalCode == "DEPENDENCY_UNAVAILABLE"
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

func existingObject(id string) map[string]any {
	if id == "" {
		return nil
	}
	return map[string]any{"id": id, "public_id": id}
}
