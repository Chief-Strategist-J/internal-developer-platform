/*
ALGORITHM & ARCHITECTURE BLUEPRINT: PLATFORM AUDIT TRAIL TYPES (V.3 role 04, E-01)

 1. Role:
    - CloudEvents-style AuditEvent, its data sub-structs, tier enum, tunable defaults and domain errors.
 2. Invariants:
    - Tunables live here as named constants; no literal tunables elsewhere in the feature.
    - Zero inline comments below this header.
*/
package contracts

import (
	"errors"
	"time"

	"internal-developer-platform/src/shared/kernel"
)

type Tier int

const (
	Tier0 Tier = 0
	Tier1 Tier = 1
)

const (
	SpecVersion            = "1.0"
	SchemaVersion          = "v1"
	DataContentType        = "application/json"
	RedactedMask           = "[REDACTED_PII]"
	OutcomeSuccess         = "success"
	OutcomeFailure         = "failure"
	OutcomeDenied          = "denied"
	DefaultRelayInterval   = 5 * time.Second
	DefaultRelayBatchSize  = 100
	DefaultMaxPayloadBytes = 65536
	OutboxRetentionDays    = 7
	HotRetentionDays       = 90
	TraceparentHeader      = "traceparent"
	FeatureName            = "platform-audit-trail"
	AttrFeature            = "app.feature"
	AttrRole               = "app.role"
	RoleLifecycle          = "lifecycle"
	OpRecord               = "record"
	OpRelayPending         = "relay_pending"
	OpListByTenant         = "list_by_tenant"
	ListSortKey            = "occurred_at,id"
	QueryParamLimit        = "limit"
	QueryParamCursor       = "cursor"
	QueryPointerPrefix     = "/query/"
	RuleClosedSchema       = "AP-06"
	MsgInvalidQuery        = "query parameters are invalid"
	MsgUnknownParam        = "unsupported query parameter"
	MsgRepeatedParam       = "query parameter must not be repeated"
	MsgCursorSortKey       = "pagination cursor was issued for a different sort order"
	MsgCursorNotFound      = "pagination cursor does not reference an existing event"
	MsgDeadline            = "request deadline exceeded"
	MsgStoreUnavailable    = "audit store unavailable"
	MsgInternal            = "audit request failed"
	SpanAPIList            = FeatureName + ".api.list.handler"
	OpPruneOutbox          = "prune_outbox"
	SpanServicePrefix      = FeatureName + ".service."
	SpanRelayEvent         = FeatureName + ".service.relay_event"
	SpanRelayRun           = FeatureName + ".lifecycle.outbox_relay.run"
	EventOutboxAppended    = "outbox.appended"
	AttrEventID            = "audit.event_id"
	AttrEventType          = "audit.event_type"
	CodeInvalidEvent       = "AUDIT_EVENT_INVALID"
	OpConsume              = "consume"
	SpanEventsHandler      = FeatureName + ".events.handler"
	InboundActorPrefix     = "system:"
	InboundActorField      = "actor"
	InboundActorIDField    = "actorId"
	InboundOutcomeField    = "outcome"
	SubscribeRetryInterval = 5 * time.Second
	SpanConsumerRun        = FeatureName + ".lifecycle.event_consumer.run"
	RoleRules              = "rules"
	RoleSchema             = "schema"
	OpRedaction            = "redaction"
	OpValidate             = "validate"
	EventRuleDecision      = "rule.decision"
	AttrRedacted           = "audit.redacted"
	AttrTier               = "audit.tier"
	InboxRetention         = 30 * 24 * time.Hour
	SpanRepositoryPrefix   = FeatureName + ".repository."
	SpanRulesClassifyTier  = FeatureName + ".rules.classify_tier"
	SpanRulesHashChain     = FeatureName + ".rules.hash_chain"
	RoleOutbox             = "outbox"
	OpAppend               = "append"
	OpFromAPI              = "from_api"
	OpFromEvent            = "from_event"
	AttrAttempt            = "attempt.number"
	EventIdempotencyCheck  = "idempotency.check"
	AttrIdempotencyOutcome = "idempotency.outcome"
	IdempotencyNew         = "new"
	IdempotencyReplay      = "replay"
	CodeAppendOnly         = "AUDIT_APPEND_ONLY"
	CodeDuplicateEvent     = "AUDIT_EVENT_DUPLICATE"
	CodeTxRequired         = "AUDIT_TX_REQUIRED"
	CodeInternal           = "AUDIT_INTERNAL"
	CodeStoreDisabled      = "AUDIT_STORE_DISABLED"
	CodeCursorNotFound     = "AUDIT_CURSOR_NOT_FOUND"
	CodeRetentionStale     = "AUDIT_RETENTION_STALE"
)

