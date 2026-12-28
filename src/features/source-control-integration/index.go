/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL INTEGRATION PUBLIC SURFACE (V.3 role 13, X-05)

 1. Role:
    - Exports only SourceControlModule, BuildModule, the SourceControl capability, typed contracts, and cross-module port interfaces.
 2. Invariants:
    - Only src/app/ and composition roots may import this package; internal/ packages stay encapsulated.
    - Zero inline comments below this header.
*/
package sourcecontrolintegration

import (
	"context"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
	"internal-developer-platform/src/features/source-control-integration/internal/infrastructure/ports"
	"internal-developer-platform/src/features/source-control-integration/internal/service"
)

var _ SourceBuild = (*service.SourceControlService)(nil)

type (
	Config                       = contracts.Config
	ProviderSpec                 = contracts.ProviderSpec
	CISpec                       = contracts.CISpec
	LegacyGit                    = contracts.LegacyGit
	Credential                   = contracts.Credential
	OutboxEvent                  = contracts.OutboxEvent
	EventHeaders                 = contracts.EventHeaders
	AuditPayload                 = contracts.AuditPayload
	WebhookEvent                 = contracts.WebhookEvent
	SecretStore                  = ports.SecretStore
	EventPublisher               = ports.EventPublisher
	ChangeNotifier               = ports.ChangeNotifier
	Connection                   = contracts.Connection
	Repository                   = contracts.Repository
	CIBinding                    = contracts.CIBinding
	CIRun                        = contracts.CIRun
	Ref                          = contracts.Ref
	RegisterConnection           = contracts.RegisterConnection
	UpdateConnection             = contracts.UpdateConnection
	RegisterRepository           = contracts.RegisterRepository
	CreateBinding                = contracts.CreateBinding
	TriggerRun                   = contracts.TriggerRun
	ChangeCommand                = contracts.ChangeCommand
	ChangeOutcome                = contracts.ChangeOutcome
	WebhookDelivery              = contracts.WebhookDelivery
	WebhookResult                = contracts.WebhookResult
	ListQuery                    = contracts.ListQuery
	DetectedRepository           = contracts.DetectedRepository
	ExchangeOAuthCommand         = contracts.ExchangeOAuthCommand
	OAuthExchangeResult          = contracts.OAuthExchangeResult
	Organization                 = contracts.Organization
	RemoteRepository             = contracts.RemoteRepository
	ExplorerPage                 = contracts.ExplorerPage
	SyncRepositoriesCommand      = contracts.SyncRepositoriesCommand
	SkippedRepositories          = contracts.SkippedRepositories
	BranchQuery                  = contracts.BranchQuery
	BranchDetail                 = contracts.BranchDetail
	CommitQuery                  = contracts.CommitQuery
	CommitSummary                = contracts.CommitSummary
	CompareQuery                 = contracts.CompareQuery
	CompareResult                = contracts.CompareResult
	BranchProtection             = contracts.BranchProtection
	CommitRefQuery               = contracts.CommitRefQuery
	DockerfileQuery              = contracts.DockerfileQuery
	DockerfileEntry              = contracts.DockerfileEntry
	DockerfileDetail             = contracts.DockerfileDetail
	DiscoveryMeta                = contracts.DiscoveryMeta
	ServicesQuery                = contracts.ServicesQuery
	ServiceEntry                 = contracts.ServiceEntry
	DockerfileInspectQuery       = contracts.DockerfileInspectQuery
	CommitStats                  = contracts.CommitStats
	CommitFile                   = contracts.CommitFile
	CommitDetail                 = contracts.CommitDetail
	CommitDiff                   = contracts.CommitDiff
	CommitPullRequest            = contracts.CommitPullRequest
	WorkflowListQuery            = contracts.WorkflowListQuery
	Workflow                     = contracts.Workflow
	WorkflowRunListQuery         = contracts.WorkflowRunListQuery
	WorkflowRunQuery             = contracts.WorkflowRunQuery
	WorkflowRunDetail            = contracts.WorkflowRunDetail
	WorkflowJobStep              = contracts.WorkflowJobStep
	WorkflowJob                  = contracts.WorkflowJob
	WorkflowArtifact             = contracts.WorkflowArtifact
	WorkflowLogQuery             = contracts.WorkflowLogQuery
	WorkflowLogEntry             = contracts.WorkflowLogEntry
	WorkflowLogsResult           = contracts.WorkflowLogsResult
	DispatchWorkflowCommand      = contracts.DispatchWorkflowCommand
	WorkflowRunActionCommand     = contracts.WorkflowRunActionCommand
	ActionOutcome                = contracts.ActionOutcome
	LocalWorkspace               = contracts.LocalWorkspace
	LocalGitFileWrite            = contracts.LocalGitFileWrite
	LocalGitParams               = contracts.LocalGitParams
	LocalGitResult               = contracts.LocalGitResult
	ExecutionJob                 = contracts.ExecutionJob
	ExecutionLog                 = contracts.ExecutionLog
	LocalGitStatus               = contracts.LocalGitStatus
	LocalGitJobView              = contracts.LocalGitJobView
	LocalGitJobDetail            = contracts.LocalGitJobDetail
	LocalGitCommand              = contracts.LocalGitCommand
	LocalGitStatusQuery          = contracts.LocalGitStatusQuery
	LocalGitJobQuery             = contracts.LocalGitJobQuery
	DeadLetterItem               = contracts.DeadLetterItem
	ReplayWebhookCommand         = contracts.ReplayWebhookCommand
	BuildArchiveQuery            = contracts.BuildArchiveQuery
	BuildArtifactQuery           = contracts.BuildArtifactQuery
	BuildWorkflowProposalCommand = contracts.BuildWorkflowProposalCommand
	BuildWorkflowProposal        = contracts.BuildWorkflowProposal
)

