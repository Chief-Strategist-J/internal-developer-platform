export const API_BASE = "/api/v1/source-control";

export const CONNECTION_STATES = ["ACTIVE", "DEGRADED", "SUSPENDED", "REVOKED"] as const;
export type ConnectionState = (typeof CONNECTION_STATES)[number];

export const RUN_STATES = ["QUEUED", "RUNNING", "SUCCEEDED", "FAILED", "CANCELLED"] as const;
export type RunState = (typeof RUN_STATES)[number];
export const TERMINAL_RUN_STATES: readonly RunState[] = ["SUCCEEDED", "FAILED", "CANCELLED"];

export const LOCAL_GIT_OPS = ["clone", "fetch", "checkout", "pull", "commit", "push", "compare"] as const;
export type LocalGitOp = (typeof LOCAL_GIT_OPS)[number];

export const LOCAL_JOB_STATES = ["QUEUED", "RUNNING", "SUCCEEDED", "FAILED", "CANCELLED"] as const;
export type LocalJobState = (typeof LOCAL_JOB_STATES)[number];

export type ConnectionAction = "verify" | "suspend" | "resume" | "revoke";

export const ACTIONS_BY_STATE: Readonly<Record<ConnectionState, readonly ConnectionAction[]>> = {
  ACTIVE: ["verify", "suspend", "revoke"],
  DEGRADED: ["verify", "suspend", "revoke"],
  SUSPENDED: ["resume", "revoke"],
  REVOKED: []
};

export const STATE_LABEL: Readonly<Record<ConnectionState | RunState, string>> = {
  ACTIVE: "Active", DEGRADED: "Degraded", SUSPENDED: "Suspended", REVOKED: "Revoked",
  QUEUED: "Queued", RUNNING: "Running", SUCCEEDED: "Succeeded", FAILED: "Failed", CANCELLED: "Cancelled"
};
export const STATE_GLYPH: Readonly<Record<ConnectionState | RunState, string>> = {
  ACTIVE: "✓", DEGRADED: "!", SUSPENDED: "‖", REVOKED: "✕",
  QUEUED: "…", RUNNING: "▶", SUCCEEDED: "✓", FAILED: "✕", CANCELLED: "⊘"
};
export const STATE_COLOR: Readonly<Record<ConnectionState | RunState, string>> = {
  ACTIVE: "green", DEGRADED: "yellow", SUSPENDED: "gray", REVOKED: "red",
  QUEUED: "gray", RUNNING: "olive", SUCCEEDED: "green", FAILED: "red", CANCELLED: "gray"
};

export const ACTION_LABEL: Readonly<Record<ConnectionAction, string>> = {
  verify: "Verify", suspend: "Suspend", resume: "Resume", revoke: "Revoke"
};
export const ACTION_WARNING: Readonly<Record<ConnectionAction, string>> = {
  verify: "Checks the stored credential against the provider now.",
  suspend: "Blocks every call to this provider until you resume it. Stored records stay readable.",
  resume: "Allows calls to this provider again after a fresh verification.",
  revoke: "Permanently disconnects this host. This cannot be undone."
};

export const BASE_URL_SCHEME = "https:";

export interface Provider {
  type: string;
  displayName: string;
  authSchemes: readonly string[];
  capabilities: readonly string[];
  ciSystems: readonly string[];
  baseUrlTemplate: string;
  selfHosted: boolean;
}

export interface Connection {
  publicId: string;
  name: string;
  providerType: string;
  baseUrl: string;
  authScheme: string;
  state: ConnectionState;
  scopes: readonly string[];
  lastVerifiedAt: string;
  version: string;
}

export interface Repository {
  publicId: string;
  connectionId: string;
  owner: string;
  name: string;
  purposes: readonly string[];
  capabilities: readonly string[];
  webhookStatus: string;
  state: string;
  version: string;
}

export interface CiBinding {
  publicId: string;
  repositoryId: string;
  ciSystem: string;
  pipelineRef: string;
  version: string;
}

export interface Branch { name: string; commitSha?: string; headSha?: string; protected: boolean; isDefault?: boolean }

export interface BranchProtection {
  branch: string;
  enforceAdmins: boolean;
  requiredApprovals: number;
  requireCodeOwnerReview: boolean;
  requiredStatusChecks: readonly string[];
  allowForcePushes: boolean;
  allowDeletions: boolean;
}

export interface Commit {
  sha: string;
  message: string;
  author?: string;
  authorName?: string;
  committedAt?: string;
  authoredAt?: string;
  htmlUrl?: string;
  deployedTo?: readonly string[];
}

