/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR TYPES (V.3 role 04)

 1. Role:
    - Strictly typed request, state, stage result, and persistence contracts for deployment orchestration.
 2. Invariants:
    - dockerfile_path and context_dir are repository-root relative; repository_url/owner/name, commit_message, commit_author and build_duration_ms are caller-asserted and unverified; triggered_by is server-set.
    - Zero untyped containers; zero inline comments below this header.
*/
package contracts

import "time"

type RunStatus string

const (
	RunStatusPending       RunStatus = "PENDING"
	RunStatusCheckingGates RunStatus = "CHECKING_GATES"
	RunStatusProvisioning  RunStatus = "PROVISIONING"
	RunStatusDeploying     RunStatus = "DEPLOYING"
	RunStatusReady         RunStatus = "READY"
	RunStatusBlocked       RunStatus = "BLOCKED"
	RunStatusFailed        RunStatus = "FAILED"
)

type StageStatus string

const (
	StageStatusPassed  StageStatus = "PASSED"
	StageStatusBlocked StageStatus = "BLOCKED"
	StageStatusFailed  StageStatus = "FAILED"
	StageStatusQueued  StageStatus = "QUEUED"
	StageStatusRunning StageStatus = "RUNNING"
)

const (
	StageSourceFetch = "source_fetch"
	StageBuild       = "build"
	StageImageImport = "image_import"
	StageImageGate   = "image_gate"
	StageCIDispatch  = "ci_dispatch"
	StageCIBuild     = "ci_build"
	StageCIArtifact  = "ci_artifact"

	BuildProviderDocker        = "docker"
	BuildProviderGitHubActions = "github-actions"
	BuildOutcomeSucceeded      = "succeeded"
	BuildOutcomeFailed         = "failed"
	EventBuildCompleted        = "deployment.build.completed"
	EventBuildSchemaVersion    = "v1"
	EventVisibilityInternal    = "internal"
	MaxStageMessageLen         = 16384
	FullCommitSHALen           = 40
	MaxBuildNameLen            = 64
	ScanSkippedByPolicy        = "scan_skipped_by_policy"

	RuleBuildFailed   = "DO-BUILD-FAILED"
	RuleBuildArtifact = "DO-BUILD-ARTIFACT"
	RuleBuildTimeout  = "DO-BUILD-TIMEOUT"
	RuleBuildGate     = "DO-BUILD-IMAGE-GATE"
	CIStateRunning    = "running"
	CIStateSucceeded  = "succeeded"
	CIStateFailed     = "failed"
	MsgBuildDeadline  = "build did not finish within the build deadline"
	MsgBuildStalled   = "the build deadline passed while no worker was building this run"
	MsgBuildRequest   = "stored build request is unreadable"
	MsgBuildArtifact  = "ci image artifact is missing, malformed or from a registry that is not allowed"
	MsgBuildCIFailed  = "ci workflow run did not succeed"
	MsgBuildCIWaiting = "waiting for the ci workflow run"
	MsgBuildQueued    = "queued for the platform build worker"
	MsgBuildGate      = "image gate refused the built image"

	RuleBuildPrefix     = "DO-BUILD-"
	RuleBuildGateOff    = "DO-BUILD-IMAGE-GATE-OFF"
	RuleBuildClaimLost  = "DO-BUILD-CLAIM-LOST"
	RuleBuildTransient  = "DO-BUILD-TRANSIENT"
	RuleBuildProvenance = "DO-BUILD-PROVENANCE"
	MsgBuildGateOff     = "image gate is not configured, the built image cannot be admitted"
	MsgBuildClaimLost   = "build claim was lost to another worker, result not written"
	MsgBuildTransient   = "transient build error, the run is released for the next poll"
	MsgBuildProvenance  = "repository_owner, repository_name, repository_url, commit_message, commit_author and build_duration_ms are server-derived for server and ci builds and must not be sent"
	PointerRepoOwner    = "/repository_owner"
	PointerRepoName     = "/repository_name"
)

