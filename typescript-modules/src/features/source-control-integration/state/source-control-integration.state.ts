/*
ARCHITECTURE BLUEPRINT: SOURCE CONTROL INTEGRATION STATE (v3.0 runtime state)

1. Role:
   - Owns the complete runtime state container, slice-level loading flags, and pure state reset/clearing transitions.
2. Invariants:
   - Never imports React or DOM globals.
   - All per-slice loading flags and cursor pagination markers reset deterministically.
   - Zero inline comments below this header.
*/
import { BaseState } from "../../../shared/client-kernel/index";
import {
  Branch, BranchProtection, CiBinding, CiRun, Commit, CommitDetail, CommitDiff, CommitFile, CommitFilters,
  CommitPullRequest, CompareResult, Connection, DeadLetterItem, InFlightAction, LocalGitJobDetail,
  LocalGitJobView, LocalGitStatus, Organization, Provider, RemoteRepository, Repository, ScmError, ScmTab,
  Workflow, WorkflowArtifact, WorkflowJob, WorkflowLogsResult, WorkflowRunDetail, WorkflowRunFilters
} from "../models/source-control-integration.model";

export interface SourceControlNotice {
  ok: boolean;
  text: string;
  code?: string;
  status?: number;
  traceId?: string;
  retryAfterSeconds?: number | null;
  retryable?: boolean;
  reloadTarget?: "connection" | "repository" | null;
}

export interface SliceLoadingState {
  bootstrap: boolean;
  connections: boolean;
  repos: boolean;
  orgs: boolean;
  remoteRepos: boolean;
  branches: boolean;
  protection: boolean;
  compare: boolean;
  commits: boolean;
  commitDetail: boolean;
  workflows: boolean;
  workflowRuns: boolean;
  runDetail: boolean;
  ciBindings: boolean;
  local: boolean;
  localJob: boolean;
  dlq: boolean;
  mutating: boolean;
}

export function createInitialLoadingState(): SliceLoadingState {
  return {
    bootstrap: false,
    connections: false,
    repos: false,
    orgs: false,
    remoteRepos: false,
    branches: false,
    protection: false,
    compare: false,
    commits: false,
    commitDetail: false,
    workflows: false,
    workflowRuns: false,
    runDetail: false,
    ciBindings: false,
    local: false,
    localJob: false,
    dlq: false,
    mutating: false
  };
}

export const DEFAULT_COMMIT_FILTERS: CommitFilters = { author: "", path: "", since: "", until: "" };
export const DEFAULT_WORKFLOW_FILTERS: WorkflowRunFilters = { workflowId: "", branch: "", status: "", event: "", sha: "" };

export class SourceControlIntegrationState extends BaseState {
  public activeTab: ScmTab = "overview";
  public providers: Provider[] = [];
  public secretPaths: string[] = [];
  public connections: Connection[] = [];
  public connectionsCursor = "";
  public connectionsHasMore = false;
  public orgs: Organization[] = [];
  public orgsCursor = "";
  public orgsHasMore = false;
  public remoteRepos: RemoteRepository[] = [];
  public remoteReposCursor = "";
  public remoteReposHasMore = false;
  public repos: Repository[] = [];
  public reposCursor = "";
  public reposHasMore = false;
  public bindings: CiBinding[] = [];
  public runs: CiRun[] = [];
  public selectedConn = "";
  public selectedRepo = "";
  public selectedBinding = "";
  public branches: Branch[] = [];
  public branchesCursor = "";
  public branchesHasMore = false;
  public branch = "";
  public branchDetail: Branch | null = null;
  public protection: BranchProtection | null = null;
  public compareResult: CompareResult | null = null;
  public commitFilters: CommitFilters = { ...DEFAULT_COMMIT_FILTERS };
  public commits: Commit[] = [];
  public nextCommits = "";
  public commitsHasMore = false;
  public selectedSha = "";
  public commitDetail: CommitDetail | null = null;
  public commitFiles: CommitFile[] = [];
  public commitFilesCursor = "";
  public commitFilesHasMore = false;
  public commitDiff: CommitDiff | null = null;
  public commitPrs: CommitPullRequest[] = [];
  public commitWorkflows: WorkflowRunDetail[] = [];
  public workflows: Workflow[] = [];
  public workflowsCursor = "";
  public workflowsHasMore = false;
  public workflowFilters: WorkflowRunFilters = { ...DEFAULT_WORKFLOW_FILTERS };
  public workflowRuns: WorkflowRunDetail[] = [];
  public workflowRunsCursor = "";
  public workflowRunsHasMore = false;
  public selectedRunId = "";
  public selectedJobId = "";
  public runDetail: WorkflowRunDetail | null = null;
  public runJobs: WorkflowJob[] = [];
  public runLogs: WorkflowLogsResult | null = null;
  public runArtifacts: WorkflowArtifact[] = [];
  public inFlightActions: InFlightAction[] = [];
  public localStatus: LocalGitStatus | null = null;
  public localJobs: LocalGitJobView[] = [];
  public localJobsCursor = "";
  public localJobsHasMore = false;
  public localJobStatusFilter = "";
  public selectedJobDetail: LocalGitJobDetail | null = null;
  public dlqItems: DeadLetterItem[] = [];
  public dlqCursor = "";
  public dlqHasMore = false;
  public pickedBuildTarget: { ref: string; commitSha: string } | null = null;
  public notice: SourceControlNotice | null = null;
  public loading: SliceLoadingState = createInitialLoadingState();

