/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SECRETS MANAGEMENT TYPES (V.3 role 04, E-01, P0-01)

 1. Role:
    - Value types, commands, tunable config with defaults, domain errors and the redacting SecretValue.
 2. Invariants:
    - SecretValue holds its bytes behind a closure so no formatting, reflection or serialization path can print them.
    - Tunables enter through Config; their defaults are named here once.
    - Zero inline comments below this header.
*/
package contracts

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"time"

	"internal-developer-platform/src/shared/kernel"
)

const (
	FeatureName       = "secrets-management"
	RedactedMarker    = "[REDACTED_SECRET]"
	SchemaVersion     = "v1"
	VisibilityEvents  = "integration"
	TraceparentHeader = "traceparent"
	SpanServicePrefix = FeatureName + ".service."
	SpanRelayRun      = FeatureName + ".lifecycle.outbox_relay.run"
	SpanRelayEvent    = FeatureName + ".service.relay_event"
	SpanPublishPrefix = "publish "
	SpanRulesPrefix   = FeatureName + ".rules."
	SpanMachinePrefix = FeatureName + ".machine."
	SpanOutboxAppend  = FeatureName + ".outbox.append"
	SpanDropUpstream  = FeatureName + ".service.drop_upstream"

	OpRegisterKey  = "register_tenant_key"
	OpCreateSecret = "create_secret"
	OpPutVersion   = "put_version"
	OpReadSecret   = "read_secret"
	OpBindSubject  = "bind_subject"
	OpRevokeSecret = "revoke_secret"
	OpListSecrets  = "list_secrets"
	OpRelayPending = "relay_pending"
	OpSweepLease   = "sweep_lease"

	eventPrefix           = FeatureName + ".audit."
	eventSuffix           = ".v1"
	EventTenantKeyAdded   = eventPrefix + "tenant_key_registered" + eventSuffix
	EventSecretCreated    = eventPrefix + "secret_created" + eventSuffix
	EventVersionAdded     = eventPrefix + "secret_version_added" + eventSuffix
	EventSecretAccessed   = eventPrefix + "secret_accessed" + eventSuffix
	EventAccessDenied     = eventPrefix + "secret_access_denied" + eventSuffix
	EventSubjectBound     = eventPrefix + "secret_bound" + eventSuffix
	EventSecretRevoked    = eventPrefix + "secret_revoked" + eventSuffix
	AggregateSecret       = "secret"
	AggregateTenantKey    = "tenant_key"
	SecretTypeStatic      = "static"
	SubjectServiceAccount = "k8s_service_account"
	OutcomeSuccess        = "success"
	OutcomeDenied         = "denied"
	StateActive           = "active"
	StateRevoked          = "revoked"
	idBytes               = 16
	hoursPerDay           = 24
)

const (
	defaultMaxSecretBytes       = 65536
	defaultMaxPathLength        = 255
	defaultMaxListLimit         = 100
	defaultRelayIntervalSeconds = 5
	defaultRelayBatchSize       = 100
	defaultOutboxRetentionDays  = 7
	defaultLeaseTTLSeconds      = 3600
	defaultMaxLeaseTTLSeconds   = 86400
	defaultMinLeaseTTLSeconds   = 60
	defaultIssueTimeoutSeconds  = 60
	defaultRetrievalTTLSeconds  = 300
	defaultUpstreamSeconds      = 10
	defaultSweepSeconds         = 30
	defaultSweepBatchSize       = 50
	defaultRevokeAmplifyCap     = 9
	defaultMaxRevokeAttempts    = defaultRevokeAmplifyCap
	defaultRevokeJitterPercent  = 100
	percentScale                = 100
	defaultRevokeBackoffSeconds = 5
	defaultMaxBackoffSeconds    = 300
	defaultMaxGrantRoles        = 10
	issueWindowFactor           = 3
)

