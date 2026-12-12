/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL INTEGRATION TYPES (V.3 role 04, E-01, P0-01)

 1. Role:
    - Names, states, entities and the injected clock/id runtime shared by every layer of the feature.
 2. Invariants:
    - Credentials appear only as secrets-management references (CredentialRefs); no field carries a raw token or key.
    - Time is injected through Runtime; domain and service never import the time package, they use Instant and Span.
    - Zero inline comments below this header.
*/
package contracts

import (
	"crypto/rand"
	"encoding/hex"
	"time"
)

type Instant = time.Time

type Span = time.Duration

const (
	FeatureName       = "source-control-integration"
	SchemaVersion     = "v1"
	VisibilityEvents  = "integration"
	TraceparentHeader = "traceparent"
	SpanServicePrefix = FeatureName + ".service."
	SpanAPIPrefix     = FeatureName + ".api."
	SpanSchema        = FeatureName + ".schema.from_api"
	SpanRelayRun      = FeatureName + ".lifecycle.outbox_relay.run"
	SpanRelayEvent    = FeatureName + ".service.relay_event"
	SpanPollRun       = FeatureName + ".lifecycle.ci_reconciler.run"
	SpanProvider      = FeatureName + ".provider."
	idBytes           = 16
	secondsPerDay     = 86400
)

const (
	OpRegisterConnection = "register_connection"
	OpUpdateConnection   = "update_connection"
	OpVerifyConnection   = "verify_connection"
	OpSuspendConnection  = "suspend_connection"
	OpResumeConnection   = "resume_connection"
	OpRevokeConnection   = "revoke_connection"
	OpRegisterRepository = "register_repository"
	OpDeleteRepository   = "delete_repository"
	OpRotateWebhook      = "rotate_webhook_secret"
	OpCreateBinding      = "create_ci_binding"
	OpTriggerRun         = "trigger_ci_run"
	OpReconcileRuns      = "reconcile_ci_runs"
	OpCommitChange       = "commit_change"
	OpIngestWebhook      = "ingest_webhook"
	OpRelayPending       = "relay_pending"
	OpImportLegacy       = "import_legacy"
	OpRead               = "read"
)

const (
	ConnectionActive    = "ACTIVE"
	ConnectionDegraded  = "DEGRADED"
	ConnectionSuspended = "SUSPENDED"
	ConnectionRevoked   = "REVOKED"

	RepositoryActive   = "ACTIVE"
	RepositoryDegraded = "DEGRADED"
	RepositoryRemoved  = "REMOVED"

	RunQueued    = "QUEUED"
	RunRunning   = "RUNNING"
	RunSucceeded = "SUCCEEDED"
	RunFailed    = "FAILED"
	RunCancelled = "CANCELLED"
)

const (
	AuthToken = "token"
	AuthApp   = "app"
	AuthOAuth = "oauth"

	CapVerify     = "verify"
	CapRepoAccess = "repo-access"
	CapCommitPR   = "commit-pr"
	CapWebhook    = "webhook"
	CapCITrigger  = "ci-trigger"
	CapCIStatus   = "ci-status"

	PurposeRead        = "read"
	PurposeWriteBranch = "write-branch"
	PurposeOpenPR      = "open-pr"
	PurposeWebhook     = "webhook"
	PurposeCITrigger   = "ci-trigger"

	BranchPolicyPROnly = "pr-only"
	BranchPolicyDirect = "direct-allowed"

	OriginAPI    = "api"
	OriginLegacy = "legacy-import"

	KindProvider = "provider"
	KindJenkins  = "jenkins"
	KindWebhook  = "webhook"

	ProviderGeneric    = "generic-webhook"
	CredentialKeyToken = "token"
)

const (
	SchemeHMACPrefixed = "hmac-sha256-prefixed"
	SchemeHMACHex      = "hmac-sha256-hex"
	SchemeTokenHeader  = "token-header"
	SchemeBasicAuth    = "basic-auth"
	SchemeTimestamped  = "hmac-sha256-timestamped"
	SignaturePrefix    = "sha256="
	TimestampKey       = "t"
	SignatureKey       = "v1"
)

const (
	EndpointVerify     = "verify"
	EndpointScopes     = "scopes"
	EndpointRepository = "repository"
	EndpointBranch     = "branch"
	EndpointBranches   = "branches"
	EndpointContents   = "contents"
	EndpointChanges    = "changes"
	EndpointHooks      = "hooks"
	EndpointHook       = "hook"
	EndpointTrigger    = "trigger"
	EndpointRun        = "run"
	EndpointRuns       = "runs"
	EndpointProject    = "project"
	EndpointInstallTok = "installation_token"
	EndpointQueue      = "queue"
	EndpointBuild      = "build"
)