const (
	BuildModeLocal       = "local"
	BuildModeServer      = "server"
	BuildModeCI          = "ci"
	MaxDockerfilePathLen = 512
	RuleBuildModePremium = "DO-BUILD-MODE-PREMIUM"
	MaxRepositoryURLLen  = 512
	MaxCommitMessageLen  = 256
	MaxCommitAuthorLen   = 128
	RepositoryURLScheme  = "https"
	PathSeparator        = "/"
	ParentPathSegment    = ".."

	RuleBuildPath        = "DO-BUILD-PATH"
	RuleBuildMode        = "DO-BUILD-MODE"
	RuleBuildServerOff   = "DO-BUILD-SERVER-DISABLED"
	RuleBuildSource      = "DO-BUILD-SOURCE"
	RuleBuildName        = "DO-BUILD-NAME"
	PointerBuildSource   = "/commit_sha"
	PointerRepositoryID  = "/repository_id"
	PointerRef           = "/ref"
	PointerBuildTarget   = "/build_target"
	PointerComposeFile   = "/compose_file"
	PointerComposeSvc    = "/compose_service"
	RuleRepositoryURL    = "DO-REPOSITORY-URL"
	RuleCommitMeta       = "DO-COMMIT-META"
	RuleBuildDuration    = "DO-BUILD-DURATION"
	PointerDockerfile    = "/dockerfile_path"
	PointerContextDir    = "/context_dir"
	PointerBuildMode     = "/build_mode"
	PointerRepoURL       = "/repository_url"
	PointerCommitMessage = "/commit_message"
	PointerCommitAuthor  = "/commit_author"
	PointerBuildDuration = "/build_duration_ms"

	MsgBuildModePremium = "ci build mode is a premium feature and is not available yet"
	MsgBuildModeUnknown = "build_mode must be one of: local, server, ci"
	MsgBuildServerOff   = "server build mode is disabled on this platform: building your Dockerfile on the platform needs an administrator to enable build.server_enabled with a build.server_executor and build.image_repository_prefix; until then deploy with build_mode ci (a CI workflow builds the image) or deploy an image that is already built"
	MsgBuildSource      = "server and ci builds require repository_id, a full 40-hex commit_sha, dockerfile_path and context_dir"
	MsgBuildName        = "build_target, compose_file and compose_service must be short single-line names"
	MsgBuildPathInvalid = "dockerfile_path and context_dir must be relative paths inside the repository"
	MsgRepositoryURL    = "repository_url must be an https URL without credentials"
	MsgCommitMeta       = "commit_message must be a single line and commit_author must be bounded"
	MsgBuildDuration    = "build_duration_ms must be zero or positive"
)

type DeployRequest struct {
	Runtime           *RuntimeSpec `json:"-"`
	Recreate          bool         `json:"-"`
	TenantID          string       `json:"tenant_id"`
	ServiceName       string       `json:"service_name"`
	Namespace         string       `json:"namespace"`
	Environment       string       `json:"environment"`
	ImageRepository   string       `json:"image_repository"`
	ImageDigest       string       `json:"image_digest"`
	Port              int          `json:"port"`
	Replicas          int          `json:"replicas"`
	Strategy          string       `json:"strategy"`
	Wait              bool         `json:"wait"`
	SessionID         string       `json:"session_id,omitempty"`
	RepositoryID      string       `json:"repository_id,omitempty"`
	Ref               string       `json:"ref,omitempty"`
	CommitSHA         string       `json:"commit_sha,omitempty"`
	AgentID           string       `json:"agent_id,omitempty"`
	DelegatingSubject string       `json:"delegating_subject,omitempty"`
	DockerfilePath    string       `json:"dockerfile_path,omitempty"`
	BuildMode         string       `json:"build_mode,omitempty"`
	RepositoryOwner   string       `json:"repository_owner,omitempty"`
	RepositoryName    string       `json:"repository_name,omitempty"`
	ContextDir        string       `json:"context_dir,omitempty"`
	RepositoryURL     string       `json:"repository_url,omitempty"`
	CommitMessage     string       `json:"commit_message,omitempty"`
	CommitAuthor      string       `json:"commit_author,omitempty"`
	BuildDurationMs   int64        `json:"build_duration_ms,omitempty"`
	ComposeFile       string       `json:"compose_file,omitempty"`
	ComposeService    string       `json:"compose_service,omitempty"`
	BuildTarget       string       `json:"build_target,omitempty"`
	StrategyID        string       `json:"strategy_id,omitempty"`
	RunID             string       `json:"run_id,omitempty"`
	ClusterID         string       `json:"cluster_id,omitempty"`
	TriggeredBy       string       `json:"-"`

	RolledBackFromRunID string `json:"-"`
	RollbackReason      string `json:"-"`
}

