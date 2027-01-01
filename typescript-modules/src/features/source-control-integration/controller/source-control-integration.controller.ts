/*
ARCHITECTURE BLUEPRINT: SOURCE CONTROL INTEGRATION CONTROLLER (v3.0 concurrency-guarded)

1. Role:
   - Pure domain validators, unified diff parser, ANSI log scrubber, URL deep-link serializer, KPI calculator, and concurrency-guarded runtime controller.
2. Invariants:
   - Per-slice AbortController + monotonic requestSeq prevent stale async responses from overwriting newer selections.
   - URL deep-link helpers allowlist only scm* keys and explicitly strip credential/OAuth query parameters.
   - Zero inline comments below this header.
*/
import { BaseController } from "../../../shared/client-kernel/index";
import { SourceControlHttpAdapter } from "../adapter/source-control-integration.adapter";
import {
  ACTIONS_BY_STATE, BASE_URL_SCHEME, BindingDraft, BRANCH_POLICIES, CiRun, Commit, CommitFilters, Connection,
  ConnectionAction, ConnectionDraft, ConnectionUpdateDraft, DeadLetterItem, Detection, GitHubOAuthExchangeDraft,
  KpiSummary, LocalGitDraft, ParsedDiffFile, ParsedDiffLine, Provider, Repository, RepositoryDraft, RunStep,
  SCM_TABS, ScmError, ScmTab, ScmUrlParams, ScrubbedLogLine, SecretRefsPort, SyncRepositoriesDraft,
  TERMINAL_RUN_STATES, TriggerDraft, Workflow, WorkflowDispatchDraft, WorkflowRunDetail, WorkflowRunFilters
} from "../models/source-control-integration.model";
import {
  clearBranchAndCommitState, clearCommitDetailState, clearRepositoryScopedState, clearWorkflowRunDetailState,
  DEFAULT_COMMIT_FILTERS, DEFAULT_WORKFLOW_FILTERS, noticeFromScmError, SliceLoadingState,
  SourceControlIntegrationState
} from "../state/source-control-integration.state";
import { allPages } from "../../../shared/utils.pages";

export type Problems<K extends string> = Partial<Record<K, string>>;

export const EMPTY_CONNECTION_DRAFT: ConnectionDraft = {
  name: "",
  providerType: "",
  authScheme: "",
  baseUrl: "",
  credentialRef: "",
  caBundleRef: ""
};

export const EMPTY_OAUTH_EXCHANGE_DRAFT: GitHubOAuthExchangeDraft = {
  code: "",
  redirectUri: "",
  baseUrl: "https://api.github.com",
  secretName: "source-control/github-oauth"
};

export const EMPTY_LOCAL_GIT_DRAFT: LocalGitDraft = {
  operation: "clone",
  branch: "",
  baseBranch: "",
  headBranch: "",
  createBranch: false,
  filePath: "",
  fileContent: "",
  message: ""
};

const SEGMENT = /^[^\s/\\]+$/;
const ACTIVE_WORKFLOW_STATUSES = new Set(["queued", "in_progress", "waiting", "requested", "pending"]);
const ANSI_PATTERN = new RegExp("\\u001B\\[[0-?]*[ -/]*[@-~]", "g");
const SENSITIVE_QUERY_KEYS = new Set([
  "token",
  "access_token",
  "oauth_token",
  "secret",
  "client_secret",
  "password",
  "code",
  "state",
  "api_key",
  "apikey",
  "pat",
  "authorization",
  "credential"
]);
const SCM_TAB_SET = new Set<string>(SCM_TABS);

export function providerOf(providers: readonly Provider[], type: string): Provider | undefined {
  return providers.find((p) => p.type === type);
}

export function selectProvider(draft: ConnectionDraft, providers: readonly Provider[], type: string): ConnectionDraft {
  const p = providerOf(providers, type);
  if (!p) return { ...draft, providerType: "", authScheme: "", baseUrl: "" };
  return {
    ...draft,
    providerType: p.type,
    authScheme: p.authSchemes.length === 1 ? (p.authSchemes[0] ?? "") : "",
    baseUrl: p.selfHosted ? "" : p.baseUrlTemplate
  };
}

export function applyDetection(draft: ConnectionDraft, providers: readonly Provider[], found: Detection): ConnectionDraft {
  if (!providerOf(providers, found.providerType)) return draft;
  const next = selectProvider(draft, providers, found.providerType);
  return { ...next, baseUrl: found.baseUrl || next.baseUrl };
}

export function baseUrlProblem(value: string): string | undefined {
  let u: URL;
  try {
    u = new URL(value);
  } catch {
    return "Enter a full address such as https://git.example.com.";
  }
  if (u.protocol !== BASE_URL_SCHEME) return "The address must start with https://.";
  if (u.username || u.password) return "Remove the user name or password from the address.";
  if (u.search || u.hash) return "Remove the query or fragment from the address.";
  return undefined;
}

export function validateConnection(
  d: ConnectionDraft,
  providers: readonly Provider[],
  secretPaths: readonly string[]
): Problems<keyof ConnectionDraft> {
  const out: Problems<keyof ConnectionDraft> = {};
  const p = providerOf(providers, d.providerType);
  if (!d.name.trim()) out.name = "Give the connection a name.";
  if (!p) out.providerType = "Choose a provider from the list.";
  if (p && !p.authSchemes.includes(d.authScheme)) out.authScheme = "Choose a sign-in method this provider supports.";
  const urlProblem = baseUrlProblem(d.baseUrl);
  if (urlProblem) out.baseUrl = urlProblem;
  if (!secretPaths.includes(d.credentialRef)) out.credentialRef = "Pick a stored secret. Tokens cannot be typed here.";
  if (d.caBundleRef && d.caBundleRef.trim() && !secretPaths.includes(d.caBundleRef.trim())) {
    out.caBundleRef = "CA bundle reference must be an active stored secret.";
  }
  return out;
}

export function validateConnectionUpdate(
  d: ConnectionUpdateDraft,
  secretPaths: readonly string[]
): Problems<keyof ConnectionUpdateDraft> {
  const out: Problems<keyof ConnectionUpdateDraft> = {};
  if (!d.name.trim() && !d.credentialRef.trim()) {
    out.name = "Update the connection name or choose a stored secret.";
  }
  if (d.credentialRef.trim() && !secretPaths.includes(d.credentialRef.trim())) {
    out.credentialRef = "Pick a stored secret from Secrets.";
  }
  return out;
}

export function validateOAuthExchange(d: GitHubOAuthExchangeDraft): Problems<keyof GitHubOAuthExchangeDraft> {
  const out: Problems<keyof GitHubOAuthExchangeDraft> = {};
  if (!d.code.trim()) out.code = "Enter or capture an OAuth authorization code.";
  if (!d.secretName.trim()) out.secretName = "Provide a target secret path for the exchanged token.";
  if (d.baseUrl.trim()) {
    const urlErr = baseUrlProblem(d.baseUrl.trim());
    if (urlErr) out.baseUrl = urlErr;
  }
  return out;
}

export function validateRepository(
  d: RepositoryDraft,
  connection: Connection | undefined
): Problems<keyof RepositoryDraft> {
  const out: Problems<keyof RepositoryDraft> = {};
  if (!connection) out.connectionId = "Choose a connection.";
  else if (connection.state !== "ACTIVE") out.connectionId = "Only an active connection can register repositories.";
  if (!SEGMENT.test(d.owner)) out.owner = "Enter the owner or group without spaces or slashes.";
  if (!SEGMENT.test(d.name)) out.name = "Enter the repository name without spaces or slashes.";
  if (!d.purposes.length) out.purposes = "Choose at least one purpose.";
  else if (connection && d.purposes.some((x) => !connection.scopes.includes(x))) {
    out.purposes = "This connection's token does not allow one of the chosen purposes.";
  }
  if (d.branchPolicy && !(BRANCH_POLICIES as readonly string[]).includes(d.branchPolicy)) {
    out.branchPolicy = "Choose pr-only or direct-allowed.";
  }
  return out;
}

export function validateBinding(d: BindingDraft, ciSystems: readonly string[]): Problems<keyof BindingDraft> {
  const out: Problems<keyof BindingDraft> = {};
  if (!ciSystems.includes(d.ciSystem)) out.ciSystem = "Choose a CI system from the list.";
  if (!d.pipelineRef.trim()) out.pipelineRef = "Enter the pipeline or workflow to run.";
  return out;
}

