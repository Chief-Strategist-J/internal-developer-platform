import { Result, ok, err } from "../../../shared/client-kernel/index";
import {
  ActionOutcome, API_BASE, BindingDraft, Branch, BranchProtection, CiBinding, CiRun, CommitDetail, CommitDiff,
  CommitFile, CommitPage, CommitPullRequest, CompareResult, Connection, ConnectionAction, ConnectionDraft,
  DeadLetterItem, Detection, ErrorKind, FieldProblem, LocalGitDraft, LocalGitJobDetail, LocalGitJobView,
  LocalGitStatus, PROBLEM_TEXT, Provider, Repository, RepositoryDraft, ScmError, TriggerDraft, Workflow,
  WorkflowArtifact, WorkflowJob, WorkflowLogsResult, WorkflowRunDetail
} from "../models/source-control-integration.model";

export const MAX_PAGES = 200;
const PROBLEM_JSON = "application/problem+json";

interface Envelope<T> { data?: T; meta?: { traceId?: string; page?: { nextCursor?: string; hasMore?: boolean } } }
interface Problem { title?: string; detail?: string; code?: string; retryable?: boolean; traceId?: string; errors?: FieldProblem[] }

const KIND_BY_STATUS: Readonly<Record<number, ErrorKind>> = {
  400: "invalid", 401: "unauthenticated", 403: "forbidden", 404: "not_found", 409: "conflict",
  412: "precondition_failed", 422: "unprocessable", 428: "precondition_required", 429: "rate_limited", 503: "unavailable"
};

export function parseRetryAfter(value: string | null, now = Date.now()): number | null {
  if (!value) return null;
  if (/^\d+$/.test(value.trim())) return Number(value);
  const at = Date.parse(value);
  return Number.isNaN(at) ? null : Math.max(0, Math.ceil((at - now) / 1000));
}

export function toScmError(status: number, problem: Problem | null, retryAfter: string | null): ScmError {
  const kind = KIND_BY_STATUS[status] ?? (status >= 500 ? "server" : "invalid");
  const code = problem?.code ?? "";
  const wait = parseRetryAfter(retryAfter);
  let message = PROBLEM_TEXT[code] ?? problem?.detail ?? problem?.title ?? `Request failed: HTTP ${status}`;
  if (wait !== null) message += ` Retry in ${wait}s.`;
  if (problem?.traceId) message += ` (trace ${problem.traceId})`;
  const retryable = problem?.retryable ?? (status === 429 || status === 503);
  return new ScmError(message, kind, status, code, retryable, problem?.traceId ?? "", wait, problem?.errors ?? []);
}

interface ProviderWire { Type: string; DisplayName: string; DefaultBaseURL: string; AuthSchemes: string[] | null; Capabilities: string[] | null; CISystems: string[] | null }
interface ConnectionWire { connectionId: string; provider: string; name: string; baseUrl: string; authScheme: string; scopes?: string[]; state: Connection["state"]; version: number; verifiedAt?: string }

const toProvider = (p: ProviderWire): Provider => ({
  type: p.Type, displayName: p.DisplayName, authSchemes: p.AuthSchemes ?? [], capabilities: p.Capabilities ?? [], ciSystems: p.CISystems ?? [],
  baseUrlTemplate: p.DefaultBaseURL, selfHosted: !p.DefaultBaseURL
});

const toConnection = (c: ConnectionWire): Connection => ({
  publicId: c.connectionId, name: c.name, providerType: c.provider, baseUrl: c.baseUrl, authScheme: c.authScheme,
  state: c.state, scopes: c.scopes ?? [], lastVerifiedAt: c.verifiedAt ?? "", version: String(c.version)
});

export interface RemoteRepository { owner: string; name: string }
interface RepositoryWire { repositoryId: string; connectionId: string; owner: string; name: string; purposes: string[] | null; state: string; version: number }