  public reset(): void {
    this.activeTab = "overview";
    this.providers = [];
    this.secretPaths = [];
    this.connections = [];
    this.connectionsCursor = "";
    this.connectionsHasMore = false;
    this.orgs = [];
    this.orgsCursor = "";
    this.orgsHasMore = false;
    this.remoteRepos = [];
    this.remoteReposCursor = "";
    this.remoteReposHasMore = false;
    this.repos = [];
    this.reposCursor = "";
    this.reposHasMore = false;
    this.bindings = [];
    this.runs = [];
    this.selectedConn = "";
    this.selectedRepo = "";
    this.selectedBinding = "";
    this.branches = [];
    this.branchesCursor = "";
    this.branchesHasMore = false;
    this.branch = "";
    this.branchDetail = null;
    this.protection = null;
    this.compareResult = null;
    this.commitFilters = { ...DEFAULT_COMMIT_FILTERS };
    this.commits = [];
    this.nextCommits = "";
    this.commitsHasMore = false;
    this.selectedSha = "";
    this.commitDetail = null;
    this.commitFiles = [];
    this.commitFilesCursor = "";
    this.commitFilesHasMore = false;
    this.commitDiff = null;
    this.commitPrs = [];
    this.commitWorkflows = [];
    this.workflows = [];
    this.workflowsCursor = "";
    this.workflowsHasMore = false;
    this.workflowFilters = { ...DEFAULT_WORKFLOW_FILTERS };
    this.workflowRuns = [];
    this.workflowRunsCursor = "";
    this.workflowRunsHasMore = false;
    this.selectedRunId = "";
    this.selectedJobId = "";
    this.runDetail = null;
    this.runJobs = [];
    this.runLogs = null;
    this.runArtifacts = [];
    this.inFlightActions = [];
    this.localStatus = null;
    this.localJobs = [];
    this.localJobsCursor = "";
    this.localJobsHasMore = false;
    this.localJobStatusFilter = "";
    this.selectedJobDetail = null;
    this.dlqItems = [];
    this.dlqCursor = "";
    this.dlqHasMore = false;
    this.pickedBuildTarget = null;
    this.notice = null;
    this.loading = createInitialLoadingState();
    this.isLoading = false;
    this.hasError = false;
    this.errorMessage = null;
    this.lastTraceId = null;
  }
}

export function clearCommitDetailState(state: SourceControlIntegrationState): void {
  state.selectedSha = "";
  state.commitDetail = null;
  state.commitFiles = [];
  state.commitFilesCursor = "";
  state.commitFilesHasMore = false;
  state.commitDiff = null;
  state.commitPrs = [];
  state.commitWorkflows = [];
}

export function clearBranchAndCommitState(state: SourceControlIntegrationState): void {
  state.branch = "";
  state.branchDetail = null;
  state.protection = null;
  state.commits = [];
  state.nextCommits = "";
  state.commitsHasMore = false;
  clearCommitDetailState(state);
}

export function clearWorkflowRunDetailState(state: SourceControlIntegrationState): void {
  state.selectedRunId = "";
  state.selectedJobId = "";
  state.runDetail = null;
  state.runJobs = [];
  state.runLogs = null;
  state.runArtifacts = [];
}

export function clearRepositoryScopedState(state: SourceControlIntegrationState): void {
  state.branches = [];
  state.branchesCursor = "";
  state.branchesHasMore = false;
  state.compareResult = null;
  state.bindings = [];
  state.selectedBinding = "";
  state.runs = [];
  state.workflows = [];
  state.workflowsCursor = "";
  state.workflowsHasMore = false;
  state.workflowRuns = [];
  state.workflowRunsCursor = "";
  state.workflowRunsHasMore = false;
  state.localStatus = null;
  state.localJobs = [];
  state.localJobsCursor = "";
  state.localJobsHasMore = false;
  state.selectedJobDetail = null;
  clearBranchAndCommitState(state);
  clearWorkflowRunDetailState(state);
}

export function noticeFromScmError(
  error: ScmError,
  reloadTarget: "connection" | "repository" | null = null
): SourceControlNotice {
  return {
    ok: false,
    text: error.message,
    code: error.code,
    status: error.status,
    traceId: error.traceId,
    retryAfterSeconds: error.retryAfterSeconds,
    retryable: error.retryable,
    reloadTarget: error.status === 412 || error.status === 428 ? reloadTarget : null
  };
}