export function validateTrigger(d: TriggerDraft): Problems<keyof TriggerDraft> {
  const out: Problems<keyof TriggerDraft> = {};
  if (!d.ref.trim()) out.ref = "Enter the branch or tag to build.";
  if (!d.commitSha.trim()) out.commitSha = "Enter the commit to build.";
  return out;
}

export function validateCompare(base: string, head: string): Problems<"base" | "head"> {
  const out: Problems<"base" | "head"> = {};
  if (!base.trim()) out.base = "Choose a base ref.";
  if (!head.trim()) out.head = "Choose a head ref.";
  if (base.trim() && head.trim() && base.trim() === head.trim()) out.head = "Base and head refs must differ.";
  return out;
}

export function validateWorkflowDispatch(
  d: WorkflowDispatchDraft,
  workflows: readonly Workflow[]
): Problems<keyof WorkflowDispatchDraft> {
  const out: Problems<keyof WorkflowDispatchDraft> = {};
  const wf = workflows.find((w) => w.workflowId === d.workflowId);
  if (!wf) out.workflowId = "Choose an active workflow.";
  else if (wf.state !== "active") out.workflowId = "Disabled workflows cannot be dispatched.";
  if (!d.ref.trim()) out.ref = "Enter the branch or tag ref to dispatch.";
  return out;
}

export function parseWorkflowInputsText(raw: string): Record<string, string> {
  const out: Record<string, string> = {};
  for (const line of raw.split(/\r?\n/)) {
    const trimmed = line.trim();
    if (!trimmed || trimmed.startsWith("#")) continue;
    const eq = trimmed.indexOf("=");
    if (eq <= 0) continue;
    const key = trimmed.slice(0, eq).trim();
    const val = trimmed.slice(eq + 1).trim();
    if (key) out[key] = val;
  }
  return out;
}

export function isSafeRelativeFilePath(raw: string): boolean {
  const trimmed = raw.trim();
  if (!trimmed || trimmed.startsWith("/") || trimmed.includes("\\") || trimmed.includes("\0")) return false;
  return trimmed.split("/").every((seg) => seg !== "" && seg !== "." && seg !== ".." && seg !== ".git");
}

export function validateLocalGitDraft(
  d: LocalGitDraft,
  protectedBranches: readonly string[]
): Problems<keyof LocalGitDraft> {
  const out: Problems<keyof LocalGitDraft> = {};
  if (d.operation === "checkout" && !d.branch.trim()) out.branch = "Enter the branch to check out.";
  if (d.operation === "commit") {
    if (!d.branch.trim()) out.branch = "Choose a working branch.";
    else if (protectedBranches.includes(d.branch.trim())) out.branch = "Protected branches cannot receive direct commits.";
    if (!d.message.trim()) out.message = "Enter a commit message.";
    if (!isSafeRelativeFilePath(d.filePath)) out.filePath = "Enter a safe relative file path without .. or .git.";
  }
  if (d.operation === "push") {
    if (!d.branch.trim()) out.branch = "Choose a branch to push.";
    else if (protectedBranches.includes(d.branch.trim())) out.branch = "Protected branches cannot be pushed directly.";
  }
  if (d.operation === "compare") {
    if (!d.baseBranch.trim()) out.baseBranch = "Choose a base branch.";
    if (!d.headBranch.trim()) out.headBranch = "Choose a head branch.";
  }
  return out;
}

export function isWorkflowRunActive(run: Pick<WorkflowRunDetail, "status">): boolean {
  return ACTIVE_WORKFLOW_STATUSES.has(run.status.toLowerCase());
}

export function formatArtifactBytes(sizeInBytes: string): string {
  const trimmed = sizeInBytes.trim();
  if (!/^\d+$/.test(trimmed)) return sizeInBytes;
  const n = BigInt(trimmed);
  if (n < 1024n) return `${n.toString()} B`;
  if (n < 1024n * 1024n) return `${(n / 1024n).toString()} KiB`;
  return `${(n / (1024n * 1024n)).toString()} MiB`;
}

export function commitAuthorOf(c: Commit): string {
  return c.authorName ?? c.author ?? "unknown";
}

export function commitDateOf(c: Commit): string {
  return c.authoredAt ?? c.committedAt ?? "";
}

export function removeDeadLetterById(items: readonly DeadLetterItem[], id: string): DeadLetterItem[] {
  return items.filter((item) => item.id !== id);
}

export const hasProblems = (p: object): boolean => Object.keys(p).length > 0;

export function actionsFor(c: Connection): readonly ConnectionAction[] {
  return ACTIONS_BY_STATE[c.state] ?? [];
}

export function isTerminal(run: Pick<CiRun, "state">): boolean {
  return TERMINAL_RUN_STATES.includes(run.state);
}

export function runTimeline(run: CiRun): RunStep[] {
  const steps = [...run.history].sort((a, b) => Date.parse(a.at) - Date.parse(b.at));
  const last = steps[steps.length - 1];
  if (!last || last.state !== run.state) steps.push({ state: run.state, at: run.updatedAt });
  return steps;
}

export function mergeById<T extends { publicId: string }>(current: readonly T[], changed: T): T[] {
  return current.some((x) => x.publicId === changed.publicId)
    ? current.map((x) => (x.publicId === changed.publicId ? changed : x))
    : [...current, changed];
}