const toRepository = (r: RepositoryWire): Repository => ({
  publicId: r.repositoryId, connectionId: r.connectionId, owner: r.owner, name: r.name, purposes: r.purposes ?? [],
  capabilities: r.purposes ?? [], webhookStatus: "", state: r.state, version: String(r.version)
});

interface BindingWire { bindingId: string; repositoryId: string; ciSystem: string; pipelineRef: string; version: number }
interface RunWire { runId: string; bindingId: string; ref: string; commitSha: string; state: CiRun["state"]; updatedAt: string }

const toBinding = (b: BindingWire): CiBinding => ({ publicId: b.bindingId, repositoryId: b.repositoryId, ciSystem: b.ciSystem, pipelineRef: b.pipelineRef, version: String(b.version) });
const toRun = (r: RunWire): CiRun => ({ publicId: r.runId, bindingId: r.bindingId, ref: r.ref, commitSha: r.commitSha, state: r.state, history: [], updatedAt: r.updatedAt });

const map = <A, B>(res: Result<A, ScmError>, to: (a: A) => B): Result<B, ScmError> => (res.success ? ok(to(res.data)) : res);

const enc = encodeURIComponent;
const query = (params: Record<string, string | undefined>): string => {
  const q = new URLSearchParams();
  for (const [k, v] of Object.entries(params)) if (v) q.set(k, v);
  const s = q.toString();
  return s ? `?${s}` : "";
};

export class SourceControlHttpAdapter {
  constructor(private readonly baseUrl: string) {}

  public async providers(token: string): Promise<Result<Provider[], ScmError>> {
    const res = await this.send<{ providers: ProviderWire[] }>(token, "GET", `${API_BASE}/providers`);
    return map(res, (d) => d.providers.map(toProvider));
  }

  public detect(token: string, url: string): Promise<Result<Detection, ScmError>> {
    return this.send<Detection>(token, "POST", `${API_BASE}/detect`, { url });
  }

  public async connections(token: string): Promise<Result<Connection[], ScmError>> {
    return map(await this.listAll<ConnectionWire>(token, `${API_BASE}/connections`), (items) => items.map(toConnection));
  }

  public async connection(token: string, id: string): Promise<Result<Connection, ScmError>> {
    return map(await this.send<ConnectionWire>(token, "GET", `${API_BASE}/connections/${enc(id)}`), toConnection);
  }

  public async createConnection(token: string, d: ConnectionDraft): Promise<Result<Connection, ScmError>> {
    const { name, providerType: provider, authScheme, baseUrl, credentialRef } = d;
    const body = { name, provider, authScheme, baseUrl, credentialRefs: { token: credentialRef } };
    return map(await this.send<ConnectionWire>(token, "POST", `${API_BASE}/connections`, body), toConnection);
  }

  public async act(token: string, c: Connection, action: ConnectionAction): Promise<Result<Connection, ScmError>> {
    const path = `${API_BASE}/connections/${enc(c.publicId)}/${action}`;
    return map(await this.send<ConnectionWire>(token, "POST", path, {}, c.version), toConnection);
  }

  public async repositories(token: string, connectionId = ""): Promise<Result<Repository[], ScmError>> {
    return map(await this.listAll<RepositoryWire>(token, `${API_BASE}/repositories${query({ connectionId })}`), (items) => items.map(toRepository));
  }

  public remoteRepositories(token: string, connectionId: string): Promise<Result<RemoteRepository[], ScmError>> {
    return this.listAll<RemoteRepository>(token, `${API_BASE}/connections/${enc(connectionId)}/remote-repositories`);
  }

  public async registerRepository(token: string, d: RepositoryDraft): Promise<Result<Repository, ScmError>> {
    const { connectionId, owner, name, purposes } = d;
    return map(await this.send<RepositoryWire>(token, "POST", `${API_BASE}/repositories`, { connectionId, owner, name, purposes }), toRepository);
  }

