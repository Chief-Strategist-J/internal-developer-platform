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
	"encoding/binary"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"internal-developer-platform/src/shared/dockerfiles"
)

type Instant = time.Time

type Span = time.Duration

const (
	FeatureName          = "source-control-integration"
	IntegrationLocalGit  = FeatureName + "-local-git"
	SchemaVersion        = "v1"
	VisibilityEvents     = "integration"
	TraceparentHeader    = "traceparent"
	SpanServicePrefix    = FeatureName + ".service."
	SpanAPIPrefix        = FeatureName + ".api."
	SpanSchema           = FeatureName + ".schema.from_api"
	SpanAdapterPrefix    = FeatureName + ".adapter.github."
	SpanPortPrefix       = FeatureName + ".port."
	SpanRulesPrefix      = FeatureName + ".rules."
	SpanMachinePrefix    = FeatureName + ".machine."
	SpanCacheGet         = "cache.get tree"
	SpanReconcileItem    = FeatureName + ".lifecycle.ci_reconciler.item"
	EventStateTransition = "state.transition"
	EventCacheHit        = "cache.hit"
	EventCacheMiss       = "cache.miss"
	SpanRelayRun         = FeatureName + ".lifecycle.outbox_relay.run"
	SpanRelayEvent       = FeatureName + ".service.relay_event"
	SpanPollRun          = FeatureName + ".lifecycle.ci_reconciler.run"
	SpanProvider         = FeatureName + ".provider."
	SpanPublishPrefix    = "publish "
	SpanGitExecPrefix    = FeatureName + ".gitexec."
	SpanGitExecStatus    = SpanGitExecPrefix + "status"
	SpanDNSLookup        = FeatureName + ".netguard.dns_lookup"
	idBytes              = 16
	secondsPerDay        = 86400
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
	IDPrefixWorkspace  = "scw_"
	IDPrefixJob        = "scj_"
	IDPrefixLog        = "scl_"

	AggregateConnection = "connection"
	AggregateRepository = "repository"
	AggregateBinding    = "ci_binding"
	AggregateRun        = "ci_run"
	AggregateChange     = "change"
	AggregateWorkspace  = "local_workspace"
	AggregateJob        = "execution_job"
	AggregateWebhook    = "webhook_inbox"

	OperationPending        = "PENDING"
	OperationDone           = "DONE"
	OperationFailed         = "failed"
	OperationPendingConfirm = "pending_confirmation"
	ExternalWebhook         = "webhook"
	ExternalRun             = "pipeline_run"
	OwnerRepository         = "repository"
	OwnerRun                = "ci_run"
	LedgerSeparator         = ":v:"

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
	Version        int64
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
	Version           int64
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
	Version       int64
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
	Version        int64
	CreatedAt      Instant
	UpdatedAt      Instant
	FinishedAt     *Instant
	History        json.RawMessage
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
	ID             string
	TenantID       string
	ConnectionID   string
	RepositoryID   string
	DeliveryID     string
	EventType      string
	Outcome        string
	Event          WebhookEvent
	Traceparent    string
	ReceivedAt     Instant
	ProcessedAt    *Instant
	Attempts       int
	DeadLetteredAt *Instant
	LastError      string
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
	var buf [idBytes]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", err
	}
	ms := uint64(time.Now().UnixMilli())
	var ts [8]byte
	binary.BigEndian.PutUint64(ts[:], ms)
	copy(buf[0:6], ts[2:8])
	buf[6] = (buf[6] & 0x0f) | 0x70
	buf[8] = (buf[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", buf[0:4], buf[4:6], buf[6:8], buf[8:10], buf[10:16]), nil
}

type systemClock struct{}

func (systemClock) Now() Instant { return time.Now().UTC() }

func DefaultRuntime() Runtime { return Runtime{IDs: randomIDs{}, Clock: systemClock{}} }

func Seconds(n int) Span { return time.Duration(n) * time.Second }

func Millis(n int) Span { return time.Duration(n) * time.Millisecond }

func Days(n int) Span { return time.Duration(n) * secondsPerDay * time.Second }

func ParseWebhookTime(raw string) (Instant, bool) {
	if unixSec, err := strconv.ParseInt(raw, 10, 64); err == nil {
		return time.Unix(unixSec, 0).UTC(), true
	}
	if ts, err := time.Parse(time.RFC3339, raw); err == nil {
		return ts.UTC(), true
	}
	if ts, err := time.Parse(time.RFC1123, raw); err == nil {
		return ts.UTC(), true
	}
	if ts, err := time.Parse(time.RFC1123Z, raw); err == nil {
		return ts.UTC(), true
	}
	return Instant{}, false
}

type RunKey struct {
	TenantID string
	PublicID string
}

const (
	EndpointPipeline         = "pipeline"
	EndpointOrgs             = "orgs"
	EndpointAppInstallations = "app_installations"
	EndpointInstallRepos     = "installation_repos"
	EndpointOrgRepos         = "org_repos"
	EndpointUserRepos        = "user_repos"
	EndpointRepoBranches     = "repo_branches"
	EndpointRepoBranch       = "repo_branch"
	EndpointBranchProtection = "branch_protection"
	EndpointCommits          = "commits"
	EndpointCompare          = "compare"

	OpListOrgs                  = "list_orgs"
	OpListRemoteRepos           = "list_remote_repos"
	OpSyncRepositories          = "sync_repositories"
	OpListBranches              = "list_branches"
	OpGetBranch                 = "get_branch"
	OpListCommits               = "list_commits"
	OpCompareRefs               = "compare_refs"
	OpGetProtection             = "get_branch_protection"
	OpExchangeOAuth             = "exchange_oauth"
	OpProcessInbox              = "process_webhook_inbox"
	ExternalInstall             = "github_installation"
	ExternalGitHubRepo          = "github_repository"
	OwnerConnection             = "connection"
	SpanInboxRun                = FeatureName + ".lifecycle.webhook_inbox.run"
	EventRepoSynced             = eventPrefix + "repositories_synced" + eventSuffix
	EventOAuthExchanged         = eventPrefix + "oauth_exchanged" + eventSuffix
	EventWorkflowDispatched     = eventPrefix + "workflow_dispatched" + eventSuffix
	EventWorkflowRunRerun       = eventPrefix + "workflow_run_rerun" + eventSuffix
	EventWorkflowRunFailedRerun = eventPrefix + "workflow_run_failed_jobs_rerun" + eventSuffix
	EventWorkflowRunCancelled   = eventPrefix + "workflow_run_cancelled" + eventSuffix
	OpGetCommit                 = "get_commit"
	OpListCommitFiles           = "list_commit_files"
	OpListDockerfiles           = "list_dockerfiles"
	OpGetCommitDiff             = "get_commit_diff"
	OpListCommitWorkflows       = "list_commit_workflows"
	OpListCommitPRs             = "list_commit_prs"
	OpListWorkflows             = "list_workflows"
	OpListWorkflowRuns          = "list_workflow_runs"
	OpGetWorkflowRun            = "get_workflow_run"
	OpListRunJobs               = "list_workflow_run_jobs"
	OpGetRunLogs                = "get_workflow_run_logs"
	OpListRunArtifacts          = "list_workflow_run_artifacts"
	OpDispatchWorkflow          = "dispatch_workflow"
	OpRerunWorkflow             = "rerun_workflow"
	OpRerunFailedJobs           = "rerun_failed_jobs"
	OpCancelWorkflowRun         = "cancel_workflow_run"
	OpLocalGitEnqueue           = "local_git_enqueue"
	OpLocalGitStatus            = "local_git_status"
	OpLocalGitListJobs          = "local_git_list_jobs"
	OpLocalGitGetJob            = "local_git_get_job"
	OpLocalGitWorkerRun         = "local_git_worker_run"
	OpListWebhookDLQ            = "list_webhook_dlq"
	OpReplayWebhookDLQ          = "replay_webhook_dlq"
	SpanLocalGitWorker          = FeatureName + ".lifecycle.local_git_worker.run"
	SpanLocalGitJobRun          = FeatureName + ".lifecycle.local_git_job.run"
	SpanWebhookInboxItem        = FeatureName + ".lifecycle.webhook_inbox.process"
	EventLocalGitJobQueued      = eventPrefix + "local_git_job_queued" + eventSuffix
	EventLocalGitJobCompleted   = eventPrefix + "local_git_job_completed" + eventSuffix
	EventLocalGitJobFailed      = eventPrefix + "local_git_job_failed" + eventSuffix
	EventWebhookDeadLettered    = eventPrefix + "webhook_dead_lettered" + eventSuffix
	EventWebhookReplayed        = eventPrefix + "webhook_replayed" + eventSuffix
	EventPushObserved           = eventPrefix + "push_observed" + eventSuffix
	EventRefCreated             = eventPrefix + "ref_created" + eventSuffix
	EventRefDeleted             = eventPrefix + "ref_deleted" + eventSuffix
	EventPullRequestObserved    = eventPrefix + "pull_request_observed" + eventSuffix
	EventInstallationChanged    = eventPrefix + "installation_changed" + eventSuffix
)

type Organization struct {
	Login       string `json:"login"`
	ID          string `json:"id"`
	Description string `json:"description,omitempty"`
	AvatarURL   string `json:"avatarUrl,omitempty"`
}

type RemoteRepository struct {
	Owner         string   `json:"owner"`
	Name          string   `json:"name"`
	FullName      string   `json:"fullName"`
	DefaultBranch string   `json:"defaultBranch"`
	Private       bool     `json:"private"`
	HTMLURL       string   `json:"htmlUrl,omitempty"`
	Capabilities  []string `json:"-"`
}

type SkippedRepositories map[string][]string

func (s SkippedRepositories) Warnings() []string {
	var out []string
	for _, reason := range slices.Sorted(maps.Keys(s)) {
		out = append(out, "skipped ("+reason+"): "+strings.Join(s[reason], ", "))
	}
	return out
}

type BranchDetail struct {
	Name      string `json:"name"`
	CommitSHA string `json:"commitSha"`
	Protected bool   `json:"protected"`
	IsDefault bool   `json:"isDefault"`
}

type CommitSummary struct {
	SHA        string `json:"sha"`
	Message    string `json:"message"`
	AuthorName string `json:"authorName"`
	AuthoredAt string `json:"authoredAt"`
	HTMLURL    string `json:"htmlUrl,omitempty"`
}

type CompareResult struct {
	Status       string          `json:"status"`
	AheadBy      int             `json:"aheadBy"`
	BehindBy     int             `json:"behindBy"`
	TotalCommits int             `json:"totalCommits"`
	HTMLURL      string          `json:"htmlUrl,omitempty"`
	Commits      []CommitSummary `json:"commits"`
}

type BranchProtection struct {
	Branch                 string   `json:"branch"`
	EnforceAdmins          bool     `json:"enforceAdmins"`
	RequiredApprovals      int      `json:"requiredApprovals"`
	RequireCodeOwnerReview bool     `json:"requireCodeOwnerReview"`
	RequiredStatusChecks   []string `json:"requiredStatusChecks"`
	AllowForcePushes       bool     `json:"allowForcePushes"`
	AllowDeletions         bool     `json:"allowDeletions"`
}

type OAuthExchangeResult struct {
	Provider      string `json:"provider"`
	Login         string `json:"login"`
	CredentialRef string `json:"credentialRef"`
}

type CommitStats struct {
	Additions int `json:"additions"`
	Deletions int `json:"deletions"`
	Total     int `json:"total"`
}

const (
	DockerfileBaseName = dockerfiles.BaseName
	DockerfileRootDir  = "."
	TreeEntryTypeBlob  = "blob"
	TreeEntryTypeTree  = "tree"
)

const (
	DockerfileMaxBytes     = 65536
	DockerfileFieldMaxLen  = 512
	ServiceNameMaxLen      = 63
	ServiceNameSeparator   = "-"
	MinPortNumber          = 1
	MaxPortNumber          = 65535
	ContentsTypeFile       = "file"
	ContentsEncodingBase64 = "base64"
	OpInspectDockerfile    = "inspect_dockerfile"
	PathSeparatorSlash     = dockerfiles.PathSeparator
)

const (
	ComposeMaxDepth        = 32
	ComposeMaxAliases      = 16
	ComposeMaxNodes        = 20000
	CustomTagPrefix        = "!"
	StandardTagPrefix      = "!!"
	ComposeMaxBytes        = 65536
	MaxComposeFiles        = 20
	MaxComposeServices     = 64
	ServiceQueryMaxLen     = 64
	OpListServices         = "list_services"
	ServiceKindCompose     = "compose"
	ServiceKindDockerfile  = "dockerfile"
	ServiceKindImage       = "image"
	ComposeParseErrorMsg   = "invalid compose YAML"
	ComposeReadErrorMsg    = "compose file could not be read"
	WarnExtendsNotResolved = "extends not resolved"
	WarnIncludeNotResolved = "include not resolved"
	WarnBuildEscapesRepo   = "build path escapes the repository"
	WarnBuildRemoteContext = "remote build context is not supported"
	WarnFileTruncated      = "compose file exceeds the read bound"
	WarnTooManyServices    = "service list truncated at the declared bound"
	WarnAlsoDefinedIn      = "also defined in "
	ComposeStemPlain       = "compose"
	ComposeStemDocker      = "docker-compose"
	ComposeExtYML          = ".yml"
	ComposeExtYAML         = ".yaml"
	DockerfileDefaultName  = DockerfileBaseName
	RemoteContextMarker    = "://"
	RemoteContextGitPrefix = "git@"
)

const (
	TreeMaxDepth           = 20
	TreeMaxRequests        = 60
	TreeMaxEntries         = 50000
	TreeWalkTimeoutSeconds = 25
	TreeMaxWarnings        = 10
	WarnTreeStopped        = "tree walk stopped: "
	WarnTreeSkipped        = "skipped path: "
	WarnTreeDirTruncated   = "directory listing truncated: "
	TreeStopRequests       = "request bound reached"
	TreeStopEntries        = "entry bound reached"
	TreeStopDeadline       = "deadline reached"
	TreeStopUpstream       = "provider rate limit or error"
)

const (
	ComposeReadConcurrency    = 4
	ComposeMaxServiceWarnings = 10
	WarnServiceUnparsed       = "service could not be parsed: "
	WarnComposeReadFailed     = "some compose files could not be read"
	WarnComposeFilesSkipped   = "compose files beyond the declared bound were skipped"
	TreeCacheMaxEntries       = 64
	TreeCacheCommitTTLSeconds = 300
	TreeCacheBranchTTLSeconds = 5
)

type DiscoveryMeta struct {
	Partial  bool
	Warnings []string
}

type TreeListing struct {
	Paths []string
	DiscoveryMeta
}

type ComposePort struct {
	Target    int
	Published int
}

type ComposeService struct {
	Name           string
	Image          string
	Target         string
	ContextDir     string
	DockerfilePath string
	HasBuild       bool
	Ports          []ComposePort
	DependsOn      []string
	Profiles       []string
	EnvNames       []string
	HasHealthcheck bool
	Warnings       []string
}

type ComposeFile struct {
	Path       string
	IsOverride bool
	Services   []ComposeService
	Warnings   []string
	ParseError string
}

type ServiceEntry struct {
	Name           string   `json:"name"`
	Kind           string   `json:"kind"`
	ComposeFile    string   `json:"composeFile"`
	DockerfilePath string   `json:"dockerfilePath"`
	ContextDir     string   `json:"contextDir"`
	BuildTarget    string   `json:"buildTarget"`
	Image          string   `json:"image"`
	Ports          []int    `json:"ports"`
	DependsOn      []string `json:"dependsOn"`
	Profiles       []string `json:"profiles"`
	IsOverride     bool     `json:"isOverride"`
	Buildable      bool     `json:"buildable"`
	Warnings       []string `json:"warnings"`
}

type DockerfileEntry struct {
	Path                 string `json:"path"`
	FileName             string `json:"fileName"`
	ContextDir           string `json:"contextDir"`
	SuggestedServiceName string `json:"suggestedServiceName"`
}

type DockerfileDetail struct {
	Path                 string   `json:"path"`
	FileName             string   `json:"fileName"`
	ContextDir           string   `json:"contextDir"`
	SuggestedServiceName string   `json:"suggestedServiceName"`
	Stages               int      `json:"stages"`
	BaseImages           []string `json:"baseImages"`
	ExposedPorts         []int    `json:"exposedPorts"`
	Entrypoint           string   `json:"entrypoint"`
	Cmd                  string   `json:"cmd"`
	User                 string   `json:"user"`
	Workdir              string   `json:"workdir"`
	Truncated            bool     `json:"truncated"`
}

type FileContent struct {
	Data []byte
	Size int
}

type CommitFile struct {
	SHA       string `json:"sha"`
	Filename  string `json:"filename"`
	Status    string `json:"status"`
	Additions int    `json:"additions"`
	Deletions int    `json:"deletions"`
	Changes   int    `json:"changes"`
	Patch     string `json:"patch,omitempty"`
}

type CommitDetail struct {
	SHA        string       `json:"sha"`
	Message    string       `json:"message"`
	AuthorName string       `json:"authorName"`
	AuthoredAt string       `json:"authoredAt"`
	HTMLURL    string       `json:"htmlUrl,omitempty"`
	Parents    []string     `json:"parents"`
	Stats      CommitStats  `json:"stats"`
	Files      []CommitFile `json:"files,omitempty"`
}

type CommitDiff struct {
	SHA  string `json:"sha"`
	Diff string `json:"diff"`
}

type CommitPullRequest struct {
	ID       string `json:"id"`
	Number   int    `json:"number"`
	Title    string `json:"title"`
	State    string `json:"state"`
	HTMLURL  string `json:"htmlUrl,omitempty"`
	Draft    bool   `json:"draft"`
	MergedAt string `json:"mergedAt,omitempty"`
	HeadRef  string `json:"headRef"`
	HeadSHA  string `json:"headSha"`
	BaseRef  string `json:"baseRef"`
	BaseSHA  string `json:"baseSha"`
}

type Workflow struct {
	WorkflowID string `json:"workflowId"`
	Name       string `json:"name"`
	Path       string `json:"path"`
	State      string `json:"state"`
	HTMLURL    string `json:"htmlUrl,omitempty"`
	CreatedAt  string `json:"createdAt,omitempty"`
	UpdatedAt  string `json:"updatedAt,omitempty"`
}

type WorkflowRunDetail struct {
	RunID      string `json:"runId"`
	WorkflowID string `json:"workflowId"`
	Name       string `json:"name,omitempty"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion,omitempty"`
	Event      string `json:"event,omitempty"`
	HeadBranch string `json:"headBranch,omitempty"`
	HeadSHA    string `json:"headSha"`
	RunNumber  string `json:"runNumber"`
	RunAttempt int    `json:"runAttempt"`
	Actor      string `json:"actor,omitempty"`
	HTMLURL    string `json:"htmlUrl,omitempty"`
	CreatedAt  string `json:"createdAt,omitempty"`
	UpdatedAt  string `json:"updatedAt,omitempty"`
}

type WorkflowJobStep struct {
	Name        string `json:"name"`
	Status      string `json:"status"`
	Conclusion  string `json:"conclusion,omitempty"`
	Number      int    `json:"number"`
	StartedAt   string `json:"startedAt,omitempty"`
	CompletedAt string `json:"completedAt,omitempty"`
}

type WorkflowJob struct {
	JobID       string            `json:"jobId"`
	RunID       string            `json:"runId"`
	Name        string            `json:"name"`
	Status      string            `json:"status"`
	Conclusion  string            `json:"conclusion,omitempty"`
	HTMLURL     string            `json:"htmlUrl,omitempty"`
	RunnerName  string            `json:"runnerName,omitempty"`
	StartedAt   string            `json:"startedAt,omitempty"`
	CompletedAt string            `json:"completedAt,omitempty"`
	Steps       []WorkflowJobStep `json:"steps"`
}

type WorkflowArtifact struct {
	ArtifactID  string `json:"artifactId"`
	Name        string `json:"name"`
	SizeInBytes string `json:"sizeInBytes"`
	Expired     bool   `json:"expired"`
	CreatedAt   string `json:"createdAt,omitempty"`
	ExpiresAt   string `json:"expiresAt,omitempty"`
}

type WorkflowLogEntry struct {
	Name    string `json:"name"`
	Content string `json:"content"`
}

type WorkflowLogsResult struct {
	RunID     string             `json:"runId"`
	JobID     string             `json:"jobId,omitempty"`
	Truncated bool               `json:"truncated"`
	Entries   []WorkflowLogEntry `json:"entries"`
}

type ActionOutcome struct {
	Status      string `json:"status"`
	OperationID string `json:"operationId"`
	WorkflowID  string `json:"workflowId,omitempty"`
	RunID       string `json:"runId,omitempty"`
	Ref         string `json:"ref,omitempty"`
	Replayed    bool   `json:"replayed,omitempty"`
}

const (
	WorkspaceReady   = "READY"
	WorkspaceLocked  = "LOCKED"
	WorkspaceFailed  = "FAILED"
	WorkspaceCleaned = "CLEANED"

	JobQueued    = "QUEUED"
	JobRunning   = "RUNNING"
	JobSucceeded = "SUCCEEDED"
	JobFailed    = "FAILED"
	JobCancelled = "CANCELLED"

	LocalOpClone    = "clone"
	LocalOpFetch    = "fetch"
	LocalOpCheckout = "checkout"
	LocalOpPull     = "pull"
	LocalOpCommit   = "commit"
	LocalOpPush     = "push"
	LocalOpCompare  = "compare"

	StreamStdout = "stdout"
	StreamStderr = "stderr"
	StreamSystem = "system"
)

type LocalWorkspace struct {
	ID             string
	PublicID       string
	TenantID       string
	RepositoryID   string
	OwnerSubjectID string
	RelPath        string
	CurrentBranch  string
	HeadSHA        string
	State          string
	StateReason    string
	LastUsedAt     *Instant
	Version        int64
	CreatedAt      Instant
	UpdatedAt      Instant
}

type LocalGitFileWrite struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

type LocalGitParams struct {
	Branch       string              `json:"branch,omitempty"`
	BaseBranch   string              `json:"baseBranch,omitempty"`
	HeadBranch   string              `json:"headBranch,omitempty"`
	CreateBranch bool                `json:"createBranch,omitempty"`
	Files        []LocalGitFileWrite `json:"files,omitempty"`
	Message      string              `json:"message,omitempty"`
}

type LocalGitResult struct {
	Branch       string `json:"branch,omitempty"`
	CommitSHA    string `json:"commitSha,omitempty"`
	BaseRef      string `json:"baseRef,omitempty"`
	HeadRef      string `json:"headRef,omitempty"`
	Patch        string `json:"patch,omitempty"`
	FilesChanged int    `json:"filesChanged,omitempty"`
}

type ExecutionJob struct {
	ID             string
	PublicID       string
	TenantID       string
	WorkspaceID    string
	RepositoryID   string
	ActorSubjectID string
	Operation      string
	Status         string
	IdempotencyKey string
	ParamsDigest   string
	Params         LocalGitParams
	Result         LocalGitResult
	ErrorCode      string
	ErrorMessage   string
	Traceparent    string
	Version        int64
	CreatedAt      Instant
	UpdatedAt      Instant
	StartedAt      *Instant
	FinishedAt     *Instant
}

type ExecutionLog struct {
	ID        string  `json:"-"`
	PublicID  string  `json:"logId"`
	TenantID  string  `json:"-"`
	JobID     string  `json:"jobId"`
	Seq       int     `json:"seq"`
	Stream    string  `json:"stream"`
	Chunk     string  `json:"chunk"`
	CreatedAt Instant `json:"createdAt"`
}

type LocalGitStatus struct {
	WorkspaceID  string   `json:"workspaceId"`
	RepositoryID string   `json:"repositoryId"`
	State        string   `json:"state"`
	Branch       string   `json:"branch"`
	HeadSHA      string   `json:"headSha"`
	Clean        bool     `json:"clean"`
	Modified     []string `json:"modified"`
	Untracked    []string `json:"untracked"`
	Staged       []string `json:"staged"`
	CurrentJobID string   `json:"currentJobId,omitempty"`
}

type LocalGitJobView struct {
	JobID        string         `json:"jobId"`
	WorkspaceID  string         `json:"workspaceId"`
	RepositoryID string         `json:"repositoryId"`
	Operation    string         `json:"operation"`
	Status       string         `json:"status"`
	Params       LocalGitParams `json:"params,omitempty"`
	Result       LocalGitResult `json:"result,omitempty"`
	ErrorCode    string         `json:"errorCode,omitempty"`
	ErrorMessage string         `json:"errorMessage,omitempty"`
	OperationID  string         `json:"operationId,omitempty"`
	Replayed     bool           `json:"replayed,omitempty"`
	Version      int64          `json:"version"`
	CreatedAt    Instant        `json:"createdAt"`
	UpdatedAt    Instant        `json:"updatedAt"`
	StartedAt    *Instant       `json:"startedAt,omitempty"`
	FinishedAt   *Instant       `json:"finishedAt,omitempty"`
}

type LocalGitJobDetail struct {
	Job  LocalGitJobView `json:"job"`
	Logs []ExecutionLog  `json:"logs"`
}

type DeadLetterItem struct {
	ID             string   `json:"id"`
	ConnectionID   string   `json:"connectionId"`
	RepositoryID   string   `json:"repositoryId"`
	DeliveryID     string   `json:"deliveryId"`
	EventType      string   `json:"eventType"`
	Outcome        string   `json:"outcome"`
	Attempts       int      `json:"attempts"`
	LastError      string   `json:"lastError"`
	ReceivedAt     Instant  `json:"receivedAt"`
	DeadLetteredAt *Instant `json:"deadLetteredAt,omitempty"`
}