const (
	IDPrefixConnection = "scn_"
	IDPrefixRepository = "scr_"
	IDPrefixBinding    = "scb_"
	IDPrefixRun        = "scx_"

	AggregateConnection = "connection"
	AggregateRepository = "repository"
	AggregateBinding    = "ci_binding"
	AggregateRun        = "ci_run"
	AggregateChange     = "change"

	OperationPending = "PENDING"
	OperationDone    = "DONE"
	ExternalWebhook  = "webhook"
	ExternalRun      = "pipeline_run"
	OwnerRepository  = "repository"
	OwnerRun         = "ci_run"
	LedgerSeparator  = ":v:"

	eventPrefix            = FeatureName + ".audit."
	eventSuffix            = ".v1"
	EventConnectionAdded   = eventPrefix + "connection_registered" + eventSuffix
	EventConnectionChanged = eventPrefix + "connection_updated" + eventSuffix
	EventConnectionState   = eventPrefix + "connection_state_changed" + eventSuffix
	EventRepositoryAdded   = eventPrefix + "repository_registered" + eventSuffix
	EventRepositoryChanged = eventPrefix + "repository_state_changed" + eventSuffix
	EventWebhookRotated    = eventPrefix + "webhook_secret_rotated" + eventSuffix
	EventBindingAdded      = eventPrefix + "ci_binding_created" + eventSuffix
	EventRunQueued         = eventPrefix + "ci_run_queued" + eventSuffix
	EventRunChanged        = eventPrefix + "ci_run_state_changed" + eventSuffix
	EventChangeOpened      = eventPrefix + "change_opened" + eventSuffix
	EventWebhookReceived   = eventPrefix + "webhook_received" + eventSuffix
	EventWebhookRejected   = eventPrefix + "webhook_rejected" + eventSuffix

	OutcomeSuccess = "success"
	OutcomeDenied  = "denied"
	OutcomeFailure = "failure"

	WebhookAccepted  = "accepted"
	WebhookDuplicate = "duplicate"
	WebhookUnknown   = "unknown_event"
)

type Connection struct {
	ID             string
	PublicID       string
	TenantID       string
	Provider       string
	Name           string
	BaseURL        string
	AuthScheme     string
	CredentialRefs map[string]string
	CABundleRef    string
	Scopes         []string
	State          string
	StateReason    string
	Origin         string
	Version        int
	VerifiedAt     *Instant
	CreatedAt      Instant
	UpdatedAt      Instant
}

type Repository struct {
	ID                string
	PublicID          string
	TenantID          string
	ConnectionID      string
	Owner             string
	Name              string
	DefaultBranch     string
	ServiceRef        string
	Purposes          []string
	BranchPolicy      string
	ProtectedBranches []string
	State             string
	StateReason       string
	WebhookID         string
	WebhookSecretRef  string
	PrevSecretRef     string
	SecretRotatedAt   *Instant
	SecretGeneration  int
	Version           int
	CreatedAt         Instant
	UpdatedAt         Instant
}

type CIBinding struct {
	ID            string
	PublicID      string
	TenantID      string
	RepositoryID  string
	CISystem      string
	PipelineRef   string
	Endpoint      string
	CredentialRef string
	DefaultRef    string
	Version       int
	CreatedAt     Instant
}

type CIRun struct {
	ID             string
	PublicID       string
	TenantID       string
	BindingID      string
	RepositoryID   string
	Ref            string
	CommitSHA      string
	IdempotencyKey string
	ProviderRunID  string
	URL            string
	State          string
	Version        int
	CreatedAt      Instant
	UpdatedAt      Instant
	FinishedAt     *Instant
}

type Operation struct {
	ID            string
	TenantID      string
	Key           string
	IntegrationID string
	Ordinal       int
	ParamsDigest  string
	State         string
	Branch        string
	CommitSHA     string
	ResultURL     string
	Direct        bool
	CreatedAt     Instant
	UpdatedAt     Instant
}

type ExternalID struct {
	ID         string
	TenantID   string
	OwnerKind  string
	OwnerID    string
	System     string
	Kind       string
	ExternalID string
	CreatedAt  Instant
}

type InboxEntry struct {
	ID           string
	TenantID     string
	ConnectionID string
	RepositoryID string
	DeliveryID   string
	EventType    string
	Outcome      string
	ReceivedAt   Instant
}

type AuditPayload struct {
	Actor       string `json:"actor"`
	Provider    string `json:"provider,omitempty"`
	Resource    string `json:"resource,omitempty"`
	FromState   string `json:"from_state,omitempty"`
	ToState     string `json:"to_state,omitempty"`
	Outcome     string `json:"outcome"`
	Reason      string `json:"reason,omitempty"`
	CommitSHA   string `json:"commit_sha,omitempty"`
	ChangeURL   string `json:"change_url,omitempty"`
	DeliveryID  string `json:"delivery_id,omitempty"`
	EventType   string `json:"event_type,omitempty"`
	Repository  string `json:"repository,omitempty"`
	RunID       string `json:"run_id,omitempty"`
	CorrelateID string `json:"correlation_id,omitempty"`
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
	OccurredAt    Instant
}

type IdGenerator interface {
	NewID() (string, error)
}

type Clock interface {
	Now() Instant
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

func (systemClock) Now() Instant { return time.Now().UTC() }

func DefaultRuntime() Runtime { return Runtime{IDs: randomIDs{}, Clock: systemClock{}} }

func Seconds(n int) Span { return time.Duration(n) * time.Second }

func Millis(n int) Span { return time.Duration(n) * time.Millisecond }

func Days(n int) Span { return time.Duration(n) * secondsPerDay * time.Second }

type RunKey struct {
	TenantID string
	PublicID string
}

const (
	EndpointPipeline = "pipeline"
)