const (
	CategoryMembers        = "members"
	CategoryRoles          = "roles"
	CategorySecurity       = "security"
	CategoryDeployments    = "deployments"
	CategoryInfrastructure = "infrastructure"
	CategoryConnectors     = "connectors"
	CategoryBilling        = "billing"
	CategoryWorkspace      = "workspace"
)

const (
	QueryParamCategory   = "category"
	QueryParamSensitive  = "sensitive"
	QueryParamOrder      = "order"
	QueryValueTrue       = "true"
	OrderAsc             = "asc"
	OrderDesc            = "desc"
	ListSortKeyDesc      = "-occurred_at,-id"
	MsgInvalidCategory   = "category is not one of the audit categories"
	MsgInvalidSensitive  = "sensitive accepts only true"
	MsgInvalidOrder      = "order must be asc or desc"
	MsgRetentionDays     = "retentionDays must be a whole number of at least 1"
	MsgRetentionStale    = "retention setting changed since it was read"
	PointerRetentionDays = "/retentionDays"
	SpanAPISummary       = FeatureName + ".api.summary.handler"
	SpanAPIRetention     = FeatureName + ".api.retention.handler"
	OpSummary            = "summary"
	OpSetRetention       = "set_retention"
	VerbRetentionChanged = "retention_changed"
	TargetRetention      = "audit_retention"
	FieldRetentionDays   = "retentionDays"

	QueryParamFormat = "format"
	FormatCSV        = "csv"
	FormatJSON       = "json"
	MsgInvalidFormat = "format must be csv or json"
	HeaderNextCursor = "X-Next-Cursor"
	SpanAPIExport    = FeatureName + ".api.export.handler"
	OpExport         = "export"
	VerbExported     = "exported"
	TargetExport     = "audit_export"
)

var Categories = []string{CategoryMembers, CategoryRoles, CategorySecurity, CategoryDeployments, CategoryInfrastructure, CategoryConnectors, CategoryBilling, CategoryWorkspace}

var ExportQueryParams = []string{QueryParamFormat, QueryParamCursor, QueryParamCategory, QueryParamSensitive}

var ListQueryParams = []string{QueryParamLimit, QueryParamCursor, QueryParamCategory, QueryParamSensitive, QueryParamOrder}

type ListQuery struct {
	TenantID      string
	AfterID       string
	Limit         int
	Category      string
	SensitiveOnly bool
	HideSensitive bool
	Descending    bool
}

type CategoryCount struct {
	Category string `json:"category"`
	Count    int64  `json:"count"`
}

type Summary struct {
	Total      int64           `json:"total"`
	Sensitive  int64           `json:"sensitive"`
	Categories []CategoryCount `json:"categories"`
}

type RetentionSetting struct {
	TenantID string
	Days     int
	Version  int64
}

type Retention = time.Duration

type Limits struct {
	MaxPayloadBytes int
	StoreDisabled   bool
}

type PendingEvent struct {
	AuditEvent
	DecodeErr error
}

type DomainError struct {
	Code    string
	Kind    kernel.PortErrorKind
	Message string
}

func (e *DomainError) Error() string { return e.Message }

type IdGenerator interface {
	NewID() (string, error)
}

type Clock interface {
	Now() time.Time
}

type Runtime struct {
	IDs   IdGenerator
	Clock Clock
}

