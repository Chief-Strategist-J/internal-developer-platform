/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL INTEGRATION ERRORS (V.3 role 04, E-01)

 1. Role:
    - Typed domain errors; each carries a stable rule id so API problems stay machine readable without leaking provider text.
 2. Invariants:
    - Provider response bodies and credentials never enter an error message.
    - Zero inline comments below this header.
*/
package contracts

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"

	"internal-developer-platform/src/shared/kernel"
)

const RedactedMarker = "[REDACTED_CREDENTIAL]"

type Credential struct {
	value string
}

func NewCredential(raw string) Credential { return Credential{value: raw} }

func (c Credential) Reveal() string { return c.value }

func (c Credential) Empty() bool { return c.value == "" }

func (c Credential) String() string { return RedactedMarker }

func (c Credential) GoString() string { return RedactedMarker }

func (c Credential) Format(f fmt.State, _ rune) {
	if _, err := io.WriteString(f, RedactedMarker); err != nil {
		return
	}
}

func (c Credential) MarshalText() ([]byte, error) { return []byte(RedactedMarker), nil }

func (c Credential) LogValue() slog.Value { return slog.StringValue(RedactedMarker) }

type DomainError struct {
	Code    string
	Rule    string
	Kind    kernel.PortErrorKind
	Message string
}

func (e *DomainError) Error() string { return e.Message }

func domainError(code, rule string, kind kernel.PortErrorKind, message string) error {
	return &DomainError{Code: code, Rule: rule, Kind: kind, Message: message}
}

var (
	ErrInvalid             = domainError("SCI_INVALID", "", kernel.PortErrorInvalid, "source control request is invalid")
	ErrNotFound            = domainError("SCI_NOT_FOUND", "", kernel.PortErrorNotFound, "source control resource not found")
	ErrDuplicate           = domainError("SCI_DUPLICATE", "", kernel.PortErrorConflict, "source control resource already exists")
	ErrVersionConflict     = domainError("SCI_VERSION_CONFLICT", "", kernel.PortErrorConflict, "resource changed concurrently")
	ErrIllegalTransition   = domainError("SCI_ILLEGAL_TRANSITION", "SCI-STATE", kernel.PortErrorConflict, "state transition is not allowed")
	ErrUnsupportedProvider = domainError("SCI_UNSUPPORTED_PROVIDER", "SCI-PROVIDER", kernel.PortErrorInvalid, "provider type is not in the catalogue")
	ErrUnsupportedAuth     = domainError("SCI_UNSUPPORTED_AUTH", "SCI-AUTH-SCHEME", kernel.PortErrorInvalid, "auth scheme is not supported by the provider")
	ErrUnsupportedCI       = domainError("SCI_UNSUPPORTED_CI", "SCI-CI-SYSTEM", kernel.PortErrorInvalid, "ci system is not in the catalogue")
	ErrHostNotAllowed      = domainError("SCI_HOST_NOT_ALLOWED", "SCI-HOST-NOT-ALLOWED", kernel.PortErrorRejected, "provider host is not allowed for this tenant")
	ErrSecretUnresolved    = domainError("SCI_SECRET_UNRESOLVED", "SCI-SECRET-UNRESOLVED", kernel.PortErrorRejected, "credential reference does not resolve for this tenant; enter the token again")
	ErrCredentialRejected  = domainError("SCI_CREDENTIAL_REJECTED", "SCI-CREDENTIAL-REJECTED", kernel.PortErrorCredential, "provider rejected the credential")
	ErrProviderUnavailable = domainError("SCI_PROVIDER_UNAVAILABLE", "", kernel.PortErrorUnavailable, "provider is unavailable")
	ErrThrottled           = domainError("SCI_THROTTLED", "", kernel.PortErrorThrottled, "provider rate limit reached")
	ErrOutcomeUnknown      = domainError("SCI_OUTCOME_UNKNOWN", "", kernel.PortErrorUnknown, "provider outcome is unknown")
	ErrKillSwitch          = domainError("SCI_KILL_SWITCH", "", kernel.PortErrorUnavailable, "source control integration is disabled")
	ErrPublicURLMissing    = domainError("SCI_PUBLIC_URL_NOT_CONFIGURED", "SCI-PUBLIC-URL", kernel.PortErrorUnavailable, "webhooks need source_control.public_base_url (SOURCE_CONTROL_PUBLIC_BASE_URL) to be configured; register without the webhook purpose or configure a public URL")
	ErrResponseTooLarge    = domainError("SCI_RESPONSE_TOO_LARGE", "", kernel.PortErrorUnavailable, "provider response exceeds the size limit")
	ErrRepoNotAccessible   = domainError("SCI_REPOSITORY_NOT_ACCESSIBLE", "SCI-REPOSITORY-NOT-ACCESSIBLE", kernel.PortErrorRejected, "repository is not accessible with this credential")
	ErrInsufficientScope   = domainError("SCI_INSUFFICIENT_SCOPE", "SCI-INSUFFICIENT-SCOPE", kernel.PortErrorRejected, "credential lacks a required capability")
	ErrStaleBase           = domainError("SCI_STALE_BASE", "SCI-STALE-BASE", kernel.PortErrorConflict, "target branch moved and the rebase attempt failed")
	ErrProtectedBranch     = domainError("SCI_PROTECTED_BRANCH", "SCI-PROTECTED-BRANCH", kernel.PortErrorRejected, "direct writes to a protected branch are not allowed")
	ErrLimitReached        = domainError("SCI_LIMIT_REACHED", "SCI-LIMIT", kernel.PortErrorRejected, "configured limit reached")
	ErrConnectionInactive  = domainError("SCI_CONNECTION_INACTIVE", "SCI-CONNECTION-INACTIVE", kernel.PortErrorConflict, "connection is not active")
	ErrRepoNotRegistered   = domainError("SCI_REPOSITORY_NOT_REGISTERED", "SCI-REPOSITORY-NOT-REGISTERED", kernel.PortErrorRejected, "no repository is registered for the target")
	ErrPipelineNotFound    = domainError("SCI_PIPELINE_NOT_FOUND", "SCI-PIPELINE-NOT-FOUND", kernel.PortErrorRejected, "pipeline does not exist on the provider")
	ErrWebhookUnauthorized = domainError("SCI_WEBHOOK_UNAUTHORIZED", "", kernel.PortErrorCredential, "webhook rejected")
	ErrWebhookTooLarge     = domainError("SCI_WEBHOOK_TOO_LARGE", "", kernel.PortErrorInvalid, "webhook body exceeds the size limit")
	ErrWebhookThrottled    = domainError("SCI_WEBHOOK_THROTTLED", "", kernel.PortErrorThrottled, "webhook rate limit reached")
	ErrIdempotencyReuse    = domainError("SCI_IDEMPOTENCY_REUSED", "SCI-IDEMPOTENCY", kernel.PortErrorInvalid, "idempotency key was used with different parameters")
	ErrAlreadyTerminal     = domainError("SCI_ALREADY_TERMINAL", "SCI-STATE", kernel.PortErrorConflict, "resource is in a terminal state")
	ErrWorkflowRule        = domainError("SCI_WORKFLOW_RULE", "SCI-WORKFLOW-DISPATCH", kernel.PortErrorRejected, "workflow dispatch or action violates workflow constraints")
	ErrPathUnsafe          = domainError("SCI_INVALID", "SCI-PATH-UNSAFE", kernel.PortErrorInvalid, "workspace or file path is unsafe")
	ErrQuotaExceeded       = domainError("SCI_LIMIT_REACHED", "SCI-QUOTA-EXCEEDED", kernel.PortErrorRejected, "workspace disk quota exceeded")
	ErrWorkspaceMissing    = domainError("SCI_ILLEGAL_TRANSITION", "SCI-WORKSPACE-NOT-READY", kernel.PortErrorConflict, "local workspace is not initialized")
)

