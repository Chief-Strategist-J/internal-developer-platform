/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL PROVIDER PORTS (V.3 role 10, I-43, I-91)

 1. Role:
    - GitProvider is the one port every Git host adapter implements; CIRunner covers pipelines; SecretStore and NetworkGuard are the platform capabilities the feature needs.
 2. Invariants:
    - Adapters own retries and unknown-outcome lookups; services never retry. Provider text never crosses the port.
    - SecretStore resolves references only for the tenant that owns them.
    - Zero inline comments below this header.
*/
package ports

import (
	"context"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
)

type CIRunner interface {
	TriggerPipeline(ctx context.Context, t contracts.ProviderTarget, req contracts.TriggerRequest) (contracts.RunResult, error)
	LookupRun(ctx context.Context, t contracts.ProviderTarget, req contracts.TriggerRequest) (contracts.RunResult, bool, error)
	PipelineExists(ctx context.Context, t contracts.ProviderTarget, req contracts.TriggerRequest) (bool, error)
	PipelineStatus(ctx context.Context, t contracts.ProviderTarget, req contracts.TriggerRequest, runID string) (contracts.RunResult, error)
}

type GitProvider interface {
	CIRunner
	Verify(ctx context.Context, t contracts.ProviderTarget) (contracts.Identity, error)
	RepositoryAccess(ctx context.Context, t contracts.ProviderTarget, owner, name string) (contracts.RepoInfo, error)
	LookupChange(ctx context.Context, t contracts.ProviderTarget, req contracts.ChangeRequest) (contracts.ChangeResult, bool, error)
	CommitChange(ctx context.Context, t contracts.ProviderTarget, req contracts.ChangeRequest) (contracts.ChangeResult, error)
	CreateWebhook(ctx context.Context, t contracts.ProviderTarget, hook contracts.HookSpec) (string, error)
	UpdateWebhook(ctx context.Context, t contracts.ProviderTarget, hook contracts.HookSpec) error
	DeleteWebhook(ctx context.Context, t contracts.ProviderTarget, hook contracts.HookSpec) error
}

type ProviderRegistry interface {
	Provider(kind string) (GitProvider, bool)
	CI(system string, spec contracts.CISpec) (CIRunner, bool)
}

type SecretStore interface {
	Resolve(ctx context.Context, tenantID, ref string) (contracts.Credential, error)
	Store(ctx context.Context, tenantID, name string, value contracts.Credential) (string, error)
}

type NetworkGuard interface {
	Check(ctx context.Context, rawURL string, allowedHosts []string) error
}

type ChangeNotifier interface {
	Notify(ctx context.Context, tenantID string, event contracts.WebhookEvent) error
}

type GitExplorer interface {
	ListOrganizations(ctx context.Context, t contracts.ProviderTarget) ([]contracts.Organization, error)
	ListRemoteRepositories(ctx context.Context, t contracts.ProviderTarget, org string, page contracts.ExplorerPage) ([]contracts.RemoteRepository, error)
	ListBranches(ctx context.Context, t contracts.ProviderTarget, owner, name string, page contracts.ExplorerPage) ([]contracts.BranchDetail, error)
	GetBranch(ctx context.Context, t contracts.ProviderTarget, owner, name, branch string) (contracts.BranchDetail, error)
	ListCommits(ctx context.Context, t contracts.ProviderTarget, owner, name, branch string) ([]contracts.CommitSummary, error)
	CompareRefs(ctx context.Context, t contracts.ProviderTarget, q contracts.CompareQuery, owner, name string) (contracts.CompareResult, error)
	GetBranchProtection(ctx context.Context, t contracts.ProviderTarget, owner, name, branch string) (contracts.BranchProtection, error)
}

type CommitExplorer interface {
	ListCommitsPage(ctx context.Context, t contracts.ProviderTarget, repo contracts.Repository, q contracts.CommitQuery) ([]contracts.CommitSummary, error)
	GetCommit(ctx context.Context, t contracts.ProviderTarget, repo contracts.Repository, sha string) (contracts.CommitDetail, error)
	ListTreePaths(ctx context.Context, t contracts.ProviderTarget, repo contracts.Repository, ref string) (contracts.TreeListing, error)
	ReadRepoFile(ctx context.Context, t contracts.ProviderTarget, repo contracts.Repository, ref, filePath string) (contracts.FileContent, error)
	GetCommitDiff(ctx context.Context, t contracts.ProviderTarget, repo contracts.Repository, sha string) (contracts.CommitDiff, error)
	ListCommitPullRequests(ctx context.Context, t contracts.ProviderTarget, repo contracts.Repository, q contracts.CommitRefQuery) ([]contracts.CommitPullRequest, error)
	ListCommitWorkflowRuns(ctx context.Context, t contracts.ProviderTarget, repo contracts.Repository, q contracts.CommitRefQuery) ([]contracts.WorkflowRunDetail, error)
}

type CIExplorer interface {
	ListWorkflows(ctx context.Context, t contracts.ProviderTarget, repo contracts.Repository, page contracts.ExplorerPage) ([]contracts.Workflow, error)
	GetWorkflowInfo(ctx context.Context, t contracts.ProviderTarget, repo contracts.Repository, workflowID string) (contracts.Workflow, error)
	GetWorkflowFile(ctx context.Context, t contracts.ProviderTarget, repo contracts.Repository, q contracts.DispatchWorkflowCommand, filePath string) ([]byte, error)
	ListWorkflowRuns(ctx context.Context, t contracts.ProviderTarget, repo contracts.Repository, q contracts.WorkflowRunListQuery) ([]contracts.WorkflowRunDetail, error)
	GetWorkflowRun(ctx context.Context, t contracts.ProviderTarget, repo contracts.Repository, runID string) (contracts.WorkflowRunDetail, error)
	ListWorkflowRunJobs(ctx context.Context, t contracts.ProviderTarget, repo contracts.Repository, q contracts.WorkflowRunQuery) ([]contracts.WorkflowJob, error)
	GetWorkflowRunLogs(ctx context.Context, t contracts.ProviderTarget, repo contracts.Repository, q contracts.WorkflowLogQuery) (contracts.WorkflowLogsResult, error)
	ListWorkflowRunArtifacts(ctx context.Context, t contracts.ProviderTarget, repo contracts.Repository, q contracts.WorkflowRunQuery) ([]contracts.WorkflowArtifact, error)
}

type CIActionRunner interface {
	DispatchWorkflow(ctx context.Context, t contracts.ProviderTarget, repo contracts.Repository, cmd contracts.DispatchWorkflowCommand) error
	RerunWorkflow(ctx context.Context, t contracts.ProviderTarget, repo contracts.Repository, runID string) error
	RerunFailedJobs(ctx context.Context, t contracts.ProviderTarget, repo contracts.Repository, runID string) error
	CancelWorkflowRun(ctx context.Context, t contracts.ProviderTarget, repo contracts.Repository, runID string) error
}

type LocalGitExecutor interface {
	ExecuteJob(ctx context.Context, target contracts.ProviderTarget, repo contracts.Repository, ws contracts.LocalWorkspace, job contracts.ExecutionJob) (contracts.LocalGitResult, []contracts.ExecutionLog, error)
	Status(ctx context.Context, ws contracts.LocalWorkspace) (contracts.LocalGitStatus, error)
}

type TreeScope struct {
	TenantID string
	RepoID   string
	Ref      string
}

type TreeCache interface {
	Get(scope TreeScope, now contracts.Instant) (contracts.TreeListing, bool)
	Put(scope TreeScope, listing contracts.TreeListing, now contracts.Instant)
}