func ToPortError(err error) *kernel.PortError {
	var port *kernel.PortError
	if errors.As(err, &port) {
		return port
	}
	var de *DomainError
	if errors.As(err, &de) {
		return kernel.NewPortError(de.Kind, err.Error(), err)
	}
	return kernel.NewPortError(kernel.PortErrorInternal, err.Error(), err)
}

var (
	ErrInvalidEvent   error = &DomainError{Code: CodeInvalidEvent, Kind: kernel.PortErrorInvalid, Message: "audit event is invalid"}
	ErrAppendOnly     error = &DomainError{Code: CodeAppendOnly, Kind: kernel.PortErrorRejected, Message: "audit records are append-only"}
	ErrDuplicateEvent error = &DomainError{Code: CodeDuplicateEvent, Kind: kernel.PortErrorConflict, Message: "audit event already recorded"}
	ErrTxRequired     error = &DomainError{Code: CodeTxRequired, Kind: kernel.PortErrorRejected, Message: "tier-0 audit append requires the caller transaction"}
	ErrCursorNotFound error = &DomainError{Code: CodeCursorNotFound, Kind: kernel.PortErrorInvalid, Message: "pagination cursor does not reference an existing event"}
	ErrRetentionStale error = &DomainError{Code: CodeRetentionStale, Kind: kernel.PortErrorConflict, Message: MsgRetentionStale}
	ErrStoreDisabled  error = &DomainError{Code: CodeStoreDisabled, Kind: kernel.PortErrorUnavailable, Message: "audit store is disabled by its kill switch"}
)

type Actor struct {
	SubjectID string `json:"subject_id"`
	SessionID string `json:"session_id,omitempty"`
	UserAgent string `json:"user_agent,omitempty"`
	IngressIP string `json:"ingress_ip,omitempty"`
	TenantID  string `json:"tenant_id,omitempty"`
}

type Action struct {
	Service    string `json:"service,omitempty"`
	Method     string `json:"method,omitempty"`
	Verb       string `json:"verb"`
	APIVersion string `json:"api_version,omitempty"`
}

type TargetResource struct {
	Type        string `json:"type"`
	ResourceID  string `json:"resource_id"`
	TenantID    string `json:"tenant_id,omitempty"`
	Environment string `json:"environment,omitempty"`
}

type Outcome struct {
	Status    string `json:"status"`
	HTTPCode  int    `json:"http_code,omitempty"`
	ErrorCode string `json:"error_code,omitempty"`
	LatencyMs int64  `json:"latency_ms,omitempty"`
}

type EventData struct {
	Actor   Actor          `json:"actor"`
	Action  Action         `json:"action"`
	Target  TargetResource `json:"target"`
	Outcome Outcome        `json:"outcome"`

	Category  string         `json:"category,omitempty"`
	Sensitive bool           `json:"sensitive,omitempty"`
	Before    map[string]any `json:"before,omitempty"`
	After     map[string]any `json:"after,omitempty"`
}

type AuditEvent struct {
	SpecVersion   string
	ID            string
	Source        string
	Type          string
	Time          time.Time
	Subject       string
	TenantID      string
	CorrelationID string
	CausationID   string
	Traceparent   string
	Tier          Tier
	Redacted      bool
	Data          EventData
}

type Headers struct {
	SpecVersion   string `json:"specversion"`
	Source        string `json:"source"`
	Subject       string `json:"subject,omitempty"`
	CorrelationID string `json:"correlation_id,omitempty"`
	CausationID   string `json:"causation_id,omitempty"`
	Traceparent   string `json:"traceparent,omitempty"`
	SchemaVersion string `json:"schema_version"`
	Redacted      bool   `json:"redacted,omitempty"`
}

type Row struct {
	ID           string
	TenantID     string
	EventType    string
	Tier         int
	OccurredAtNS int64
	Payload      string
	Headers      string
}

type InboundEvent struct {
	Data        []byte
	SpecVersion string
	ID          string
	Source      string
	Type        string
	Subject     string
	TenantID    string
	Traceparent string
	Time        time.Time
}