type Config struct {
	MaxSecretBytes       int `yaml:"max_secret_bytes"`
	MaxPathLength        int `yaml:"max_path_length"`
	MaxListLimit         int `yaml:"max_list_limit"`
	RelayIntervalSeconds int `yaml:"relay_interval_seconds"`
	RelayBatchSize       int `yaml:"relay_batch_size"`
	OutboxRetentionDays  int `yaml:"outbox_retention_days"`

	DefaultLeaseTTLSeconds  int      `yaml:"default_lease_ttl_seconds"`
	MaxLeaseTTLSeconds      int      `yaml:"max_lease_ttl_seconds"`
	MinLeaseTTLSeconds      int      `yaml:"min_lease_ttl_seconds"`
	IssueTimeoutSeconds     int      `yaml:"issue_timeout_seconds"`
	RetrievalTTLSeconds     int      `yaml:"retrieval_ttl_seconds"`
	UpstreamTimeoutSeconds  int      `yaml:"upstream_timeout_seconds"`
	SweepIntervalSeconds    int      `yaml:"sweep_interval_seconds"`
	SweepBatchSize          int      `yaml:"sweep_batch_size"`
	MaxRevokeAttempts       int      `yaml:"max_revoke_attempts"`
	RevokeBackoffSeconds    int      `yaml:"revoke_backoff_seconds"`
	MaxRevokeBackoffSeconds int      `yaml:"max_revoke_backoff_seconds"`
	MaxGrantRoles           int      `yaml:"max_grant_roles"`
	RevokeAmplificationCap  int      `yaml:"revoke_amplification_cap"`
	RevokeJitterPercent     int      `yaml:"revoke_backoff_jitter_percent"`
	ShutdownDeadlineSeconds int      `yaml:"-"`
	Environment             string   `yaml:"-"`
	AllowedDatabaseHosts    []string `yaml:"allowed_database_hosts"`
}

type intDefault struct {
	dst *int
	def int
}

func fillDefaults(list []intDefault) {
	for _, d := range list {
		if *d.dst <= 0 {
			*d.dst = d.def
		}
	}
}

func (c *Config) leaseDefaults() {
	fillDefaults([]intDefault{
		{&c.DefaultLeaseTTLSeconds, defaultLeaseTTLSeconds},
		{&c.MaxLeaseTTLSeconds, defaultMaxLeaseTTLSeconds},
		{&c.MinLeaseTTLSeconds, defaultMinLeaseTTLSeconds},
		{&c.IssueTimeoutSeconds, defaultIssueTimeoutSeconds},
		{&c.RetrievalTTLSeconds, defaultRetrievalTTLSeconds},
		{&c.UpstreamTimeoutSeconds, defaultUpstreamSeconds},
		{&c.SweepIntervalSeconds, defaultSweepSeconds},
		{&c.SweepBatchSize, defaultSweepBatchSize},
		{&c.MaxRevokeAttempts, defaultMaxRevokeAttempts},
		{&c.RevokeBackoffSeconds, defaultRevokeBackoffSeconds},
		{&c.MaxRevokeBackoffSeconds, defaultMaxBackoffSeconds},
		{&c.MaxGrantRoles, defaultMaxGrantRoles},
		{&c.RevokeAmplificationCap, defaultRevokeAmplifyCap},
		{&c.RevokeJitterPercent, defaultRevokeJitterPercent},
	})
	c.MaxLeaseTTLSeconds = min(c.MaxLeaseTTLSeconds, defaultMaxLeaseTTLSeconds)
	c.IssueTimeoutSeconds = max(c.IssueTimeoutSeconds, c.UpstreamTimeoutSeconds*issueWindowFactor)
}

func (c Config) WithDefaults() Config {
	fillDefaults([]intDefault{
		{&c.MaxSecretBytes, defaultMaxSecretBytes},
		{&c.MaxPathLength, defaultMaxPathLength},
		{&c.MaxListLimit, defaultMaxListLimit},
		{&c.RelayIntervalSeconds, defaultRelayIntervalSeconds},
		{&c.RelayBatchSize, defaultRelayBatchSize},
		{&c.OutboxRetentionDays, defaultOutboxRetentionDays},
	})
	c.MaxPathLength = min(c.MaxPathLength, defaultMaxPathLength)
	c.leaseDefaults()
	return c
}