  public deleteRepository(token: string, r: Repository): Promise<Result<null, ScmError>> {
    return this.send<null>(token, "DELETE", `${API_BASE}/repositories/${enc(r.publicId)}`, undefined, r.version);
  }

  public branches(token: string, repositoryId: string): Promise<Result<Branch[], ScmError>> {
    return this.listAll<Branch>(token, `${API_BASE}/repositories/${enc(repositoryId)}/branches`);
  }

  public branchProtection(token: string, repositoryId: string, branch: string): Promise<Result<BranchProtection, ScmError>> {
    return this.send<BranchProtection>(token, "GET", `${API_BASE}/repositories/${enc(repositoryId)}/branches/${enc(branch)}/protection`);
  }

  public compareRefs(token: string, repositoryId: string, base: string, head: string): Promise<Result<CompareResult, ScmError>> {
    return this.send<CompareResult>(token, "GET", `${API_BASE}/repositories/${enc(repositoryId)}/compare${query({ base, head })}`);
  }

  public async commits(token: string, repositoryId: string, branch: string, cursor = ""): Promise<Result<CommitPage, ScmError>> {
    const res = await this.call<CommitPage["items"]>(token, "GET", `${API_BASE}/repositories/${enc(repositoryId)}/commits${query({ branch, cursor })}`);
    if (!res.success) return res;
    return ok({ items: res.data.data ?? [], nextCursor: res.data.meta?.page?.nextCursor ?? "" });
  }

  public commitDetail(token: string, repositoryId: string, sha: string): Promise<Result<CommitDetail, ScmError>> {
    return this.send<CommitDetail>(token, "GET", `${API_BASE}/repositories/${enc(repositoryId)}/commits/${enc(sha)}`);
  }

  public commitFiles(token: string, repositoryId: string, sha: string): Promise<Result<CommitFile[], ScmError>> {
    return this.listAll<CommitFile>(token, `${API_BASE}/repositories/${enc(repositoryId)}/commits/${enc(sha)}/files`);
  }

  public commitDiff(token: string, repositoryId: string, sha: string): Promise<Result<CommitDiff, ScmError>> {
    return this.send<CommitDiff>(token, "GET", `${API_BASE}/repositories/${enc(repositoryId)}/commits/${enc(sha)}/diff`);
  }

  public commitWorkflows(token: string, repositoryId: string, sha: string): Promise<Result<WorkflowRunDetail[], ScmError>> {
    return this.listAll<WorkflowRunDetail>(token, `${API_BASE}/repositories/${enc(repositoryId)}/commits/${enc(sha)}/workflows`);
  }

  public commitPullRequests(token: string, repositoryId: string, sha: string): Promise<Result<CommitPullRequest[], ScmError>> {
    return this.listAll<CommitPullRequest>(token, `${API_BASE}/repositories/${enc(repositoryId)}/commits/${enc(sha)}/pull-requests`);
  }

  public workflows(token: string, repositoryId: string): Promise<Result<Workflow[], ScmError>> {
    return this.listAll<Workflow>(token, `${API_BASE}/repositories/${enc(repositoryId)}/workflows`);
  }

  public workflowRuns(
    token: string,
    repositoryId: string,
    filters: Readonly<{ workflowId?: string; branch?: string; status?: string; sha?: string }> = {}
  ): Promise<Result<WorkflowRunDetail[], ScmError>> {
    return this.listAll<WorkflowRunDetail>(token, `${API_BASE}/repositories/${enc(repositoryId)}/workflow-runs${query(filters)}`);
  }

  public workflowRun(token: string, repositoryId: string, runId: string): Promise<Result<WorkflowRunDetail, ScmError>> {
    return this.send<WorkflowRunDetail>(token, "GET", `${API_BASE}/repositories/${enc(repositoryId)}/workflow-runs/${enc(runId)}`);
  }