export function parseUnifiedDiff(rawDiff: string): ParsedDiffFile[] {
  if (!rawDiff.trim()) return [];
  const files: ParsedDiffFile[] = [];
  let current: {
    path: string;
    oldPath: string;
    header: string;
    additions: number;
    deletions: number;
    lines: ParsedDiffLine[];
  } | null = null;
  let oldLine = 0;
  let newLine = 0;

  const ensureFile = (fallbackPath: string): typeof current & object => {
    if (current) return current;
    current = { path: fallbackPath, oldPath: fallbackPath, header: "", additions: 0, deletions: 0, lines: [] };
    files.push(current);
    return current;
  };

  for (const line of rawDiff.split(/\r?\n/)) {
    if (line.startsWith("diff --git ")) {
      const m = /^diff --git a\/(.+?) b\/(.+)$/.exec(line);
      current = {
        path: m?.[2] ?? line.slice("diff --git ".length),
        oldPath: m?.[1] ?? "",
        header: line,
        additions: 0,
        deletions: 0,
        lines: []
      };
      files.push(current);
      oldLine = 0;
      newLine = 0;
      continue;
    }
    const target = ensureFile("patch");
    if (line.startsWith("--- ")) {
      const rawOld = line.slice(4).replace(/^a\//, "");
      if (rawOld !== "/dev/null") target.oldPath = rawOld;
      target.lines.push({ kind: "meta", oldLine: null, newLine: null, text: line });
      continue;
    }
    if (line.startsWith("+++ ")) {
      const rawNew = line.slice(4).replace(/^b\//, "");
      if (rawNew !== "/dev/null") target.path = rawNew;
      target.lines.push({ kind: "meta", oldLine: null, newLine: null, text: line });
      continue;
    }
    const hunkMatch = /^@@ -(\d+)(?:,\d+)? \+(\d+)(?:,\d+)? @@/.exec(line);
    if (hunkMatch) {
      oldLine = Number(hunkMatch[1]);
      newLine = Number(hunkMatch[2]);
      target.lines.push({ kind: "hunk", oldLine: null, newLine: null, text: line });
      continue;
    }
    if (line.startsWith("+") && !line.startsWith("+++")) {
      target.additions += 1;
      target.lines.push({ kind: "add", oldLine: null, newLine, text: line });
      newLine += 1;
      continue;
    }
    if (line.startsWith("-") && !line.startsWith("---")) {
      target.deletions += 1;
      target.lines.push({ kind: "del", oldLine, newLine: null, text: line });
      oldLine += 1;
      continue;
    }
    if (line.startsWith("index ") || line.startsWith("new file mode") || line.startsWith("deleted file mode") || line.startsWith("\\ No newline")) {
      target.lines.push({ kind: "meta", oldLine: null, newLine: null, text: line });
      continue;
    }
    if (oldLine > 0 || newLine > 0 || line.startsWith(" ")) {
      target.lines.push({
        kind: "ctx",
        oldLine: oldLine > 0 ? oldLine : null,
        newLine: newLine > 0 ? newLine : null,
        text: line
      });
      if (oldLine > 0) oldLine += 1;
      if (newLine > 0) newLine += 1;
    }
  }
  return files;
}

export function stripAnsiAndFormatLog(rawContent: string): ScrubbedLogLine[] {
  const cleaned = rawContent.replace(ANSI_PATTERN, "");
  if (!cleaned) return [];
  return cleaned.split(/\r?\n/).map((text, idx) => ({
    lineNumber: idx + 1,
    text,
    hasRedaction: text.includes("[REDACTED_CREDENTIAL]")
  }));
}

export function parseScmUrlParams(search: string): ScmUrlParams {
  const q = new URLSearchParams(search.startsWith("?") ? search.slice(1) : search);
  const rawTab = q.get("scmTab") ?? "";
  const tab: ScmTab = SCM_TAB_SET.has(rawTab) ? (rawTab as ScmTab) : "overview";
  return {
    tab,
    conn: q.get("scmConn") ?? "",
    repo: q.get("scmRepo") ?? "",
    branch: q.get("scmBranch") ?? "",
    sha: q.get("scmSha") ?? "",
    run: q.get("scmRun") ?? "",
    job: q.get("scmJob") ?? ""
  };
}

export function serializeScmUrlParams(params: Partial<ScmUrlParams>, existingSearch = ""): string {
  const q = new URLSearchParams(existingSearch.startsWith("?") ? existingSearch.slice(1) : existingSearch);
  for (const key of [...q.keys()]) {
    if (SENSITIVE_QUERY_KEYS.has(key.toLowerCase())) {
      q.delete(key);
    }
  }
  const setOrDelete = (key: string, val: string | undefined) => {
    if (val && val.trim()) q.set(key, val.trim());
    else q.delete(key);
  };
  if (params.tab !== undefined) setOrDelete("scmTab", params.tab);
  if (params.conn !== undefined) setOrDelete("scmConn", params.conn);
  if (params.repo !== undefined) setOrDelete("scmRepo", params.repo);
  if (params.branch !== undefined) setOrDelete("scmBranch", params.branch);
  if (params.sha !== undefined) setOrDelete("scmSha", params.sha);
  if (params.run !== undefined) setOrDelete("scmRun", params.run);
  if (params.job !== undefined) setOrDelete("scmJob", params.job);
  const out = q.toString();
  return out ? `?${out}` : "";
}

export function resolveRepositoryLabel(repos: readonly Repository[], repositoryId: string): string {
  const found = repos.find((r) => r.publicId === repositoryId);
  return found ? `${found.owner}/${found.name}` : repositoryId;
}

export function computeKpiSummary(state: SourceControlIntegrationState): KpiSummary {
  const activeConnections = state.connections.filter((c) => c.state === "ACTIVE").length;
  const ciTotal = state.workflowRuns.length + state.runs.length;
  const wfPassed = state.workflowRuns.filter(
    (r) => r.status.toLowerCase() === "completed" && r.conclusion?.toLowerCase() === "success"
  ).length;
  const extPassed = state.runs.filter((r) => r.state === "SUCCEEDED").length;
  return {
    activeConnections,
    totalConnections: state.connections.length,
    loadedRepositories: state.repos.length,
    repositoriesHasMore: state.reposHasMore,
    branchProtected: Boolean(state.protection),
    requiredApprovals: state.protection?.requiredApprovals ?? 0,
    ciPassed: wfPassed + extPassed,
    ciTotal,
    workspaceState: state.localStatus ? state.localStatus.state : "Not cloned",
    workspaceClean: state.localStatus ? state.localStatus.clean : true,
    dlqCount: state.dlqItems.length
  };
}

type SliceKey = keyof SliceLoadingState;

export class SourceControlIntegrationController extends BaseController<SourceControlIntegrationState> {
  private readonly seqBySlice = new Map<SliceKey, number>();
  private readonly abortBySlice = new Map<SliceKey, AbortController>();
  private readonly pollSeqByKey = new Map<string, number>();
  private readonly pollAbortByKey = new Map<string, AbortController>();

  constructor(
    state: SourceControlIntegrationState,
    private readonly api: SourceControlHttpAdapter,
    private readonly secretRefsPort?: SecretRefsPort,
    private readonly onUpdate?: () => void
  ) {
    super(state);
  }

  public dispose(): void {
    for (const ac of this.abortBySlice.values()) ac.abort();
    this.abortBySlice.clear();
    this.abortPollers();
  }

  private abortPollers(): void {
    for (const ac of this.pollAbortByKey.values()) ac.abort();
    this.pollAbortByKey.clear();
  }

  private beginPoll(key: string): { seq: number; signal: AbortSignal } {
    this.pollAbortByKey.get(key)?.abort();
    const seq = (this.pollSeqByKey.get(key) ?? 0) + 1;
    this.pollSeqByKey.set(key, seq);
    const ac = new AbortController();
    this.pollAbortByKey.set(key, ac);
    return { seq, signal: ac.signal };
  }

  private isPollCurrent(key: string, seq: number, repoId: string, signal: AbortSignal): boolean {
    return !signal.aborted && this.pollSeqByKey.get(key) === seq && this.state.selectedRepo === repoId;
  }

  public setTab(tab: ScmTab): void {
    this.state.activeTab = tab;
    this.emit();
  }

  public clearNotice(): void {
    this.state.notice = null;
    this.emit();
  }

  public pickCommitForBuild(ref: string, commitSha: string): void {
    this.state.pickedBuildTarget = { ref, commitSha };
    this.state.activeTab = "actions";
    this.state.notice = {
      ok: true,
      text: `Commit ${commitSha.slice(0, 8)} selected for CI execution.`
    };
    this.emit();
  }

  public async bootstrap(token: string, initialParams?: Partial<ScmUrlParams>): Promise<void> {
    if (!token) return;
    if (initialParams?.tab) this.state.activeTab = initialParams.tab;
    const { seq, signal } = this.beginSlice("bootstrap");
    this.setPending();
    this.emit();
    const [providersRes, connRes, repoRes, dlqRes, secretPaths] = await Promise.all([
      this.api.providers(token, signal),
      this.api.connectionsPage(token, "", 30, "", signal),
      this.api.repositoriesPage(token, { limit: 30 }, signal),
      this.api.deadLettersPage(token, "", 30, signal),
      this.secretRefsPort ? this.secretRefsPort.listActiveSecretPaths(token).catch(() => []) : Promise.resolve([])
    ]);
    if (!this.isCurrent("bootstrap", seq)) return;
    this.endSlice("bootstrap", seq);
    if (!providersRes.success) {
      this.failWith(providersRes.error);
      return;
    }
    this.state.providers = providersRes.data;
    this.state.secretPaths = [...secretPaths];
    if (connRes.success) {
      this.state.connections = [...connRes.data.items];
      this.state.connectionsCursor = connRes.data.nextCursor;
      this.state.connectionsHasMore = connRes.data.hasMore;
    } else {
      this.failWith(connRes.error);
    }
    if (repoRes.success) {
      this.state.repos = [...repoRes.data.items];
      this.state.reposCursor = repoRes.data.nextCursor;
      this.state.reposHasMore = repoRes.data.hasMore;
    } else {
      this.failWith(repoRes.error);
    }
    if (dlqRes.success) {
      this.state.dlqItems = [...dlqRes.data.items];
      this.state.dlqCursor = dlqRes.data.nextCursor;
      this.state.dlqHasMore = dlqRes.data.hasMore;
    }
    if (initialParams?.conn && this.state.connections.some((c) => c.publicId === initialParams.conn)) {
      this.state.selectedConn = initialParams.conn;
    } else if (!this.state.selectedConn && this.state.connections[0]) {
      this.state.selectedConn = this.state.connections[0].publicId;
    }
    const targetRepo = initialParams?.repo && this.state.repos.some((r) => r.publicId === initialParams.repo)
      ? initialParams.repo
      : this.state.selectedRepo || this.state.repos[0]?.publicId || "";
    this.setSuccess();
    this.emit();
    if (targetRepo) {
      await this.selectRepository(token, targetRepo, {
        branch: initialParams?.branch,
        sha: initialParams?.sha,
        runId: initialParams?.run,
        jobId: initialParams?.job
      });
    }
  }

  public async loadConnectionsContext(token: string): Promise<void> {
    if (!token) return;
    const { seq, signal } = this.beginSlice("bootstrap");
    this.setPending();
    this.emit();
    const [providersRes, connRes, secretPaths] = await Promise.all([
      this.api.providers(token, signal),
      this.api.connectionsPage(token, "", 30, "", signal),
      this.secretRefsPort ? this.secretRefsPort.listActiveSecretPaths(token).catch(() => []) : Promise.resolve([])
    ]);
    if (!this.isCurrent("bootstrap", seq)) return;
    this.endSlice("bootstrap", seq);
    if (!providersRes.success) {
      this.failWith(providersRes.error);
      return;
    }
    this.state.providers = providersRes.data;
    this.state.secretPaths = [...secretPaths];
    if (connRes.success) {
      this.state.connections = [...connRes.data.items];
      this.state.connectionsCursor = connRes.data.nextCursor;
      this.state.connectionsHasMore = connRes.data.hasMore;
    } else {
      this.failWith(connRes.error);
    }
    if (!this.state.selectedConn && this.state.connections[0]) {
      this.state.selectedConn = this.state.connections[0].publicId;
    }
    this.setSuccess();
    this.emit();
  }

  public async loadConnections(token: string, stateFilter = "", append = false): Promise<void> {
    if (!token) return;
    const cursor = append ? this.state.connectionsCursor : "";
    const { seq, signal } = this.beginSlice("connections");
    this.emit();
    const res = await this.api.connectionsPage(token, cursor, 30, stateFilter, signal);
    if (!this.isCurrent("connections", seq)) return;
    this.endSlice("connections", seq);
    if (!res.success) {
      this.failWith(res.error);
      return;
    }
    this.state.connections = append ? [...this.state.connections, ...res.data.items] : [...res.data.items];
    this.state.connectionsCursor = res.data.nextCursor;
    this.state.connectionsHasMore = res.data.hasMore;
    this.emit();
  }

  public async reloadConnection(token: string, connectionId: string): Promise<void> {
    if (!token || !connectionId) return;
    const { seq, signal } = this.beginSlice("connections");
    this.emit();
    const res = await this.api.connection(token, connectionId, signal);
    if (!this.isCurrent("connections", seq)) return;
    this.endSlice("connections", seq);
    if (!res.success) {
      this.failWith(res.error, "connection");
      return;
    }
    this.state.connections = mergeById(this.state.connections, res.data);
    this.state.notice = { ok: true, text: `Reloaded latest connection ${res.data.name} (v${res.data.version}).` };
    this.emit();
  }

  public async detectUrl(token: string, url: string): Promise<Detection | null> {
    if (!token || !url.trim()) return null;
    const res = await this.api.detect(token, url.trim());
    if (!res.success) {
      this.failWith(res.error);
      return null;
    }
    return res.data;
  }

  public async exchangeGitHubOAuth(token: string, draft: GitHubOAuthExchangeDraft): Promise<boolean> {
    if (!token) return false;
    const { seq } = this.beginSlice("mutating");
    this.emit();
    const res = await this.api.exchangeGitHubOAuth(token, draft);
    if (!this.isCurrent("mutating", seq)) return false;
    this.endSlice("mutating", seq);
    if (!res.success) {
      this.failWith(res.error);
      return false;
    }
    if (!this.state.secretPaths.includes(res.data.credentialRef)) {
      this.state.secretPaths = [res.data.credentialRef, ...this.state.secretPaths];
    }
    this.state.notice = {
      ok: true,
      text: `GitHub OAuth linked for @${res.data.login}. Stored as secret ${res.data.credentialRef}.`
    };
    this.emit();
    return true;
  }

  public async createConnection(token: string, draft: ConnectionDraft): Promise<Connection | null> {
    if (!token) return null;
    const { seq } = this.beginSlice("mutating");
    this.emit();
    const res = await this.api.createConnection(token, draft);
    if (!this.isCurrent("mutating", seq)) return null;
    this.endSlice("mutating", seq);
    if (!res.success) {
      this.failWith(res.error);
      return null;
    }
    this.state.connections = mergeById(this.state.connections, res.data);
    this.state.selectedConn = res.data.publicId;
    this.state.notice = { ok: true, text: `Connection "${res.data.name}" verified and saved.` };
    this.emit();
    return res.data;
  }

  public async updateConnection(
    token: string,
    connection: Connection,
    draft: ConnectionUpdateDraft
  ): Promise<Connection | null> {
    if (!token) return null;
    const { seq } = this.beginSlice("mutating");
    this.emit();
    const res = await this.api.updateConnection(token, connection.publicId, connection.version, draft);
    if (!this.isCurrent("mutating", seq)) return null;
    this.endSlice("mutating", seq);
    if (!res.success) {
      this.failWith(res.error, "connection");
      return null;
    }
    this.state.connections = mergeById(this.state.connections, res.data);
    this.state.notice = { ok: true, text: `Connection "${res.data.name}" updated to v${res.data.version}.` };
    this.emit();
    return res.data;
  }

  public async runConnectionAction(
    token: string,
    connection: Connection,
    action: ConnectionAction
  ): Promise<boolean> {
    if (!token) return false;
    const { seq } = this.beginSlice("mutating");
    this.emit();
    const res = await this.api.act(token, connection, action);
    if (!this.isCurrent("mutating", seq)) return false;
    this.endSlice("mutating", seq);
    if (!res.success) {
      this.failWith(res.error, "connection");
      return false;
    }
    this.state.connections = mergeById(this.state.connections, res.data);
    this.state.notice = { ok: true, text: `Connection "${res.data.name}" is now ${res.data.state}.` };
    this.emit();
    return true;
  }

  public async loadOrgs(token: string, connectionId: string, append = false): Promise<void> {
    if (!token || !connectionId) return;
    const cursor = append ? this.state.orgsCursor : "";
    const { seq, signal } = this.beginSlice("orgs");
    this.emit();
    const res = await this.api.organizationsPage(token, connectionId, cursor, 30, signal);
    if (!this.isCurrent("orgs", seq)) return;
    this.endSlice("orgs", seq);
    if (!res.success) {
      this.failWith(res.error);
      return;
    }
    this.state.orgs = append ? [...this.state.orgs, ...res.data.items] : [...res.data.items];
    this.state.orgsCursor = res.data.nextCursor;
    this.state.orgsHasMore = res.data.hasMore;
    this.emit();
  }

  public async loadRemoteRepos(
    token: string,
    connectionId: string,
    opts: Readonly<{ org?: string; hard?: boolean; append?: boolean }> = {}
  ): Promise<void> {
    if (!token || !connectionId) return;
    const cursor = opts.append ? this.state.remoteReposCursor : "";
    const { seq, signal } = this.beginSlice("remoteRepos");
    this.emit();
    const res = await this.api.remoteRepositoriesPage(
      token,
      connectionId,
      { org: opts.org, cursor, limit: 30, hard: opts.hard },
      signal
    );
    if (!this.isCurrent("remoteRepos", seq)) return;
    this.endSlice("remoteRepos", seq);
    if (!res.success) {
      this.failWith(res.error);
      return;
    }
    this.state.remoteRepos = opts.append ? [...this.state.remoteRepos, ...res.data.items] : [...res.data.items];
    this.state.remoteReposCursor = res.data.nextCursor;
    this.state.remoteReposHasMore = res.data.hasMore;
    this.emit();
  }

  public async syncRepos(token: string, connectionId: string, draft: SyncRepositoriesDraft): Promise<boolean> {
    if (!token || !connectionId) return false;
    const { seq } = this.beginSlice("mutating");
    this.emit();
    const res = await this.api.syncConnectionRepositories(token, connectionId, draft);
    if (!this.isCurrent("mutating", seq)) return false;
    this.endSlice("mutating", seq);
    if (!res.success) {
      this.failWith(res.error);
      return false;
    }
    let next = [...this.state.repos];
    const { repositories, warnings } = res.data;
    for (const r of repositories) next = mergeById(next, r);
    this.state.repos = next;
    this.state.notice = { ok: warnings.length === 0, text: [`Synchronized ${repositories.length} repositories.`, ...warnings].join(" ") };
    this.emit();
    return true;
  }

  public async loadRepos(token: string, connectionId = "", append = false): Promise<void> {
    if (!token) return;
    const cursor = append ? this.state.reposCursor : "";
    const { seq, signal } = this.beginSlice("repos");
    this.emit();
    const res = await this.api.repositoriesPage(token, { connectionId, cursor, limit: 30 }, signal);
    if (!this.isCurrent("repos", seq)) return;
    this.endSlice("repos", seq);
    if (!res.success) {
      this.failWith(res.error);
      return;
    }
    this.state.repos = append ? [...this.state.repos, ...res.data.items] : [...res.data.items];
    this.state.reposCursor = res.data.nextCursor;
    this.state.reposHasMore = res.data.hasMore;
    this.emit();
  }

  public async reloadRepository(token: string, repoId: string): Promise<void> {
    if (!token || !repoId) return;
    const { seq, signal } = this.beginSlice("repos");
    this.emit();
    const res = await this.api.repository(token, repoId, signal);
    if (!this.isCurrent("repos", seq)) return;
    this.endSlice("repos", seq);
    if (!res.success) {
      this.failWith(res.error, "repository");
      return;
    }
    this.state.repos = mergeById(this.state.repos, res.data);
    this.state.notice = { ok: true, text: `Reloaded repository ${res.data.owner}/${res.data.name} (v${res.data.version}).` };
    this.emit();
  }

  public async registerRepo(token: string, draft: RepositoryDraft): Promise<Repository | null> {
    if (!token) return null;
    const { seq } = this.beginSlice("mutating");
    this.emit();
    const res = await this.api.registerRepository(token, draft);
    if (!this.isCurrent("mutating", seq)) return null;
    this.endSlice("mutating", seq);
    if (!res.success) {
      this.failWith(res.error);
      return null;
    }
    this.state.repos = mergeById(this.state.repos, res.data);
    this.state.notice = { ok: true, text: `Repository ${res.data.owner}/${res.data.name} registered. Next: deploy it under Deployments.` };
    this.emit();
    await this.selectRepository(token, res.data.publicId);
    return res.data;
  }

  public async deleteRepo(token: string, repo: Repository): Promise<boolean> {
    if (!token) return false;
    const { seq } = this.beginSlice("mutating");
    this.emit();
    const res = await this.api.deleteRepository(token, repo);
    if (!this.isCurrent("mutating", seq)) return false;
    this.endSlice("mutating", seq);
    if (!res.success) {
      this.failWith(res.error, "repository");
      return false;
    }
    this.state.repos = this.state.repos.filter((r) => r.publicId !== repo.publicId);
    if (this.state.selectedRepo === repo.publicId) {
      this.state.selectedRepo = "";
      clearRepositoryScopedState(this.state);
    }
    this.state.notice = { ok: true, text: `Repository ${repo.owner}/${repo.name} removed.` };
    this.emit();
    return true;
  }

  public async rotateWebhookSecret(token: string, repo: Repository): Promise<boolean> {
    if (!token) return false;
    const { seq } = this.beginSlice("mutating");
    this.emit();
    const res = await this.api.rotateWebhookSecret(token, repo);
    if (!this.isCurrent("mutating", seq)) return false;
    this.endSlice("mutating", seq);
    if (!res.success) {
      this.failWith(res.error, "repository");
      return false;
    }
    this.state.repos = mergeById(this.state.repos, res.data);
    this.state.notice = { ok: true, text: `Webhook secret rotated for ${res.data.owner}/${res.data.name}.` };
    this.emit();
    return true;
  }

  public async selectConnection(token: string, connectionId: string): Promise<void> {
    this.state.selectedConn = connectionId;
    this.state.orgs = [];
    this.state.orgsCursor = "";
    this.state.orgsHasMore = false;
    this.state.remoteRepos = [];
    this.state.remoteReposCursor = "";
    this.state.remoteReposHasMore = false;
    this.emit();
    if (!token || !connectionId) return;
    const firstRepo = this.state.repos.find((r) => r.connectionId === connectionId);
    if (firstRepo && firstRepo.publicId !== this.state.selectedRepo) {
      await this.selectRepository(token, firstRepo.publicId);
    }
  }

  public async selectRepository(
    token: string,
    repoId: string,
    deepLink?: { branch?: string; sha?: string; runId?: string; jobId?: string }
  ): Promise<void> {
    this.abortPollers();
    this.state.selectedRepo = repoId;
    clearRepositoryScopedState(this.state);
    const repo = this.state.repos.find((r) => r.publicId === repoId);
    if (repo) this.state.selectedConn = repo.connectionId;
    this.emit();
    if (!token || !repoId) return;

    const bSlice = this.beginSlice("branches");
    const cSlice = this.beginSlice("ciBindings");
    const wSlice = this.beginSlice("workflows");
    const wrSlice = this.beginSlice("workflowRuns");
    const lSlice = this.beginSlice("local");
    this.emit();

    const [branchesRes, bindingsRes, wfRes, runsRes, localStatusRes, localJobsRes] = await Promise.all([
      this.api.branchesPage(token, repoId, "", 30, bSlice.signal),
      allPages((c) => this.api.ciBindingsPage(token, repoId, c, 30, cSlice.signal)),
      this.api.workflowsPage(token, repoId, "", 30, wSlice.signal),
      this.api.workflowRunsPage(token, repoId, { ...this.state.workflowFilters, limit: 30 }, wrSlice.signal),
      this.api.localStatus(token, repoId, lSlice.signal),
      this.api.localJobsPage(token, repoId, { status: this.state.localJobStatusFilter, limit: 30 }, lSlice.signal)
    ]);

    if (this.isCurrent("branches", bSlice.seq)) {
      this.endSlice("branches", bSlice.seq);
      if (branchesRes.success) {
        this.state.branches = [...branchesRes.data.items];
        this.state.branchesCursor = branchesRes.data.nextCursor;
        this.state.branchesHasMore = branchesRes.data.hasMore;
      } else {
        this.failWith(branchesRes.error);
      }
    }

    if (this.isCurrent("ciBindings", cSlice.seq)) {
      this.endSlice("ciBindings", cSlice.seq);
      if (bindingsRes.success) {
        this.state.bindings = [...bindingsRes.data.items];
        if (this.state.bindings[0]) {
          this.state.selectedBinding = this.state.bindings[0].publicId;
        }
      }
    }

    if (this.isCurrent("workflows", wSlice.seq)) {
      this.endSlice("workflows", wSlice.seq);
      if (wfRes.success) {
        this.state.workflows = [...wfRes.data.items];
        this.state.workflowsCursor = wfRes.data.nextCursor;
        this.state.workflowsHasMore = wfRes.data.hasMore;
      }
    }

    if (this.isCurrent("workflowRuns", wrSlice.seq)) {
      this.endSlice("workflowRuns", wrSlice.seq);
      if (runsRes.success) {
        this.state.workflowRuns = [...runsRes.data.items];
        this.state.workflowRunsCursor = runsRes.data.nextCursor;
        this.state.workflowRunsHasMore = runsRes.data.hasMore;
      }
    }

    if (this.isCurrent("local", lSlice.seq)) {
      this.endSlice("local", lSlice.seq);
      this.state.localStatus = localStatusRes.success ? localStatusRes.data : null;
      if (localJobsRes.success) {
        this.state.localJobs = [...localJobsRes.data.items];
        this.state.localJobsCursor = localJobsRes.data.nextCursor;
        this.state.localJobsHasMore = localJobsRes.data.hasMore;
      }
    }

    const pickedBranch =
      (deepLink?.branch && this.state.branches.some((b) => b.name === deepLink.branch) ? deepLink.branch : "") ||
      this.state.branches.find((b) => b.isDefault)?.name ||
      repo?.defaultBranch ||
      this.state.branches[0]?.name ||
      "";
    this.emit();

    const followups: Promise<void>[] = [];
    if (pickedBranch) followups.push(this.selectBranch(token, pickedBranch, deepLink?.sha));
    else if (deepLink?.sha) followups.push(this.inspectCommit(token, deepLink.sha));
    if (this.state.selectedBinding) followups.push(this.loadCiRuns(token, this.state.selectedBinding));
    if (deepLink?.runId) followups.push(this.inspectWorkflowRun(token, deepLink.runId));
    if (deepLink?.jobId) followups.push(this.inspectLocalJob(token, deepLink.jobId));
    await Promise.all(followups);
  }

  public async loadMoreBranches(token: string): Promise<void> {
    if (!token || !this.state.selectedRepo || !this.state.branchesHasMore) return;
    const { seq, signal } = this.beginSlice("branches");
    this.emit();
    const res = await this.api.branchesPage(token, this.state.selectedRepo, this.state.branchesCursor, 30, signal);
    if (!this.isCurrent("branches", seq)) return;
    this.endSlice("branches", seq);
    if (!res.success) {
      this.failWith(res.error);
      return;
    }
    this.state.branches = [...this.state.branches, ...res.data.items];
    this.state.branchesCursor = res.data.nextCursor;
    this.state.branchesHasMore = res.data.hasMore;
    this.emit();
  }

  public async selectBranch(token: string, branchName: string, deepLinkSha?: string): Promise<void> {
    const repoId = this.state.selectedRepo;
    clearBranchAndCommitState(this.state);
    this.state.branch = branchName;
    this.emit();
    if (!token || !repoId || !branchName) return;

    const pSlice = this.beginSlice("protection");
    const cSlice = this.beginSlice("commits");
    this.emit();

    const [detailRes, protRes, commitsRes] = await Promise.all([
      this.api.branchDetail(token, repoId, branchName, pSlice.signal),
      this.api.branchProtection(token, repoId, branchName, pSlice.signal),
      this.api.commitsPage(token, repoId, { branch: branchName, ...this.state.commitFilters, limit: 30 }, cSlice.signal)
    ]);

    if (this.isCurrent("protection", pSlice.seq)) {
      this.endSlice("protection", pSlice.seq);
      this.state.branchDetail = detailRes.success ? detailRes.data : null;
      this.state.protection = protRes.success ? protRes.data : null;
      if (!protRes.success && protRes.error.status !== 404 && protRes.error.code !== "ABORTED") {
        this.failWith(protRes.error);
      }
    }

    if (this.isCurrent("commits", cSlice.seq)) {
      this.endSlice("commits", cSlice.seq);
      if (commitsRes.success) {
        this.state.commits = [...commitsRes.data.items];
        this.state.nextCommits = commitsRes.data.nextCursor;
        this.state.commitsHasMore = commitsRes.data.hasMore;
      } else {
        this.failWith(commitsRes.error);
      }
    }
    this.emit();

    const shaToInspect = deepLinkSha || this.state.commits[0]?.sha || "";
    if (shaToInspect && this.state.activeTab === "commits") {
      await this.inspectCommit(token, shaToInspect);
    } else if (deepLinkSha) {
      await this.inspectCommit(token, deepLinkSha);
    }
  }

  public async compareRefs(token: string, base: string, head: string): Promise<void> {
    const repoId = this.state.selectedRepo;
    if (!token || !repoId) return;
    const { seq, signal } = this.beginSlice("compare");
    this.emit();
    const res = await this.api.compareRefs(token, repoId, base, head, signal);
    if (!this.isCurrent("compare", seq)) return;
    this.endSlice("compare", seq);
    if (!res.success) {
      this.failWith(res.error);
      return;
    }
    this.state.compareResult = res.data;
    this.emit();
  }

  public async loadCommits(token: string, filters?: Partial<CommitFilters>, append = false): Promise<void> {
    const repoId = this.state.selectedRepo;
    if (!token || !repoId || !this.state.branch) return;
    if (filters && !append) {
      this.state.commitFilters = { ...DEFAULT_COMMIT_FILTERS, ...this.state.commitFilters, ...filters };
    }
    const cursor = append ? this.state.nextCommits : "";
    const { seq, signal } = this.beginSlice("commits");
    this.emit();
    const res = await this.api.commitsPage(
      token,
      repoId,
      { branch: this.state.branch, ...this.state.commitFilters, cursor, limit: 30 },
      signal
    );
    if (!this.isCurrent("commits", seq)) return;
    this.endSlice("commits", seq);
    if (!res.success) {
      this.failWith(res.error);
      return;
    }
    this.state.commits = append ? [...this.state.commits, ...res.data.items] : [...res.data.items];
    this.state.nextCommits = res.data.nextCursor;
    this.state.commitsHasMore = res.data.hasMore;
    this.emit();
  }

  public async inspectCommit(token: string, sha: string): Promise<void> {
    const repoId = this.state.selectedRepo;
    if (!token || !repoId || !sha) return;
    clearCommitDetailState(this.state);
    this.state.selectedSha = sha;
    const { seq, signal } = this.beginSlice("commitDetail");
    this.emit();

    const [detailRes, filesRes, diffRes, prsRes, wfsRes] = await Promise.all([
      this.api.commitDetail(token, repoId, sha, signal),
      this.api.commitFilesPage(token, repoId, sha, "", 30, signal),
      this.api.commitDiff(token, repoId, sha, signal),
      allPages((c) => this.api.commitPullRequestsPage(token, repoId, sha, c, 30, signal)),
      allPages((c) => this.api.commitWorkflowsPage(token, repoId, sha, c, 30, signal))
    ]);
    if (!this.isCurrent("commitDetail", seq)) return;
    this.endSlice("commitDetail", seq);

    if (detailRes.success) this.state.commitDetail = detailRes.data;
    else this.failWith(detailRes.error);

    if (filesRes.success) {
      this.state.commitFiles = [...filesRes.data.items];
      this.state.commitFilesCursor = filesRes.data.nextCursor;
      this.state.commitFilesHasMore = filesRes.data.hasMore;
    }
    if (diffRes.success) this.state.commitDiff = diffRes.data;
    if (prsRes.success) this.state.commitPrs = [...prsRes.data.items];
    if (wfsRes.success) this.state.commitWorkflows = [...wfsRes.data.items];
    this.emit();
  }

  public async loadMoreCommitFiles(token: string): Promise<void> {
    const repoId = this.state.selectedRepo;
    const sha = this.state.selectedSha;
    if (!token || !repoId || !sha || !this.state.commitFilesHasMore) return;
    const { seq, signal } = this.beginSlice("commitDetail");
    this.emit();
    const res = await this.api.commitFilesPage(token, repoId, sha, this.state.commitFilesCursor, 30, signal);
    if (!this.isCurrent("commitDetail", seq)) return;
    this.endSlice("commitDetail", seq);
    if (!res.success) {
      this.failWith(res.error);
      return;
    }
    this.state.commitFiles = [...this.state.commitFiles, ...res.data.items];
    this.state.commitFilesCursor = res.data.nextCursor;
    this.state.commitFilesHasMore = res.data.hasMore;
    this.emit();
  }

  public async loadWorkflows(token: string, append = false): Promise<void> {
    const repoId = this.state.selectedRepo;
    if (!token || !repoId) return;
    const cursor = append ? this.state.workflowsCursor : "";
    const { seq, signal } = this.beginSlice("workflows");
    this.emit();
    const res = await this.api.workflowsPage(token, repoId, cursor, 30, signal);
    if (!this.isCurrent("workflows", seq)) return;
    this.endSlice("workflows", seq);
    if (!res.success) {
      this.failWith(res.error);
      return;
    }
    this.state.workflows = append ? [...this.state.workflows, ...res.data.items] : [...res.data.items];
    this.state.workflowsCursor = res.data.nextCursor;
    this.state.workflowsHasMore = res.data.hasMore;
    this.emit();
  }

  public async loadWorkflowRuns(
    token: string,
    filters?: Partial<WorkflowRunFilters>,
    append = false
  ): Promise<void> {
    const repoId = this.state.selectedRepo;
    if (!token || !repoId) return;
    if (filters && !append) {
      this.state.workflowFilters = { ...DEFAULT_WORKFLOW_FILTERS, ...this.state.workflowFilters, ...filters };
    }
    const cursor = append ? this.state.workflowRunsCursor : "";
    const { seq, signal } = this.beginSlice("workflowRuns");
    this.emit();
    const res = await this.api.workflowRunsPage(
      token,
      repoId,
      { ...this.state.workflowFilters, cursor, limit: 30 },
      signal
    );
    if (!this.isCurrent("workflowRuns", seq)) return;
    this.endSlice("workflowRuns", seq);
    if (!res.success) {
      this.failWith(res.error);
      return;
    }
    this.state.workflowRuns = append ? [...this.state.workflowRuns, ...res.data.items] : [...res.data.items];
    this.state.workflowRunsCursor = res.data.nextCursor;
    this.state.workflowRunsHasMore = res.data.hasMore;
    this.emit();
  }

  public async inspectWorkflowRun(token: string, runId: string, jobId?: string): Promise<void> {
    const repoId = this.state.selectedRepo;
    if (!token || !repoId || !runId) return;
    clearWorkflowRunDetailState(this.state);
    this.state.selectedRunId = runId;
    this.state.selectedJobId = jobId ?? "";
    const { seq, signal } = this.beginSlice("runDetail");
    this.emit();

    const [runRes, jobsRes, logsRes, artsRes] = await Promise.all([
      this.api.workflowRun(token, repoId, runId, signal),
      allPages((c) => this.api.workflowRunJobsPage(token, repoId, runId, c, 30, signal)),
      this.api.workflowRunLogs(token, repoId, runId, jobId, signal),
      allPages((c) => this.api.workflowRunArtifactsPage(token, repoId, runId, c, 30, signal))
    ]);
    if (!this.isCurrent("runDetail", seq)) return;
    this.endSlice("runDetail", seq);

    if (runRes.success) {
      this.state.runDetail = runRes.data;
      this.state.workflowRuns = this.state.workflowRuns.some((r) => r.runId === runRes.data.runId)
        ? this.state.workflowRuns.map((r) => (r.runId === runRes.data.runId ? runRes.data : r))
        : this.state.workflowRuns;
    } else {
      this.failWith(runRes.error);
    }
    if (jobsRes.success) this.state.runJobs = [...jobsRes.data.items];
    if (logsRes.success) this.state.runLogs = logsRes.data;
    if (artsRes.success) this.state.runArtifacts = [...artsRes.data.items];
    this.emit();
  }

  public async loadJobLogs(token: string, runId: string, jobId?: string): Promise<void> {
    const repoId = this.state.selectedRepo;
    if (!token || !repoId || !runId) return;
    this.state.selectedJobId = jobId ?? "";
    const { seq, signal } = this.beginSlice("runDetail");
    this.emit();
    const logsRes = await this.api.workflowRunLogs(token, repoId, runId, jobId, signal);
    if (!this.isCurrent("runDetail", seq)) return;
    this.endSlice("runDetail", seq);
    if (logsRes.success) this.state.runLogs = logsRes.data;
    else this.failWith(logsRes.error);
    this.emit();
  }

  public async pollActiveWorkflowRun(token: string): Promise<void> {
    const repoId = this.state.selectedRepo;
    if (!token || !repoId) return;
    if (this.state.selectedRunId) {
      const selectedRunId = this.state.selectedRunId;
      const selected = this.state.workflowRuns.find((r) => r.runId === selectedRunId) ?? this.state.runDetail;
      if (selected && isWorkflowRunActive(selected)) {
        const { seq, signal } = this.beginPoll("workflowRun");
        const [runRes, jobsRes] = await Promise.all([
          this.api.workflowRun(token, repoId, selectedRunId, signal),
          allPages((c) => this.api.workflowRunJobsPage(token, repoId, selectedRunId, c, 30, signal))
        ]);
        if (!this.isPollCurrent("workflowRun", seq, repoId, signal) || this.state.selectedRunId !== selectedRunId) return;
        if (runRes.success) {
          this.state.runDetail = runRes.data;
          this.state.workflowRuns = this.state.workflowRuns.map((r) =>
            r.runId === runRes.data.runId ? runRes.data : r
          );
          if (!isWorkflowRunActive(runRes.data)) {
            this.state.inFlightActions = this.state.inFlightActions.filter((a) => a.runId !== runRes.data.runId);
          }
        }
        if (jobsRes.success) this.state.runJobs = [...jobsRes.data.items];
        this.emit();
        return;
      }
    }
    if (this.state.workflowRuns.some(isWorkflowRunActive) || this.state.inFlightActions.length > 0) {
      const { seq, signal } = this.beginPoll("workflowRuns");
      const runsRes = await this.api.workflowRunsPage(token, repoId, { ...this.state.workflowFilters, limit: 30 }, signal);
      if (!this.isPollCurrent("workflowRuns", seq, repoId, signal)) return;
      if (runsRes.success) {
        this.state.workflowRuns = [...runsRes.data.items];
        this.state.workflowRunsCursor = runsRes.data.nextCursor;
        this.state.workflowRunsHasMore = runsRes.data.hasMore;
        this.emit();
      }
    }
  }

  public async dispatchWorkflow(
    token: string,
    workflowId: string,
    ref: string,
    inputs: Readonly<Record<string, string>>
  ): Promise<boolean> {
    const repoId = this.state.selectedRepo;
    if (!token || !repoId) return false;
    const { seq } = this.beginSlice("mutating");
    this.emit();
    const res = await this.api.dispatchWorkflow(token, repoId, workflowId, ref, inputs);
    if (!this.isCurrent("mutating", seq)) return false;
    this.endSlice("mutating", seq);
    if (!res.success) {
      this.failWith(res.error);
      return false;
    }
    this.state.inFlightActions = [
      {
        operationId: res.data.operationId,
        kind: "dispatch",
        targetId: workflowId,
        status: res.data.status,
        workflowId: res.data.workflowId ?? workflowId,
        runId: res.data.runId,
        ref: res.data.ref ?? ref,
        replayed: res.data.replayed
      },
      ...this.state.inFlightActions
    ];
    this.state.notice = {
      ok: true,
      text: `Workflow dispatch ${res.data.status} (operation ${res.data.operationId}).`
    };
    this.emit();
    await this.loadWorkflowRuns(token);
    return true;
  }

  public async runWorkflowAction(
    token: string,
    runId: string,
    kind: "rerun" | "rerun-failed" | "cancel"
  ): Promise<boolean> {
    const repoId = this.state.selectedRepo;
    if (!token || !repoId) return false;
    const { seq } = this.beginSlice("mutating");
    this.emit();
    const res =
      kind === "rerun"
        ? await this.api.rerunWorkflow(token, repoId, runId)
        : kind === "rerun-failed"
          ? await this.api.rerunFailedJobs(token, repoId, runId)
          : await this.api.cancelWorkflowRun(token, repoId, runId);
    if (!this.isCurrent("mutating", seq)) return false;
    this.endSlice("mutating", seq);
    if (!res.success) {
      this.failWith(res.error);
      return false;
    }
    this.state.inFlightActions = [
      {
        operationId: res.data.operationId,
        kind,
        targetId: runId,
        status: res.data.status,
        runId: res.data.runId ?? runId,
        replayed: res.data.replayed
      },
      ...this.state.inFlightActions
    ];
    this.state.notice = {
      ok: true,
      text: `Workflow ${kind} ${res.data.status} (operation ${res.data.operationId}).`
    };
    this.emit();
    return true;
  }

  public async bindCi(token: string, draft: BindingDraft): Promise<boolean> {
    const repoId = this.state.selectedRepo;
    if (!token || !repoId) return false;
    const { seq } = this.beginSlice("mutating");
    this.emit();
    const res = await this.api.bindCi(token, repoId, draft);
    if (!this.isCurrent("mutating", seq)) return false;
    this.endSlice("mutating", seq);
    if (!res.success) {
      this.failWith(res.error);
      return false;
    }
    this.state.bindings = mergeById(this.state.bindings, res.data);
    this.state.selectedBinding = res.data.publicId;
    this.state.notice = { ok: true, text: `CI binding ${res.data.pipelineRef} created.` };
    this.emit();
    return true;
  }

  public async selectCiBinding(token: string, bindingId: string): Promise<void> {
    this.state.selectedBinding = bindingId;
    this.state.runs = [];
    this.emit();
    if (token && bindingId) await this.loadCiRuns(token, bindingId);
  }

  public async loadCiRuns(token: string, bindingId: string): Promise<void> {
    if (!token || !bindingId) return;
    const { seq, signal } = this.beginSlice("ciBindings");
    this.emit();
    const res = await allPages((c) => this.api.ciRunsPage(token, bindingId, c, 30, signal));
    if (!this.isCurrent("ciBindings", seq)) return;
    this.endSlice("ciBindings", seq);
    if (!res.success) {
      this.failWith(res.error);
      return;
    }
    this.state.runs = [...res.data.items];
    this.emit();
  }

  public async triggerCiRun(token: string, draft: TriggerDraft): Promise<boolean> {
    const binding = this.state.bindings.find((b) => b.publicId === this.state.selectedBinding);
    if (!token || !binding) return false;
    const { seq } = this.beginSlice("mutating");
    this.emit();
    const res = await this.api.trigger(token, binding, draft);
    if (!this.isCurrent("mutating", seq)) return false;
    this.endSlice("mutating", seq);
    if (!res.success) {
      this.failWith(res.error);
      return false;
    }
    this.state.runs = mergeById(this.state.runs, res.data);
    this.state.notice = { ok: true, text: `CI run ${res.data.publicId} queued.` };
    this.emit();
    return true;
  }

  public async pollActiveCiRuns(token: string): Promise<void> {
    const repoId = this.state.selectedRepo;
    const bindingId = this.state.selectedBinding;
    if (!token || !repoId) return;
    const activeRuns = this.state.runs.filter((r) => !isTerminal(r));
    if (!activeRuns.length) return;
    const { seq, signal } = this.beginPoll("ciRuns");
    const updates = await Promise.all(activeRuns.map((r) => this.api.ciRun(token, r.publicId, signal)));
    if (!this.isPollCurrent("ciRuns", seq, repoId, signal) || this.state.selectedBinding !== bindingId) return;
    let changed = false;
    for (const res of updates) {
      if (res.success) {
        this.state.runs = mergeById(this.state.runs, res.data);
        changed = true;
      }
    }
    if (changed) this.emit();
  }

  public async loadLocal(token: string, statusFilter?: string, append = false): Promise<void> {
    const repoId = this.state.selectedRepo;
    if (!token || !repoId) return;
    if (statusFilter !== undefined && !append) this.state.localJobStatusFilter = statusFilter;
    const cursor = append ? this.state.localJobsCursor : "";
    const { seq, signal } = this.beginSlice("local");
    this.emit();
    const [stRes, jobsRes] = await Promise.all([
      append ? Promise.resolve(null) : this.api.localStatus(token, repoId, signal),
      this.api.localJobsPage(token, repoId, { status: this.state.localJobStatusFilter, cursor, limit: 30 }, signal)
    ]);
    if (!this.isCurrent("local", seq)) return;
    this.endSlice("local", seq);
    if (stRes) {
      this.state.localStatus = stRes.success ? stRes.data : null;
      if (!stRes.success && stRes.error.status !== 404 && stRes.error.code !== "ABORTED") {
        this.failWith(stRes.error);
      }
    }
    if (jobsRes.success) {
      this.state.localJobs = append ? [...this.state.localJobs, ...jobsRes.data.items] : [...jobsRes.data.items];
      this.state.localJobsCursor = jobsRes.data.nextCursor;
      this.state.localJobsHasMore = jobsRes.data.hasMore;
    } else {
      this.failWith(jobsRes.error);
    }
    this.emit();
  }

  public async inspectLocalJob(token: string, jobId: string): Promise<void> {
    if (!token || !jobId) return;
    const { seq, signal } = this.beginSlice("localJob");
    this.emit();
    const res = await this.api.localJobDetail(token, jobId, signal);
    if (!this.isCurrent("localJob", seq)) return;
    this.endSlice("localJob", seq);
    if (!res.success) {
      this.failWith(res.error);
      return;
    }
    this.state.selectedJobDetail = res.data;
    this.state.localJobs = this.state.localJobs.some((j) => j.jobId === res.data.job.jobId)
      ? this.state.localJobs.map((j) => (j.jobId === res.data.job.jobId ? res.data.job : j))
      : [res.data.job, ...this.state.localJobs];
    this.emit();
  }

  public async pollActiveLocalJob(token: string): Promise<void> {
    const repoId = this.state.selectedRepo;
    if (!token || !repoId) return;
    const activeJob = this.state.selectedJobDetail?.job;
    if (activeJob && (activeJob.status === "QUEUED" || activeJob.status === "RUNNING")) {
      const { seq, signal } = this.beginPoll("localJob");
      const res = await this.api.localJobDetail(token, activeJob.jobId, signal);
      if (!this.isPollCurrent("localJob", seq, repoId, signal)) return;
      if (res.success) {
        this.state.selectedJobDetail = res.data;
        this.state.localJobs = this.state.localJobs.map((j) =>
          j.jobId === res.data.job.jobId ? res.data.job : j
        );
        if (res.data.job.status === "SUCCEEDED" || res.data.job.status === "FAILED") {
          const st = await this.api.localStatus(token, repoId, signal);
          if (!this.isPollCurrent("localJob", seq, repoId, signal)) return;
          if (st.success) this.state.localStatus = st.data;
        }
        this.emit();
      }
      return;
    }
    if (this.state.localJobs.some((j) => j.status === "QUEUED" || j.status === "RUNNING")) {
      await this.loadLocal(token);
    }
  }

  public async enqueueLocalGit(token: string, draft: LocalGitDraft): Promise<boolean> {
    const repoId = this.state.selectedRepo;
    if (!token || !repoId) return false;
    const { seq } = this.beginSlice("mutating");
    this.emit();
    const res = await this.api.enqueueLocalGit(token, repoId, draft);
    if (!this.isCurrent("mutating", seq)) return false;
    this.endSlice("mutating", seq);
    if (!res.success) {
      this.failWith(res.error);
      return false;
    }
    this.state.localJobs = [res.data, ...this.state.localJobs.filter((j) => j.jobId !== res.data.jobId)];
    this.state.notice = { ok: true, text: `Local Git job ${res.data.jobId} (${res.data.operation}) queued.` };
    this.emit();
    await this.inspectLocalJob(token, res.data.jobId);
    return true;
  }

  public async loadDlq(token: string, append = false): Promise<void> {
    if (!token) return;
    const cursor = append ? this.state.dlqCursor : "";
    const { seq, signal } = this.beginSlice("dlq");
    this.emit();
    const res = await this.api.deadLettersPage(token, cursor, 30, signal);
    if (!this.isCurrent("dlq", seq)) return;
    this.endSlice("dlq", seq);
    if (!res.success) {
      this.failWith(res.error);
      return;
    }
    this.state.dlqItems = append ? [...this.state.dlqItems, ...res.data.items] : [...res.data.items];
    this.state.dlqCursor = res.data.nextCursor;
    this.state.dlqHasMore = res.data.hasMore;
    this.emit();
  }

  public async replayDlq(token: string, id: string): Promise<boolean> {
    if (!token) return false;
    const { seq } = this.beginSlice("mutating");
    this.emit();
    const res = await this.api.replayDeadLetter(token, id);
    if (!this.isCurrent("mutating", seq)) return false;
    this.endSlice("mutating", seq);
    if (!res.success) {
      this.failWith(res.error);
      return false;
    }
    this.state.dlqItems = removeDeadLetterById(this.state.dlqItems, id);
    this.state.notice = { ok: true, text: `Dead-letter webhook ${id} re-queued for processing.` };
    this.emit();
    return true;
  }

  private beginSlice(slice: SliceKey): { seq: number; signal: AbortSignal } {
    this.abortBySlice.get(slice)?.abort();
    const controller = new AbortController();
    this.abortBySlice.set(slice, controller);
    const seq = (this.seqBySlice.get(slice) ?? 0) + 1;
    this.seqBySlice.set(slice, seq);
    this.state.loading = { ...this.state.loading, [slice]: true };
    return { seq, signal: controller.signal };
  }

  private isCurrent(slice: SliceKey, seq: number): boolean {
    return this.seqBySlice.get(slice) === seq;
  }

  private endSlice(slice: SliceKey, seq: number): void {
    if (this.isCurrent(slice, seq)) {
      this.state.loading = { ...this.state.loading, [slice]: false };
    }
  }

  private failWith(error: ScmError, reloadTarget: "connection" | "repository" | null = null): void {
    if (error.code === "ABORTED") return;
    this.state.notice = noticeFromScmError(error, reloadTarget);
    this.setFailure(error, error.traceId || undefined);
    this.emit();
  }

  private emit(): void {
    this.onUpdate?.();
  }
}