func (c Config) Validate() error {
	switch {
	case c.MaxRevokeAttempts > c.RevokeAmplificationCap:
		return fmt.Errorf("secrets-management: max_revoke_attempts %d exceeds revoke_amplification_cap %d (M-50)", c.MaxRevokeAttempts, c.RevokeAmplificationCap)
	case c.SweepIntervalSeconds < c.UpstreamTimeoutSeconds:
		return fmt.Errorf("secrets-management: sweep_interval_seconds %d is shorter than one upstream call (upstream_timeout_seconds %d); no revocation could finish inside a tick", c.SweepIntervalSeconds, c.UpstreamTimeoutSeconds)
	case c.ShutdownDeadlineSeconds > 0 && c.ShutdownDeadlineSeconds < c.UpstreamTimeoutSeconds:
		return fmt.Errorf("secrets-management: shutdown deadline %ds is shorter than the longest uninterruptible unit, upstream_timeout_seconds %d (M-157)", c.ShutdownDeadlineSeconds, c.UpstreamTimeoutSeconds)
	case c.RevokeBackoffSeconds > c.MaxRevokeBackoffSeconds:
		return fmt.Errorf("secrets-management: revoke_backoff_seconds %d exceeds max_revoke_backoff_seconds %d", c.RevokeBackoffSeconds, c.MaxRevokeBackoffSeconds)
	case c.RevokeJitterPercent > percentScale:
		return fmt.Errorf("secrets-management: revoke_backoff_jitter_percent %d is above %d", c.RevokeJitterPercent, percentScale)
	}
	return nil
}

func Days(n int) time.Duration { return time.Duration(n) * hoursPerDay * time.Hour }

type SecretValue struct {
	reveal func() []byte
}

func NewSecretValue(raw []byte) SecretValue {
	own := bytes.Clone(raw)
	return SecretValue{reveal: func() []byte { return own }}
}

func (v SecretValue) Reveal() []byte {
	if v.reveal == nil {
		return nil
	}
	return v.reveal()
}

func (v SecretValue) Len() int { return len(v.Reveal()) }

func (v SecretValue) Zeroize() { clear(v.Reveal()) }

func (v SecretValue) String() string { return RedactedMarker }

func (v SecretValue) GoString() string { return RedactedMarker }

func (v SecretValue) Format(f fmt.State, _ rune) { _, _ = io.WriteString(f, RedactedMarker) }

func (v SecretValue) MarshalText() ([]byte, error) { return []byte(RedactedMarker), nil }

func (v SecretValue) LogValue() slog.Value { return slog.StringValue(RedactedMarker) }

type SecretRef struct {
	TenantID        string
	Path            string
	Actor           string
	PublicID        string
	ExpectedVersion int
}

type WriteCommand struct {
	SecretRef
	Value SecretValue
}

type Subject struct {
	Kind string
	Ref  string
}

type AccessCommand struct {
	SecretRef
	Subject Subject
}

type KeyCommand struct {
	TenantID string
	KeyURI   string
	Actor    string
}

type ListQuery struct {
	TenantID  string
	AfterPath string
	Limit     int
}

type TenantKey struct {
	ID        string
	TenantID  string
	KeyURI    string
	State     string
	CreatedAt time.Time
}

type Secret struct {
	ID             string
	PublicID       string
	TenantID       string
	Path           string
	Type           string
	State          string
	CurrentVersion int
	CreatedAt      time.Time
	UpdatedAt      time.Time
	RevokedAt      *time.Time
}

type Envelope struct {
	Algorithm    string
	KeyURI       string
	EncryptedDEK []byte
	Nonce        []byte
	Ciphertext   []byte
}

type SecretVersion struct {
	ID        string
	TenantID  string
	SecretID  string
	Version   int
	State     string
	Envelope  Envelope
	CreatedAt time.Time
	RevokedAt *time.Time
}