type ReasonError struct {
	Domain *DomainError
	Reason string
}

func (e *ReasonError) Error() string { return e.Domain.Message + ": " + e.Reason }

func (e *ReasonError) Unwrap() error { return e.Domain }

func WithReason(domain error, format string, args ...any) error {
	de, ok := asDomainError(domain)
	if !ok {
		return domain
	}
	return &ReasonError{Domain: de, Reason: strings.TrimSpace(fmt.Sprintf(format, args...))}
}

func DetailedMessage(err error, de *DomainError) string {
	var reason *ReasonError
	if errors.As(err, &reason) && reason.Domain == de && reason.Reason != "" {
		return reason.Error()
	}
	return de.Message
}

func asDomainError(err error) (*DomainError, bool) {
	var de *DomainError
	ok := errors.As(err, &de)
	return de, ok
}

func AsDomainError(err error) (*DomainError, bool) { return asDomainError(err) }

func ErrorType(err error) string {
	de, ok := asDomainError(err)
	if !ok {
		return string(kernel.PortErrorInternal)
	}
	if de.Kind == kernel.PortErrorInvalid {
		return "validation"
	}
	return string(de.Kind)
}

func ErrorCode(err error) string {
	if de, ok := asDomainError(err); ok {
		return de.Code
	}
	return string(kernel.PortErrorInternal)
}

func ToPortError(err error) error {
	if err == nil {
		return nil
	}
	var port *kernel.PortError
	if errors.As(err, &port) {
		return port
	}
	var de *DomainError
	if errors.As(err, &de) {
		return kernel.NewPortError(de.Kind, DetailedMessage(err, de), err)
	}
	return kernel.NewPortError(kernel.PortErrorInternal, "source control integration internal failure", err)
}

// SkipRequestDeadline is the reason reported for repositories left for the next sync.
const SkipRequestDeadline = "not registered before the request deadline; sync again to continue"