export interface CommitPage { items: readonly Commit[]; nextCursor: string }

export interface CommitStats { additions: number; deletions: number; total: number }

export interface CommitFile {
  sha: string;
  filename: string;
  status: string;
  additions: number;
  deletions: number;
  changes: number;
  patch?: string;
}

export interface CommitDetail {
  sha: string;
  message: string;
  authorName: string;
  authoredAt: string;
  htmlUrl?: string;
  parents: readonly string[];
  stats: CommitStats;
  files?: readonly CommitFile[];
}

export interface CommitDiff { sha: string; diff: string }

export interface CommitPullRequest {
  id: string;
  number: number;
  title: string;
  state: string;
  htmlUrl?: string;
  draft: boolean;
  mergedAt?: string;
  headRef: string;
  headSha: string;
  baseRef: string;
  baseSha: string;
}

export interface CompareResult {
  status: string;
  aheadBy: number;
  behindBy: number;
  totalCommits: number;
  htmlUrl?: string;
  commits: readonly Commit[];
}

export interface Workflow {
  workflowId: string;
  name: string;
  path: string;
  state: string;
  htmlUrl?: string;
  createdAt?: string;
  updatedAt?: string;
}

export interface WorkflowRunDetail {
  runId: string;
  workflowId: string;
  name?: string;
  status: string;
  conclusion?: string;
  event?: string;
  headBranch?: string;
  headSha: string;
  runNumber: string;
  runAttempt: number;
  actor?: string;
  htmlUrl?: string;
  createdAt?: string;
  updatedAt?: string;
}

export interface WorkflowJobStep {
  name: string;
  status: string;
  conclusion?: string;
  number: number;
  startedAt?: string;
  completedAt?: string;
}

export interface WorkflowJob {
  jobId: string;
  runId: string;
  name: string;
  status: string;
  conclusion?: string;
  htmlUrl?: string;
  runnerName?: string;
  startedAt?: string;
  completedAt?: string;
  steps: readonly WorkflowJobStep[];
}

export interface WorkflowArtifact {
  artifactId: string;
  name: string;
  sizeInBytes: string;
  expired: boolean;
  createdAt?: string;
  expiresAt?: string;
}

export interface WorkflowLogEntry { name: string; content: string }

export interface WorkflowLogsResult {
  runId: string;
  jobId?: string;
  truncated: boolean;
  entries: readonly WorkflowLogEntry[];
}

export interface ActionOutcome {
  status: string;
  operationId: string;
  workflowId?: string;
  runId?: string;
  ref?: string;
  replayed?: boolean;
}

export interface LocalGitFileWrite { path: string; content: string }

export interface LocalGitParams {
  branch?: string;
  baseBranch?: string;
  headBranch?: string;
  createBranch?: boolean;
  files?: readonly LocalGitFileWrite[];
  message?: string;
}

export interface LocalGitResult {
  branch?: string;
  commitSha?: string;
  baseRef?: string;
  headRef?: string;
  patch?: string;
  filesChanged?: number;
}

export interface ExecutionLog {
  logId: string;
  jobId: string;
  seq: number;
  stream: string;
  chunk: string;
  createdAt: string;
}

export interface LocalGitStatus {
  workspaceId: string;
  repositoryId: string;
  state: string;
  branch: string;
  headSha: string;
  clean: boolean;
  modified: readonly string[];
  untracked: readonly string[];
  staged: readonly string[];
  currentJobId?: string;
}

export interface LocalGitJobView {
  jobId: string;
  workspaceId: string;
  repositoryId: string;
  operation: LocalGitOp;
  status: LocalJobState;
  params?: LocalGitParams;
  result?: LocalGitResult;
  errorCode?: string;
  errorMessage?: string;
  operationId?: string;
  replayed?: boolean;
  version: string;
  createdAt: string;
  updatedAt: string;
  startedAt?: string;
  finishedAt?: string;
}

export interface LocalGitJobDetail { job: LocalGitJobView; logs: readonly ExecutionLog[] }

export interface LocalGitDraft {
  operation: LocalGitOp;
  branch: string;
  baseBranch: string;
  headBranch: string;
  createBranch: boolean;
  filePath: string;
  fileContent: string;
  message: string;
}

export interface DeadLetterItem {
  id: string;
  connectionId: string;
  repositoryId: string;
  deliveryId: string;
  eventType: string;
  outcome: string;
  attempts: number;
  lastError: string;
  receivedAt: string;
  deadLetteredAt?: string;
}

export interface RunStep { state: RunState; at: string }