type Binding struct {
	ID        string
	TenantID  string
	SecretID  string
	Subject   Subject
	CreatedAt time.Time
}

type AuditPayload struct {
	Actor       string `json:"actor"`
	Path        string `json:"path,omitempty"`
	Version     int    `json:"version,omitempty"`
	Role        string `json:"role,omitempty"`
	Username    string `json:"username,omitempty"`
	Outcome     string `json:"outcome"`
	Reason      string `json:"reason,omitempty"`
	SubjectKind string `json:"subject_kind,omitempty"`
	SubjectRef  string `json:"subject_ref,omitempty"`
}

type EventHeaders struct {
	SchemaVersion string `json:"schema_version"`
	Traceparent   string `json:"traceparent,omitempty"`
}

type OutboxEvent struct {
	ID            string
	TenantID      string
	AggregateType string
	AggregateID   string
	Type          string
	Payload       AuditPayload
	Headers       EventHeaders
	OccurredAt    time.Time
}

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

type randomIDs struct{}

func (randomIDs) NewID() (string, error) {
	buf := make([]byte, idBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

type systemClock struct{}

func (systemClock) Now() time.Time { return time.Now().UTC() }

func DefaultRuntime() Runtime { return Runtime{IDs: randomIDs{}, Clock: systemClock{}} }

type DomainError struct {
	Code    string
	Kind    kernel.PortErrorKind
	Message string
}

func (e *DomainError) Error() string { return e.Message }

func domainError(code string, kind kernel.PortErrorKind, message string) error {
	return &DomainError{Code: code, Kind: kind, Message: message}
}

var (
	ErrInvalid         = domainError("SECRET_INVALID", kernel.PortErrorInvalid, "secret request is invalid")
	ErrPayloadTooLarge = domainError("SECRET_PAYLOAD_TOO_LARGE", kernel.PortErrorInvalid, "secret value exceeds the size limit")
	ErrNotFound        = domainError("SECRET_NOT_FOUND", kernel.PortErrorNotFound, "secret not found")
	ErrDuplicate       = domainError("SECRET_DUPLICATE", kernel.PortErrorConflict, "secret resource already exists")
	ErrVersionConflict = domainError("SECRET_VERSION_CONFLICT", kernel.PortErrorConflict, "secret changed concurrently")
	ErrRevoked         = domainError("SECRET_REVOKED", kernel.PortErrorRejected, "secret is revoked")
	ErrNotBound        = domainError("SECRET_NOT_BOUND", kernel.PortErrorRejected, "subject is not bound to the secret")
	ErrNoTenantKey     = domainError("SECRET_TENANT_KEY_MISSING", kernel.PortErrorRejected, "tenant has no active encryption key")
	ErrKeyBoundary     = domainError("SECRET_KEY_BOUNDARY", kernel.PortErrorRejected, "encryption key belongs to another tenant")
	ErrKeyUnavailable  = domainError("SECRET_KMS_UNAVAILABLE", kernel.PortErrorUnavailable, "key management service unavailable")
	ErrTampered        = domainError("SECRET_TAMPERED", kernel.PortErrorInvalid, "secret envelope failed authentication")
)

func asDomainError(err error) (*DomainError, bool) {
	var de *DomainError
	ok := errors.As(err, &de)
	return de, ok
}

func kindErrorType(kind kernel.PortErrorKind) string {
	if kind == kernel.PortErrorInvalid {
		return "validation"
	}
	return string(kind)
}

func ErrorType(err error) string {
	var port *kernel.PortError
	if errors.As(err, &port) {
		return kindErrorType(port.Kind)
	}
	de, ok := asDomainError(err)
	if !ok {
		return string(kernel.PortErrorInternal)
	}
	return kindErrorType(de.Kind)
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
		return kernel.NewPortError(de.Kind, de.Message, err)
	}
	return kernel.NewPortError(kernel.PortErrorInternal, "secrets management internal failure", err)
}