  public workflowRunJobs(token: string, repositoryId: string, runId: string): Promise<Result<WorkflowJob[], ScmError>> {
    return this.listAll<WorkflowJob>(token, `${API_BASE}/repositories/${enc(repositoryId)}/workflow-runs/${enc(runId)}/jobs`);
  }

  public workflowRunLogs(token: string, repositoryId: string, runId: string, jobId?: string): Promise<Result<WorkflowLogsResult, ScmError>> {
    return this.send<WorkflowLogsResult>(token, "GET", `${API_BASE}/repositories/${enc(repositoryId)}/workflow-runs/${enc(runId)}/logs${query({ jobId })}`);
  }

  public workflowRunArtifacts(token: string, repositoryId: string, runId: string): Promise<Result<WorkflowArtifact[], ScmError>> {
    return this.listAll<WorkflowArtifact>(token, `${API_BASE}/repositories/${enc(repositoryId)}/workflow-runs/${enc(runId)}/artifacts`);
  }

  public dispatchWorkflow(
    token: string,
    repositoryId: string,
    workflowId: string,
    ref: string,
    inputs: Readonly<Record<string, string>>
  ): Promise<Result<ActionOutcome, ScmError>> {
    return this.send<ActionOutcome>(token, "POST", `${API_BASE}/repositories/${enc(repositoryId)}/workflows/${enc(workflowId)}/dispatch`, { ref, inputs });
  }

  public rerunWorkflow(token: string, repositoryId: string, runId: string): Promise<Result<ActionOutcome, ScmError>> {
    return this.send<ActionOutcome>(token, "POST", `${API_BASE}/repositories/${enc(repositoryId)}/workflow-runs/${enc(runId)}/rerun`, {});
  }

  public rerunFailedJobs(token: string, repositoryId: string, runId: string): Promise<Result<ActionOutcome, ScmError>> {
    return this.send<ActionOutcome>(token, "POST", `${API_BASE}/repositories/${enc(repositoryId)}/workflow-runs/${enc(runId)}/rerun-failed`, {});
  }

  public cancelWorkflowRun(token: string, repositoryId: string, runId: string): Promise<Result<ActionOutcome, ScmError>> {
    return this.send<ActionOutcome>(token, "POST", `${API_BASE}/repositories/${enc(repositoryId)}/workflow-runs/${enc(runId)}/cancel`, {});
  }

  public localStatus(token: string, repositoryId: string): Promise<Result<LocalGitStatus, ScmError>> {
    return this.send<LocalGitStatus>(token, "GET", `${API_BASE}/repositories/${enc(repositoryId)}/local/status`);
  }

  public localJobs(token: string, repositoryId: string, status = ""): Promise<Result<LocalGitJobView[], ScmError>> {
    return this.listAll<LocalGitJobView>(token, `${API_BASE}/repositories/${enc(repositoryId)}/local/jobs${query({ status })}`);
  }

  public localJobDetail(token: string, jobId: string): Promise<Result<LocalGitJobDetail, ScmError>> {
    return this.send<LocalGitJobDetail>(token, "GET", `${API_BASE}/local/jobs/${enc(jobId)}`);
  }

  public enqueueLocalGit(token: string, repositoryId: string, draft: LocalGitDraft): Promise<Result<LocalGitJobView, ScmError>> {
    const body: Record<string, unknown> = {};
    if (draft.branch) body.branch = draft.branch;
    if (draft.baseBranch) body.baseBranch = draft.baseBranch;
    if (draft.headBranch) body.headBranch = draft.headBranch;
    if (draft.createBranch) body.createBranch = draft.createBranch;
    if (draft.message) body.message = draft.message;
    if (draft.operation === "commit" && draft.filePath) body.files = [{ path: draft.filePath, content: draft.fileContent }];
    return this.send<LocalGitJobView>(token, "POST", `${API_BASE}/repositories/${enc(repositoryId)}/local/${draft.operation}`, body);
  }