export interface CiRun {
  publicId: string;
  bindingId: string;
  ref: string;
  commitSha: string;
  state: RunState;
  history: readonly RunStep[];
  updatedAt: string;
}

export interface Detection { providerType: string; baseUrl: string; owner: string; name: string }

export interface ConnectionDraft {
  name: string;
  providerType: string;
  authScheme: string;
  baseUrl: string;
  credentialRef: string;
}

export interface RepositoryDraft {
  connectionId: string;
  owner: string;
  name: string;
  purposes: readonly string[];
}

export interface BindingDraft { ciSystem: string; pipelineRef: string }
export interface TriggerDraft { ref: string; commitSha: string }
export interface WorkflowDispatchDraft { workflowId: string; ref: string; inputsText: string }

export type ErrorKind =
  | "unauthenticated" | "forbidden" | "not_found" | "conflict" | "precondition_failed"
  | "precondition_required" | "unprocessable" | "rate_limited" | "unavailable" | "server" | "network" | "invalid";

export interface FieldProblem { pointer: string; detail: string; rule?: string }

export class ScmError extends Error {
  constructor(
    message: string,
    public readonly kind: ErrorKind,
    public readonly status: number,
    public readonly code: string,
    public readonly retryable: boolean,
    public readonly traceId: string,
    public readonly retryAfterSeconds: number | null,
    public readonly problems: readonly FieldProblem[]
  ) {
    super(message);
    this.name = "ScmError";
  }
}

export const PROBLEM_TEXT: Readonly<Record<string, string>> = {
  UNSUPPORTED_PROVIDER: "That provider is not available on this platform.",
  HOST_NOT_ALLOWED: "That host is not on your team's allowed list.",
  UNSUPPORTED_AUTH_SCHEME: "That provider does not support the chosen sign-in method.",
  SECRET_REFERENCE_UNRESOLVED: "The chosen secret could not be found. Pick another or create it in Secrets.",
  CREDENTIAL_REJECTED: "The provider rejected the stored credential.",
  PROVIDER_UNAVAILABLE: "The provider did not answer. Try again shortly.",
  REPOSITORY_NOT_ACCESSIBLE: "The provider says this repository does not exist or the credential cannot read it.",
  INSUFFICIENT_SCOPE: "The credential lacks a capability you asked for.",
  PRECONDITION_FAILED: "Someone else changed this. Reload and try again.",
  THROTTLED: "The provider is rate limiting requests.",
  SCI_INVALID: "The source control request is invalid.",
  SCI_UNSUPPORTED_PROVIDER: "That provider is not available on this platform.",
  SCI_UNSUPPORTED_AUTH: "That provider does not support the chosen sign-in method.",
  SCI_UNSUPPORTED_CI: "That CI system is not available for this provider.",
  SCI_HOST_NOT_ALLOWED: "That host is not on your team's allowed list.",
  SCI_SECRET_UNRESOLVED: "The chosen secret could not be found. Pick another or create it in Secrets.",
  SCI_CREDENTIAL_REJECTED: "The provider rejected the stored credential.",
  SCI_PROVIDER_UNAVAILABLE: "The provider did not answer. Try again shortly.",
  SCI_THROTTLED: "The provider is rate limiting requests.",
  SCI_REPOSITORY_NOT_ACCESSIBLE: "The provider says this repository does not exist or the credential cannot read it.",
  SCI_INSUFFICIENT_SCOPE: "The credential lacks a capability you asked for.",
  SCI_STALE_BASE: "The branch moved while the change was being made. Try again.",
  SCI_PROTECTED_BRANCH: "That branch is protected; changes go through a pull request.",
  SCI_LIMIT_REACHED: "A limit for your team has been reached.",
  SCI_CONNECTION_INACTIVE: "This connection is not active.",
  SCI_REPOSITORY_NOT_REGISTERED: "Register the repository first.",
  SCI_PIPELINE_NOT_FOUND: "The provider has no such pipeline or workflow.",
  SCI_KILL_SWITCH: "Calls to providers are switched off right now.",
  SCI_OUTCOME_UNKNOWN: "The provider may have accepted the request. Check before retrying.",
  SCI_VERSION_CONFLICT: "Someone else changed this. Reload and try again.",
  SCI_ILLEGAL_TRANSITION: "That action is not allowed in the current state.",
  SCI_ALREADY_TERMINAL: "That resource is already in a terminal state.",
  SCI_WORKFLOW_RULE: "The workflow dispatch or run action violates workflow rules.",
  SCI_IDEMPOTENCY_REUSED: "That idempotency key was already used with different parameters."
};
