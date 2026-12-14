import { BaseState } from "../../../shared/client-kernel/index";
import {
  Branch, BranchProtection, CiBinding, CiRun, Commit, CommitDetail, CommitDiff, CommitFile, CommitPullRequest,
  CompareResult, Connection, DeadLetterItem, LocalGitJobDetail, LocalGitJobView, LocalGitStatus, Provider,
  Repository, Workflow, WorkflowArtifact, WorkflowJob, WorkflowLogsResult, WorkflowRunDetail
} from "../models/source-control-integration.model";

export interface SourceControlNotice {
  ok: boolean;
  text: string;
}

export class SourceControlIntegrationState extends BaseState {
  public providers: Provider[] = [];
  public secretPaths: string[] = [];
  public connections: Connection[] = [];
  public repos: Repository[] = [];
  public bindings: CiBinding[] = [];
  public runs: CiRun[] = [];
  public selectedConn = "";
  public selectedRepo = "";
  public selectedBinding = "";
  public branches: Branch[] = [];
  public branch = "";
  public protection: BranchProtection | null = null;
  public compareResult: CompareResult | null = null;
  public commits: Commit[] = [];
  public nextCommits = "";
  public selectedSha = "";
  public commitDetail: CommitDetail | null = null;
  public commitFiles: CommitFile[] = [];
  public commitDiff: CommitDiff | null = null;
  public commitPrs: CommitPullRequest[] = [];
  public commitWorkflows: WorkflowRunDetail[] = [];
  public workflows: Workflow[] = [];
  public workflowRuns: WorkflowRunDetail[] = [];
  public selectedRunId = "";
  public runJobs: WorkflowJob[] = [];
  public runLogs: WorkflowLogsResult | null = null;
  public runArtifacts: WorkflowArtifact[] = [];
  public localStatus: LocalGitStatus | null = null;
  public localJobs: LocalGitJobView[] = [];
  public selectedJobDetail: LocalGitJobDetail | null = null;
  public dlqItems: DeadLetterItem[] = [];
  public notice: SourceControlNotice | null = null;

  public reset(): void {
    this.providers = [];
    this.secretPaths = [];
    this.connections = [];
    this.repos = [];
    this.bindings = [];
    this.runs = [];
    this.selectedConn = "";
    this.selectedRepo = "";
    this.selectedBinding = "";
    this.branches = [];
    this.branch = "";
    this.protection = null;
    this.compareResult = null;
    this.commits = [];
    this.nextCommits = "";
    this.selectedSha = "";
    this.commitDetail = null;
    this.commitFiles = [];
    this.commitDiff = null;
    this.commitPrs = [];
    this.commitWorkflows = [];
    this.workflows = [];
    this.workflowRuns = [];
    this.selectedRunId = "";
    this.runJobs = [];
    this.runLogs = null;
    this.runArtifacts = [];
    this.localStatus = null;
    this.localJobs = [];
    this.selectedJobDetail = null;
    this.dlqItems = [];
    this.notice = null;
    this.isLoading = false;
    this.hasError = false;
    this.errorMessage = null;
    this.lastTraceId = null;
  }
}