  public deadLetters(token: string): Promise<Result<DeadLetterItem[], ScmError>> {
    return this.listAll<DeadLetterItem>(token, `${API_BASE}/webhooks/dead-letter`);
  }

  public replayDeadLetter(token: string, id: string): Promise<Result<DeadLetterItem, ScmError>> {
    return this.send<DeadLetterItem>(token, "POST", `${API_BASE}/webhooks/dead-letter/${enc(id)}/replay`, {});
  }

  public async ciBindings(token: string, repositoryId: string): Promise<Result<CiBinding[], ScmError>> {
    return map(await this.listAll<BindingWire>(token, `${API_BASE}/repositories/${enc(repositoryId)}/ci-bindings`), (items) => items.map(toBinding));
  }

  public async bindCi(token: string, repositoryId: string, d: BindingDraft): Promise<Result<CiBinding, ScmError>> {
    const { ciSystem, pipelineRef } = d;
    return map(await this.send<BindingWire>(token, "POST", `${API_BASE}/repositories/${enc(repositoryId)}/ci-bindings`, { ciSystem, pipelineRef }), toBinding);
  }

  public async trigger(token: string, b: CiBinding, d: TriggerDraft): Promise<Result<CiRun, ScmError>> {
    const { ref, commitSha } = d;
    return map(await this.send<RunWire>(token, "POST", `${API_BASE}/repositories/${enc(b.repositoryId)}/ci-bindings/${enc(b.publicId)}/trigger`, { ref, commitSha }), toRun);
  }

  public async runs(token: string, b: CiBinding): Promise<Result<CiRun[], ScmError>> {
    return map(await this.listAll<RunWire>(token, `${API_BASE}/repositories/${enc(b.repositoryId)}/ci-bindings/${enc(b.publicId)}/runs`), (items) => items.map(toRun));
  }

  private async listAll<T>(token: string, path: string): Promise<Result<T[], ScmError>> {
    const items: T[] = [];
    const seen = new Set<string>();
    let cursor = "";
    for (let page = 0; page < MAX_PAGES; page++) {
      const joined = cursor ? `${path}${path.includes("?") ? "&" : "?"}cursor=${enc(cursor)}` : path;
      const res = await this.call<T[]>(token, "GET", joined);
      if (!res.success) return res;
      items.push(...(res.data.data ?? []));
      cursor = res.data.meta?.page?.nextCursor ?? "";
      if (!cursor || seen.has(cursor)) return ok(items);
      seen.add(cursor);
    }
    return ok(items);
  }

  private async send<T>(token: string, method: string, path: string, body?: unknown, version?: string): Promise<Result<T, ScmError>> {
    const res = await this.call<T>(token, method, path, body, version);
    return res.success ? ok(res.data.data as T) : res;
  }

  private async call<T>(token: string, method: string, path: string, body?: unknown, version?: string): Promise<Result<Envelope<T>, ScmError>> {
    const unsafe = method !== "GET";
    const headers: Record<string, string> = {
      Authorization: `Bearer ${token}`,
      Accept: `application/json, ${PROBLEM_JSON}`,
      "X-Request-Id": crypto.randomUUID()
    };
    if (body !== undefined) headers["Content-Type"] = "application/json";
    if (unsafe) headers["Idempotency-Key"] = crypto.randomUUID();
    if (version) headers["If-Match"] = `"${version}"`;
    try {
      const response = await fetch(`${this.baseUrl}${path}`, {
        method, headers, cache: "no-store", ...(body !== undefined ? { body: JSON.stringify(body) } : {})
      });
      const payload = await response.json().catch(() => null) as (Envelope<T> & Problem) | null;
      if (response.ok) return ok(payload ?? {});
      return err(toScmError(response.status, payload, response.headers.get("Retry-After")));
    } catch (e) {
      return err(new ScmError(e instanceof Error ? e.message : String(e), "network", 0, "", true, "", null, []));
    }
  }
}