const (
	CredentialKeyToken = contracts.CredentialKeyToken
	PurposeWriteBranch = contracts.PurposeWriteBranch
	RepositoryActive   = contracts.RepositoryActive
)

func NewCredential(raw string) Credential {
	return contracts.NewCredential(raw)
}

type SourceControl interface {
	Providers() []ProviderSpec
	CISystems() []CISpec
	Detect(tenantID, rawURL string) (DetectedRepository, error)
	RegisterConnection(ctx context.Context, cmd RegisterConnection) (Connection, error)
	GetConnection(ctx context.Context, ref Ref) (Connection, error)
	ListConnections(ctx context.Context, q ListQuery) ([]Connection, error)
	UpdateConnection(ctx context.Context, cmd UpdateConnection) (Connection, error)
	VerifyConnection(ctx context.Context, ref Ref) (Connection, error)
	SuspendConnection(ctx context.Context, ref Ref) (Connection, error)
	ResumeConnection(ctx context.Context, ref Ref) (Connection, error)
	RevokeConnection(ctx context.Context, ref Ref) (Connection, error)
	RegisterRepository(ctx context.Context, cmd RegisterRepository) (Repository, error)
	GetRepository(ctx context.Context, ref Ref) (Repository, error)
	ListRepositories(ctx context.Context, q ListQuery) ([]Repository, error)
	DeleteRepository(ctx context.Context, ref Ref) error
	RotateWebhookSecret(ctx context.Context, ref Ref) (Repository, error)
	CreateBinding(ctx context.Context, cmd CreateBinding) (CIBinding, error)
	ListBindings(ctx context.Context, q ListQuery) ([]CIBinding, error)
	TriggerRun(ctx context.Context, cmd TriggerRun) (CIRun, error)
	ListRuns(ctx context.Context, q ListQuery) ([]CIRun, error)
	GetRun(ctx context.Context, ref Ref) (CIRun, error)
	CommitChange(ctx context.Context, cmd ChangeCommand) (ChangeOutcome, error)
	ExchangeGitHubOAuth(ctx context.Context, cmd ExchangeOAuthCommand) (OAuthExchangeResult, error)
	ListOrganizations(ctx context.Context, ref Ref) ([]Organization, error)
	ListRemoteRepositories(ctx context.Context, ref Ref, org string, page ExplorerPage) ([]RemoteRepository, error)
	SyncRepositories(ctx context.Context, cmd SyncRepositoriesCommand) ([]Repository, SkippedRepositories, error)
	ListBranches(ctx context.Context, q BranchQuery) ([]BranchDetail, error)
	GetBranch(ctx context.Context, q BranchQuery) (BranchDetail, error)
	ListCommits(ctx context.Context, q CommitQuery) ([]CommitSummary, error)
	GetCommit(ctx context.Context, q CommitRefQuery) (CommitDetail, error)
	ListCommitFiles(ctx context.Context, q CommitRefQuery) ([]CommitFile, error)
	ListDockerfiles(ctx context.Context, q DockerfileQuery) ([]DockerfileEntry, DiscoveryMeta, error)
	InspectDockerfile(ctx context.Context, q DockerfileInspectQuery) (DockerfileDetail, error)
	ListServices(ctx context.Context, q ServicesQuery) ([]ServiceEntry, DiscoveryMeta, error)
	GetCommitDiff(ctx context.Context, q CommitRefQuery) (CommitDiff, error)
	ListCommitWorkflowRuns(ctx context.Context, q CommitRefQuery) ([]WorkflowRunDetail, error)
	ListCommitPullRequests(ctx context.Context, q CommitRefQuery) ([]CommitPullRequest, error)
	CompareRefs(ctx context.Context, q CompareQuery) (CompareResult, error)
	GetBranchProtection(ctx context.Context, q BranchQuery) (BranchProtection, error)
	ListWorkflows(ctx context.Context, q WorkflowListQuery) ([]Workflow, error)
	ListWorkflowRuns(ctx context.Context, q WorkflowRunListQuery) ([]WorkflowRunDetail, error)
	GetWorkflowRun(ctx context.Context, q WorkflowRunQuery) (WorkflowRunDetail, error)
	ListWorkflowRunJobs(ctx context.Context, q WorkflowRunQuery) ([]WorkflowJob, error)
	GetWorkflowRunLogs(ctx context.Context, q WorkflowLogQuery) (WorkflowLogsResult, error)
	ListWorkflowRunArtifacts(ctx context.Context, q WorkflowRunQuery) ([]WorkflowArtifact, error)
	DispatchWorkflow(ctx context.Context, cmd DispatchWorkflowCommand) (ActionOutcome, error)
	RerunWorkflow(ctx context.Context, cmd WorkflowRunActionCommand) (ActionOutcome, error)
	RerunFailedJobs(ctx context.Context, cmd WorkflowRunActionCommand) (ActionOutcome, error)
	CancelWorkflowRun(ctx context.Context, cmd WorkflowRunActionCommand) (ActionOutcome, error)
	EnqueueLocalGit(ctx context.Context, cmd LocalGitCommand) (LocalGitJobView, error)
	LocalGitStatus(ctx context.Context, q LocalGitStatusQuery) (LocalGitStatus, error)
	ListLocalGitJobs(ctx context.Context, q ListQuery) ([]LocalGitJobView, error)
	GetLocalGitJob(ctx context.Context, q LocalGitJobQuery) (LocalGitJobDetail, error)
	ListDeadLetters(ctx context.Context, q ListQuery) ([]DeadLetterItem, error)
	ReplayDeadLetter(ctx context.Context, cmd ReplayWebhookCommand) (DeadLetterItem, error)
	IngestWebhook(ctx context.Context, d WebhookDelivery) (WebhookResult, error)
}

type SourceBuild interface {
	DownloadSourceArchive(ctx context.Context, q BuildArchiveQuery) ([]byte, error)
	ReadBuildArtifact(ctx context.Context, q BuildArtifactQuery) (string, error)
	ProposeBuildWorkflow(ctx context.Context, cmd BuildWorkflowProposalCommand) (BuildWorkflowProposal, error)
	DispatchWorkflow(ctx context.Context, cmd DispatchWorkflowCommand) (ActionOutcome, error)
	ListWorkflowRuns(ctx context.Context, q WorkflowRunListQuery) ([]WorkflowRunDetail, error)
}