type StrategyPlanRef struct {
	ID           string
	Name         string
	StrategyType string
	Strategy     string
	Replicas     int
}

type RollbackDeploymentRequest struct {
	Reason string `json:"reason"`
}

type Workload struct {
	Namespace    string `json:"namespace"`
	Name         string `json:"name"`
	Image        string `json:"image"`
	Desired      int32  `json:"desired"`
	Ready        int32  `json:"ready"`
	Managed      bool   `json:"managed"`
	RepositoryID string `json:"repository_id,omitempty"`
	Ref          string `json:"ref,omitempty"`
	CommitSHA    string `json:"commit_sha,omitempty"`
}

type NodeImage struct {
	Repository string `json:"repository"`
	Digest     string `json:"digest"`
}

type ImageList struct {
	Images []NodeImage `json:"images"`
}

type WorkloadInventory struct {
	Cluster   string     `json:"cluster"`
	Workloads []Workload `json:"workloads"`
	Truncated bool       `json:"truncated"`
	ScannedAt time.Time  `json:"scanned_at"`
}

type StageResult struct {
	Stage      string          `json:"stage"`
	Status     StageStatus     `json:"status"`
	Message    string          `json:"message,omitempty"`
	Reasons    []FailureReason `json:"reasons,omitempty"`
	DurationMs int64           `json:"duration_ms"`
	StartedAt  time.Time       `json:"started_at,omitzero"`
	FinishedAt time.Time       `json:"finished_at,omitzero"`
}

type BuildMeteringPayload struct {
	TenantID   string `json:"tenant_id"`
	RunID      string `json:"run_id"`
	BuildMode  string `json:"build_mode"`
	Provider   string `json:"provider"`
	DurationMs int64  `json:"duration_ms"`
	Outcome    string `json:"outcome"`
}

type BuildInput struct {
	Ref          string
	ServiceName  string
	TenantID     string
	RunID        string
	RepositoryID string
	CommitSHA    string
	Dockerfile   string
	ContextDir   string
	Target       string
	ImagePrefix  string
}

type BuiltImage struct {
	Repository string
	Digest     string
	Keep       *bool
}

type CIRunRef struct {
	RunID string
	URL   string
	State string
}

type DeploymentRun struct {
	ID              string    `json:"id"`
	TenantID        string    `json:"tenant_id"`
	ServiceName     string    `json:"service_name"`
	Namespace       string    `json:"namespace"`
	Environment     string    `json:"environment"`
	ImageRepository string    `json:"image_repository"`
	ImageDigest     string    `json:"image_digest"`
	Port            int       `json:"port"`
	Replicas        int       `json:"replicas"`
	Strategy        string    `json:"strategy"`
	DockerfilePath  string    `json:"dockerfile_path,omitempty"`
	BuildMode       string    `json:"build_mode"`
	RepositoryID    string    `json:"repository_id,omitempty"`
	RepositoryOwner string    `json:"repository_owner,omitempty"`
	RepositoryName  string    `json:"repository_name,omitempty"`
	Ref             string    `json:"ref,omitempty"`
	CommitSHA       string    `json:"commit_sha,omitempty"`
	ContextDir      string    `json:"context_dir,omitempty"`
	RepositoryURL   string    `json:"repository_url,omitempty"`
	CommitMessage   string    `json:"commit_message,omitempty"`
	CommitAuthor    string    `json:"commit_author,omitempty"`
	BuildDurationMs int64     `json:"build_duration_ms,omitempty"`
	ComposeFile     string    `json:"compose_file,omitempty"`
	ComposeService  string    `json:"compose_service,omitempty"`
	BuildTarget     string    `json:"build_target,omitempty"`
	BuildProvider   string    `json:"build_provider,omitempty"`
	CIRunID         string    `json:"ci_run_id,omitempty"`
	CIRunURL        string    `json:"ci_run_url,omitempty"`
	BuildStartedAt  time.Time `json:"build_started_at,omitzero"`
	BuildFinishedAt time.Time `json:"build_finished_at,omitzero"`
	BuildRequest    string    `json:"-"`
	BuildClaimedAt  time.Time `json:"-"`
	StrategyID      string    `json:"strategy_id,omitempty"`

	AppID           string          `json:"app_id,omitempty"`
	Pods            []DeploymentPod `json:"pods,omitempty"`
	PodsUnavailable bool            `json:"pods_unavailable,omitempty"`

	RolledBackFromRunID string `json:"rolled_back_from_run_id,omitempty"`
	RollbackReason      string `json:"rollback_reason,omitempty"`

	TriggeredBy   string        `json:"triggered_by,omitempty"`
	Status        RunStatus     `json:"status"`
	EndpointURL   string        `json:"endpoint_url,omitempty"`
	FailureReason string        `json:"failure_reason,omitempty"`
	Stages        []StageResult `json:"stages"`
	CreatedAt     time.Time     `json:"created_at"`
	UpdatedAt     time.Time     `json:"updated_at"`
}

func (r DeploymentRun) WithoutPersonalData() DeploymentRun {
	r.CommitAuthor, r.CommitMessage, r.TriggeredBy = "", "", ""
	return r
}

type StepResultRecord struct {
	ID           string `json:"id"`
	TenantID     string `json:"tenant_id"`
	StepKey      string `json:"step_key"`
	StepContract string `json:"step_contract"`
	OutcomeClass string `json:"outcome_class"`
	Reason       string `json:"reason"`
	Succeeded    bool   `json:"succeeded"`
	OutputJSON   []byte `json:"output_json"`
	FencingToken int64  `json:"fencing_token"`
}

type ProcessOutcomeRecord struct {
	ID          string        `json:"id"`
	TenantID    string        `json:"tenant_id"`
	ProcessID   string        `json:"process_id"`
	InstanceID  string        `json:"instance_id"`
	RunID       string        `json:"run_id"`
	Outcome     string        `json:"outcome"`
	Reason      string        `json:"reason"`
	EndpointURL string        `json:"endpoint_url"`
	Stages      []StageResult `json:"stages"`
	RecordedAt  time.Time     `json:"recorded_at"`
}

type OutboxEventRecord struct {
	ID            string    `json:"id"`
	TenantID      string    `json:"tenant_id"`
	AggregateID   string    `json:"aggregate_id"`
	EventType     string    `json:"event_type"`
	SchemaVersion string    `json:"schema_version"`
	Visibility    string    `json:"visibility"`
	PayloadJSON   []byte    `json:"payload_json"`
	OccurredAt    time.Time `json:"occurred_at"`
}

type WorkflowActivityPolicy struct {
	StepDeadline       time.Duration `json:"step_deadline,omitempty"`
	ProcessDeadline    time.Duration `json:"process_deadline,omitempty"`
	MaxAttempts        int32         `json:"max_attempts,omitempty"`
	InitialInterval    time.Duration `json:"initial_interval,omitempty"`
	BackoffCoefficient float64       `json:"backoff_coefficient,omitempty"`
	RetrySleep         time.Duration `json:"retry_sleep,omitempty"`
}

type DeployWorkflowInput struct {
	Run             DeploymentRun           `json:"run"`
	Request         DeployRequest           `json:"request"`
	HasIdentityGate bool                    `json:"has_identity_gate"`
	HasPostDeploy   bool                    `json:"has_post_deploy"`
	ProcessID       string                  `json:"process_id"`
	Actor           string                  `json:"actor"`
	Subject         string                  `json:"subject"`
	Policy          *WorkflowActivityPolicy `json:"policy,omitempty"`
}

type DeployWorkflowOutput struct {
	Run     DeploymentRun `json:"run"`
	Outcome string        `json:"outcome"`
	ErrKind string        `json:"err_kind,omitempty"`
	Reason  string        `json:"reason,omitempty"`
}

const SpanHandlerPrefix = "deployment-orchestrator."
