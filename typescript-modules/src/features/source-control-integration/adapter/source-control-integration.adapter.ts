/*
ARCHITECTURE BLUEPRINT: SOURCE CONTROL INTEGRATION HTTP ADAPTER (v3.0 OpenAPI v1 aligned)

1. Role:
   - Implements strict OpenAPI v1 HTTP requests, cursor-paginated queries, RFC 9457 ProblemDetails parsing, and wire DTO mappers.
2. Invariants:
   - Zero 200-page listAll loops; scalable collections return CursorPage<T>.
   - Pure request builders and mappers are exported for fetch-free unit verification.
   - Unsafe POST/PATCH mutations always attach Idempotency-Key; optimistic concurrency mutations attach If-Match.
   - Zero inline comments below this header.
*/
import { Result, ok, err } from "../../../shared/client-kernel/index";
import { newIdempotencyKey } from "../../../shared/utils.keys";
import {
  ActionOutcome, API_BASE, BindingDraft, BuildWorkflowProposal, Branch, BranchProtection, RepositoryService, RepositoryServicePage, CiBinding, CiRun, Commit, CommitDetail,
  CommitDiff, CommitFile, CommitFilters, CommitPage, CommitPullRequest, CompareResult, Connection,
  ConnectionAction, ConnectionDraft, ConnectionUpdateDraft, CursorPage, DeadLetterItem, Detection, DockerfileInspection, ErrorKind,
  FieldProblem, GitHubOAuthExchangeDraft, GitHubOAuthExchangeResult, LocalGitDraft, LocalGitJobDetail,
  LocalGitJobView, LocalGitStatus, Organization, PROBLEM_TEXT, Provider, RemoteRepository, Repository,
  RepositoryDraft, ScmError, SyncRepositoriesDraft, TriggerDraft, Workflow, WorkflowArtifact, WorkflowJob,
  WorkflowLogsResult, WorkflowRunDetail, WorkflowRunFilters
} from "../models/source-control-integration.model";
import { allPages } from "../../../shared/utils.pages";

const PROBLEM_JSON = "application/problem+json";
const DEFAULT_SINGLE_PAGE_LIMIT = 100;

export interface EnvelopeMeta {
  traceId?: string;
  requestId?: string;
  page?: {
    nextCursor?: string;
    hasMore?: boolean;
    /** Recursive discovery stopped early (omitted when false). */
    partial?: boolean;
    /** Why discovery stopped early or items were skipped, at most 10 (omitted when empty). */
    warnings?: string[];
  };
}

export interface Envelope<T> {
  success?: boolean;
  statusCode?: number;
  data?: T;
  meta?: EnvelopeMeta;
}

export interface ProblemPayload {
  title?: string;
  detail?: string;
  code?: string;
  status?: number;
  retryable?: boolean;
  traceId?: string;
  requestId?: string;
  errors?: FieldProblem[];
}

export interface ProviderWire {
  Type: string;
  DisplayName: string;
  DefaultBaseURL: string;
  AuthSchemes: string[] | null;
  Capabilities: string[] | null;
  CISystems: string[] | null;
}

export interface DetectionWire {
  Provider?: string;
  provider?: string;
  providerType?: string;
  BaseURL?: string;
  baseUrl?: string;
  Owner?: string;
  owner?: string;
  Name?: string;
  name?: string;
  Host?: string;
  host?: string;
}

export interface ConnectionWire {
  connectionId: string;
  provider: string;
  name: string;
  baseUrl: string;
  authScheme: string;
  scopes?: string[];
  state: Connection["state"];
  stateReason?: string;
  version: number;
  verifiedAt?: string;
  createdAt?: string;
  updatedAt?: string;
}

export interface RepositoryWire {
  repositoryId: string;
  connectionId: string;
  owner: string;
  name: string;
  defaultBranch?: string;
  serviceRef?: string;
  purposes: string[] | null;
  branchPolicy?: string;
  protectedBranches?: string[] | null;
  webhookStatus?: string;
  state: string;
  version: number;
  createdAt?: string;
  updatedAt?: string;
}

export interface BindingWire {
  bindingId: string;
  repositoryId: string;
  ciSystem: string;
  pipelineRef: string;
  endpoint?: string;
  defaultRef?: string;
  version: number;
  createdAt?: string;
}

export interface RunWire {
  history?: CiRun["history"];
  runId: string;
  bindingId: string;
  externalId?: string;
  externalUrl?: string;
  ref: string;
  commitSha: string;
  state: CiRun["state"];
  updatedAt: string;
  createdAt?: string;
  finishedAt?: string;
}

export type RemoteRepositoryWire = RemoteRepository;

const KIND_BY_STATUS: Readonly<Record<number, ErrorKind>> = {
  400: "invalid",
  401: "unauthenticated",
  403: "forbidden",
  404: "not_found",
  409: "conflict",
  412: "precondition_failed",
  422: "unprocessable",
  428: "precondition_required",
  429: "rate_limited",
  503: "unavailable"
};

export function parseRetryAfter(value: string | null, now = Date.now()): number | null {
  if (!value) return null;
  const trimmed = value.trim();
  if (/^\d+$/.test(trimmed)) return Number(trimmed);
  const at = Date.parse(trimmed);
  return Number.isNaN(at) ? null : Math.max(0, Math.ceil((at - now) / 1000));
}

export function parseScmError(
  status: number,
  problem: ProblemPayload | null,
  retryAfter: string | null,
  now = Date.now()
): ScmError {
  const kind = KIND_BY_STATUS[status] ?? (status >= 500 ? "server" : "invalid");
  const code = problem?.code ?? "";
  const wait = parseRetryAfter(retryAfter, now);
  const generic = PROBLEM_TEXT[code];
  const detail = problem?.detail?.trim() ?? "";
  const specific = detail !== "" && detail !== generic;
  let message = specific ? (generic ? `${detail} (${generic})` : detail) : (generic ?? problem?.title ?? `Request failed: HTTP ${status}`);
  if (wait !== null) message += ` Retry in ${wait}s.`;
  if (problem?.traceId) message += ` (trace ${problem.traceId})`;
  const retryable = problem?.retryable ?? (status === 429 || status === 503);
  return new ScmError(message, kind, status, code, retryable, problem?.traceId ?? "", wait, problem?.errors ?? []);
}

export const toScmError = parseScmError;

export function toProvider(p: ProviderWire): Provider {
  return {
    type: p.Type,
    displayName: p.DisplayName,
    authSchemes: p.AuthSchemes ?? [],
    capabilities: p.Capabilities ?? [],
    ciSystems: p.CISystems ?? [],
    baseUrlTemplate: p.DefaultBaseURL,
    selfHosted: !p.DefaultBaseURL
  };
}

export function toDetection(w: DetectionWire): Detection {
  return {
    providerType: w.providerType ?? w.Provider ?? w.provider ?? "",
    baseUrl: w.baseUrl ?? w.BaseURL ?? "",
    owner: w.owner ?? w.Owner ?? "",
    name: w.name ?? w.Name ?? "",
    host: w.host ?? w.Host
  };
}

export function toConnection(c: ConnectionWire): Connection {
  return {
    publicId: c.connectionId,
    name: c.name,
    providerType: c.provider,
    baseUrl: c.baseUrl,
    authScheme: c.authScheme,
    state: c.state,
    stateReason: c.stateReason,
    scopes: c.scopes ?? [],
    lastVerifiedAt: c.verifiedAt ?? "",
    createdAt: c.createdAt,
    updatedAt: c.updatedAt,
    version: String(c.version)
  };
}

export function toRepository(r: RepositoryWire): Repository {
  const purposes = r.purposes ?? [];
  return {
    publicId: r.repositoryId,
    connectionId: r.connectionId,
    owner: r.owner,
    name: r.name,
    defaultBranch: r.defaultBranch,
    serviceRef: r.serviceRef,
    purposes,
    capabilities: purposes,
    branchPolicy: r.branchPolicy,
    protectedBranches: r.protectedBranches ?? [],
    webhookStatus: r.webhookStatus ?? "",
    state: r.state,
    version: String(r.version),
    createdAt: r.createdAt,
    updatedAt: r.updatedAt
  };
}

export function toBinding(b: BindingWire): CiBinding {
  return {
    publicId: b.bindingId,
    repositoryId: b.repositoryId,
    ciSystem: b.ciSystem,
    pipelineRef: b.pipelineRef,
    endpoint: b.endpoint,
    defaultRef: b.defaultRef,
    version: String(b.version),
    createdAt: b.createdAt
  };
}

export function toRun(r: RunWire): CiRun {
  return {
    publicId: r.runId,
    bindingId: r.bindingId,
    externalId: r.externalId,
    externalUrl: r.externalUrl,
    ref: r.ref,
    commitSha: r.commitSha,
    state: r.state,
    history: r.history ?? [],
    createdAt: r.createdAt,
    updatedAt: r.updatedAt,
    finishedAt: r.finishedAt
  };
}

export function buildQueryString(params: Readonly<Record<string, string | number | undefined>>): string {
  const q = new URLSearchParams();
  for (const [k, v] of Object.entries(params)) {
    if (v !== undefined && v !== "") q.set(k, String(v));
  }
  const s = q.toString();
  return s ? `?${s}` : "";
}

export function buildConnectionCreateBody(d: ConnectionDraft): Record<string, unknown> {
  const body: Record<string, unknown> = {
    provider: d.providerType,
    name: d.name,
    baseUrl: d.baseUrl,
    authScheme: d.authScheme,
    credentialRefs: { token: d.credentialRef }
  };
  if (d.caBundleRef?.trim()) body.caBundleRef = d.caBundleRef.trim();
  return body;
}

export function buildConnectionPatchBody(d: ConnectionUpdateDraft): Record<string, unknown> {
  const body: Record<string, unknown> = {};
  if (d.name.trim()) body.name = d.name.trim();
  if (d.credentialRef.trim()) body.credentialRefs = { token: d.credentialRef.trim() };
  return body;
}

export function buildOAuthExchangeBody(d: GitHubOAuthExchangeDraft): Record<string, unknown> {
  const body: Record<string, unknown> = {
    code: d.code.trim(),
    secretName: d.secretName.trim()
  };
  if (d.redirectUri.trim()) body.redirectUri = d.redirectUri.trim();
  if (d.baseUrl.trim()) body.baseUrl = d.baseUrl.trim();
  return body;
}

export function buildSyncRepositoriesBody(d: SyncRepositoriesDraft): Record<string, unknown> {
  const body: Record<string, unknown> = {};
  if (d.org.trim()) body.org = d.org.trim();
  if (d.branchPolicy.trim()) body.branchPolicy = d.branchPolicy.trim();
  if (d.purposes.length > 0) body.purposes = [...d.purposes];
  return body;
}

export function buildRegisterRepositoryBody(d: RepositoryDraft): Record<string, unknown> {
  const body: Record<string, unknown> = {
    connectionId: d.connectionId,
    owner: d.owner.trim(),
    name: d.name.trim(),
    purposes: [...d.purposes]
  };
  if (d.serviceRef?.trim()) body.serviceRef = d.serviceRef.trim();
  if (d.branchPolicy?.trim()) body.branchPolicy = d.branchPolicy.trim();
  if (d.protectedBranches && d.protectedBranches.length > 0) {
    body.protectedBranches = [...d.protectedBranches];
  }
  return body;
}

export function buildCreateBindingBody(d: BindingDraft): Record<string, unknown> {
  const body: Record<string, unknown> = {
    ciSystem: d.ciSystem,
    pipelineRef: d.pipelineRef.trim()
  };
  if (d.endpoint?.trim()) body.endpoint = d.endpoint.trim();
  if (d.credentialRef?.trim()) body.credentialRef = d.credentialRef.trim();
  if (d.defaultRef?.trim()) body.defaultRef = d.defaultRef.trim();
  return body;
}

export function buildLocalGitBody(draft: LocalGitDraft): Record<string, unknown> {
  const body: Record<string, unknown> = {};
  if (draft.branch.trim()) body.branch = draft.branch.trim();
  if (draft.baseBranch.trim()) body.baseBranch = draft.baseBranch.trim();
  if (draft.headBranch.trim()) body.headBranch = draft.headBranch.trim();
  if (draft.createBranch) body.createBranch = true;
  if (draft.message.trim()) body.message = draft.message.trim();
  if (draft.operation === "commit" && draft.filePath.trim()) {
    body.files = [{ path: draft.filePath.trim(), content: draft.fileContent }];
  }
  return body;
}

export interface BuildRequestInitOptions {
  token: string;
  method: string;
  body?: unknown;
  version?: string;
  signal?: AbortSignal;
  requestId?: string;
  idempotencyKey?: string;
}

export function buildRequestInit(opts: BuildRequestInitOptions): RequestInit {
  const unsafe = opts.method === "POST" || opts.method === "PATCH";
  const headers: Record<string, string> = {
    Authorization: `Bearer ${opts.token}`,
    Accept: `application/json, ${PROBLEM_JSON}`,
    "X-Request-Id": opts.requestId ?? newIdempotencyKey()
  };
  if (opts.body !== undefined) headers["Content-Type"] = "application/json";
  if (unsafe) headers["Idempotency-Key"] = opts.idempotencyKey ?? newIdempotencyKey();
  if (opts.version) headers["If-Match"] = `"${opts.version}"`;
  return {
    method: opts.method,
    headers,
    cache: "no-store",
    ...(opts.body !== undefined ? { body: JSON.stringify(opts.body) } : {}),
    ...(opts.signal ? { signal: opts.signal } : {})
  };
}

export function extractCursorPage<W, M>(
  envelope: Envelope<W[]>,
  mapItem: (item: W) => M
): CursorPage<M> {
  const items = (envelope.data ?? []).map(mapItem);
  const nextCursor = envelope.meta?.page?.nextCursor ?? "";
  const hasMore = Boolean(envelope.meta?.page?.hasMore ?? nextCursor);
  return { items, nextCursor, hasMore };
}

export interface SyncOutcome {
  repositories: Repository[];
  warnings: string[];
}

export function toSyncOutcome(envelope: Envelope<RepositoryWire[]>): SyncOutcome {
  return { repositories: (envelope.data ?? []).map(toRepository), warnings: envelope.meta?.page?.warnings ?? [] };
}

const mapResult = <A, B>(res: Result<A, ScmError>, to: (a: A) => B): Result<B, ScmError> =>
  res.success ? ok(to(res.data)) : res;

const enc = encodeURIComponent;

export class SourceControlHttpAdapter {
  constructor(private readonly baseUrl: string) {}

  public async providers(token: string, signal?: AbortSignal): Promise<Result<Provider[], ScmError>> {
    const res = await this.send<{ providers: ProviderWire[] }>(token, "GET", `${API_BASE}/providers`, undefined, undefined, signal);
    return mapResult(res, (d) => (d.providers ?? []).map(toProvider));
  }

  public async detect(token: string, url: string, signal?: AbortSignal): Promise<Result<Detection, ScmError>> {
    const res = await this.send<DetectionWire>(token, "POST", `${API_BASE}/detect`, { url }, undefined, signal);
    return mapResult(res, toDetection);
  }

  public exchangeGitHubOAuth(
    token: string,
    draft: GitHubOAuthExchangeDraft
  ): Promise<Result<GitHubOAuthExchangeResult, ScmError>> {
    return this.send<GitHubOAuthExchangeResult>(
      token,
      "POST",
      `${API_BASE}/github/oauth/exchange`,
      buildOAuthExchangeBody(draft)
    );
  }

  public async connectionsPage(
    token: string,
    cursor = "",
    limit = 30,
    state = "",
    signal?: AbortSignal
  ): Promise<Result<CursorPage<Connection>, ScmError>> {
    const res = await this.call<ConnectionWire[]>(
      token,
      "GET",
      `${API_BASE}/connections${buildQueryString({ limit, cursor, state })}`,
      undefined,
      undefined,
      signal
    );
    return mapResult(res, (env) => extractCursorPage(env, toConnection));
  }

  public async connections(token: string, signal?: AbortSignal): Promise<Result<Connection[], ScmError>> {
    const page = await allPages((c) => this.connectionsPage(token, c, DEFAULT_SINGLE_PAGE_LIMIT, "", signal));
    return mapResult(page, (p) => [...p.items]);
  }

  public async connection(token: string, id: string, signal?: AbortSignal): Promise<Result<Connection, ScmError>> {
    const res = await this.send<ConnectionWire>(token, "GET", `${API_BASE}/connections/${enc(id)}`, undefined, undefined, signal);
    return mapResult(res, toConnection);
  }

  public async createConnection(token: string, draft: ConnectionDraft): Promise<Result<Connection, ScmError>> {
    const res = await this.send<ConnectionWire>(token, "POST", `${API_BASE}/connections`, buildConnectionCreateBody(draft));
    return mapResult(res, toConnection);
  }

  public async updateConnection(
    token: string,
    id: string,
    version: string,
    draft: ConnectionUpdateDraft
  ): Promise<Result<Connection, ScmError>> {
    const res = await this.send<ConnectionWire>(
      token,
      "PATCH",
      `${API_BASE}/connections/${enc(id)}`,
      buildConnectionPatchBody(draft),
      version
    );
    return mapResult(res, toConnection);
  }

  public async act(token: string, c: Connection, action: ConnectionAction): Promise<Result<Connection, ScmError>> {
    const path = `${API_BASE}/connections/${enc(c.publicId)}/${action}`;
    const version = action === "verify" ? undefined : c.version;
    const res = await this.send<ConnectionWire>(token, "POST", path, {}, version);
    return mapResult(res, toConnection);
  }

  public async organizationsPage(
    token: string,
    connectionId: string,
    cursor = "",
    limit = 30,
    signal?: AbortSignal
  ): Promise<Result<CursorPage<Organization>, ScmError>> {
    const res = await this.call<Organization[]>(
      token,
      "GET",
      `${API_BASE}/connections/${enc(connectionId)}/orgs${buildQueryString({ limit, cursor })}`,
      undefined,
      undefined,
      signal
    );
    return mapResult(res, (env) => extractCursorPage(env, (o) => o));
  }

  public async remoteRepositoriesPage(
    token: string,
    connectionId: string,
    opts: Readonly<{ org?: string; cursor?: string; limit?: number; hard?: boolean }> = {},
    signal?: AbortSignal
  ): Promise<Result<CursorPage<RemoteRepository>, ScmError>> {
    const qs = buildQueryString({
      org: opts.org,
      cursor: opts.cursor,
      limit: opts.limit ?? 30,
      refresh: opts.hard ? "hard" : undefined
    });
    const res = await this.call<RemoteRepository[]>(
      token,
      "GET",
      `${API_BASE}/connections/${enc(connectionId)}/remote-repositories${qs}`,
      undefined,
      undefined,
      signal
    );
    return mapResult(res, (env) => extractCursorPage(env, (r) => r));
  }

  public async syncConnectionRepositories(
    token: string,
    connectionId: string,
    draft: SyncRepositoriesDraft
  ): Promise<Result<SyncOutcome, ScmError>> {
    const res = await this.call<RepositoryWire[]>(
      token,
      "POST",
      `${API_BASE}/connections/${enc(connectionId)}/repositories:sync`,
      buildSyncRepositoriesBody(draft)
    );
    return mapResult(res, toSyncOutcome);
  }

  public async repositoriesPage(
    token: string,
    opts: Readonly<{ connectionId?: string; serviceRef?: string; cursor?: string; limit?: number }> = {},
    signal?: AbortSignal
  ): Promise<Result<CursorPage<Repository>, ScmError>> {
    const qs = buildQueryString({
      connectionId: opts.connectionId,
      serviceRef: opts.serviceRef,
      cursor: opts.cursor,
      limit: opts.limit ?? 30
    });
    const res = await this.call<RepositoryWire[]>(token, "GET", `${API_BASE}/repositories${qs}`, undefined, undefined, signal);
    return mapResult(res, (env) => extractCursorPage(env, toRepository));
  }

  public async repositories(
    token: string,
    connectionId = "",
    signal?: AbortSignal
  ): Promise<Result<Repository[], ScmError>> {
    const page = await allPages((cursor) => this.repositoriesPage(token, { connectionId, cursor, limit: DEFAULT_SINGLE_PAGE_LIMIT }, signal));
    return mapResult(page, (p) => [...p.items]);
  }

  public async repository(token: string, id: string, signal?: AbortSignal): Promise<Result<Repository, ScmError>> {
    const res = await this.send<RepositoryWire>(token, "GET", `${API_BASE}/repositories/${enc(id)}`, undefined, undefined, signal);
    return mapResult(res, toRepository);
  }

  public async registerRepository(token: string, draft: RepositoryDraft): Promise<Result<Repository, ScmError>> {
    const res = await this.send<RepositoryWire>(
      token,
      "POST",
      `${API_BASE}/repositories`,
      buildRegisterRepositoryBody(draft)
    );
    return mapResult(res, toRepository);
  }

  public deleteRepository(token: string, r: Repository): Promise<Result<{ deleted: boolean } | null, ScmError>> {
    return this.send<{ deleted: boolean } | null>(
      token,
      "DELETE",
      `${API_BASE}/repositories/${enc(r.publicId)}`,
      undefined,
      r.version
    );
  }

  public async rotateWebhookSecret(token: string, r: Repository): Promise<Result<Repository, ScmError>> {
    const res = await this.send<RepositoryWire>(
      token,
      "POST",
      `${API_BASE}/repositories/${enc(r.publicId)}/webhook-secret/rotate`,
      {},
      r.version
    );
    return mapResult(res, toRepository);
  }

  public async branchesPage(
    token: string,
    repositoryId: string,
    cursor = "",
    limit = 30,
    signal?: AbortSignal
  ): Promise<Result<CursorPage<Branch>, ScmError>> {
    const res = await this.call<Branch[]>(
      token,
      "GET",
      `${API_BASE}/repositories/${enc(repositoryId)}/branches${buildQueryString({ limit, cursor })}`,
      undefined,
      undefined,
      signal
    );
    return mapResult(res, (env) => extractCursorPage(env, (b) => b));
  }

  public async branches(token: string, repositoryId: string, signal?: AbortSignal): Promise<Result<Branch[], ScmError>> {
    const page = await allPages((c) => this.branchesPage(token, repositoryId, c, DEFAULT_SINGLE_PAGE_LIMIT, signal));
    return mapResult(page, (p) => [...p.items]);
  }

  public branchDetail(
    token: string,
    repositoryId: string,
    branch: string,
    signal?: AbortSignal
  ): Promise<Result<Branch, ScmError>> {
    return this.send<Branch>(
      token,
      "GET",
      `${API_BASE}/repositories/${enc(repositoryId)}/branches/${enc(branch)}`,
      undefined,
      undefined,
      signal
    );
  }

  public branchProtection(
    token: string,
    repositoryId: string,
    branch: string,
    signal?: AbortSignal
  ): Promise<Result<BranchProtection, ScmError>> {
    return this.send<BranchProtection>(
      token,
      "GET",
      `${API_BASE}/repositories/${enc(repositoryId)}/branches/${enc(branch)}/protection`,
      undefined,
      undefined,
      signal
    );
  }

  public compareRefs(
    token: string,
    repositoryId: string,
    base: string,
    head: string,
    signal?: AbortSignal
  ): Promise<Result<CompareResult, ScmError>> {
    return this.send<CompareResult>(
      token,
      "GET",
      `${API_BASE}/repositories/${enc(repositoryId)}/compare${buildQueryString({ base, head })}`,
      undefined,
      undefined,
      signal
    );
  }

  public async commitsPage(
    token: string,
    repositoryId: string,
    opts: Readonly<{ branch?: string; cursor?: string; limit?: number } & Partial<CommitFilters>> = {},
    signal?: AbortSignal
  ): Promise<Result<CursorPage<Commit>, ScmError>> {
    const qs = buildQueryString({
      branch: opts.branch,
      author: opts.author,
      path: opts.path,
      since: opts.since,
      until: opts.until,
      limit: opts.limit ?? 30,
      cursor: opts.cursor
    });
    const res = await this.call<Commit[]>(
      token,
      "GET",
      `${API_BASE}/repositories/${enc(repositoryId)}/commits${qs}`,
      undefined,
      undefined,
      signal
    );
    return mapResult(res, (env) => extractCursorPage(env, (c) => c));
  }

  public async commits(
    token: string,
    repositoryId: string,
    branch: string,
    cursor = "",
    signal?: AbortSignal
  ): Promise<Result<CommitPage, ScmError>> {
    const res = await this.commitsPage(token, repositoryId, { branch, cursor }, signal);
    return mapResult(res, (page) => ({ items: page.items, nextCursor: page.nextCursor }));
  }

  public async services(
    token: string,
    repositoryId: string,
    ref: string,
    query = "",
    signal?: AbortSignal
  ): Promise<Result<RepositoryServicePage, ScmError>> {
    const res = await this.call<RepositoryService[]>(
      token,
      "GET",
      `${API_BASE}/repositories/${enc(repositoryId)}/services${buildQueryString({ ref, q: query })}`,
      undefined,
      undefined,
      signal
    );
    return mapResult(res, (env) => {
      const page = extractCursorPage(env, (s) => s);
      return { items: page.items, hasMore: page.hasMore, partial: Boolean(env.meta?.page?.partial), warnings: env.meta?.page?.warnings ?? [] };
    });
  }

  public proposeBuildWorkflow(
    token: string,
    repositoryId: string,
    baseBranch: string,
    signal?: AbortSignal
  ): Promise<Result<BuildWorkflowProposal, ScmError>> {
    return this.send<BuildWorkflowProposal>(
      token,
      "POST",
      `${API_BASE}/repositories/${enc(repositoryId)}/build-workflow/proposal`,
      { baseBranch },
      undefined,
      signal
    );
  }

  public async inspectDockerfile(
    token: string,
    repositoryId: string,
    ref: string,
    path: string,
    signal?: AbortSignal
  ): Promise<Result<DockerfileInspection | undefined, ScmError>> {
    const res = await this.call<DockerfileInspection>(
      token,
      "GET",
      `${API_BASE}/repositories/${enc(repositoryId)}/dockerfiles/inspect${buildQueryString({ ref, path })}`,
      undefined,
      undefined,
      signal
    );
    return mapResult(res, (env) => env.data);
  }

  public commitDetail(
    token: string,
    repositoryId: string,
    sha: string,
    signal?: AbortSignal
  ): Promise<Result<CommitDetail, ScmError>> {
    return this.send<CommitDetail>(
      token,
      "GET",
      `${API_BASE}/repositories/${enc(repositoryId)}/commits/${enc(sha)}`,
      undefined,
      undefined,
      signal
    );
  }

  public async commitFilesPage(
    token: string,
    repositoryId: string,
    sha: string,
    cursor = "",
    limit = 30,
    signal?: AbortSignal
  ): Promise<Result<CursorPage<CommitFile>, ScmError>> {
    const res = await this.call<CommitFile[]>(
      token,
      "GET",
      `${API_BASE}/repositories/${enc(repositoryId)}/commits/${enc(sha)}/files${buildQueryString({ limit, cursor })}`,
      undefined,
      undefined,
      signal
    );
    return mapResult(res, (env) => extractCursorPage(env, (f) => f));
  }

  public commitDiff(
    token: string,
    repositoryId: string,
    sha: string,
    signal?: AbortSignal
  ): Promise<Result<CommitDiff, ScmError>> {
    return this.send<CommitDiff>(
      token,
      "GET",
      `${API_BASE}/repositories/${enc(repositoryId)}/commits/${enc(sha)}/diff`,
      undefined,
      undefined,
      signal
    );
  }

  public async commitWorkflowsPage(
    token: string,
    repositoryId: string,
    sha: string,
    cursor = "",
    limit = 30,
    signal?: AbortSignal
  ): Promise<Result<CursorPage<WorkflowRunDetail>, ScmError>> {
    const res = await this.call<WorkflowRunDetail[]>(
      token,
      "GET",
      `${API_BASE}/repositories/${enc(repositoryId)}/commits/${enc(sha)}/workflows${buildQueryString({ limit, cursor })}`,
      undefined,
      undefined,
      signal
    );
    return mapResult(res, (env) => extractCursorPage(env, (w) => w));
  }

  public async commitPullRequestsPage(
    token: string,
    repositoryId: string,
    sha: string,
    cursor = "",
    limit = 30,
    signal?: AbortSignal
  ): Promise<Result<CursorPage<CommitPullRequest>, ScmError>> {
    const res = await this.call<CommitPullRequest[]>(
      token,
      "GET",
      `${API_BASE}/repositories/${enc(repositoryId)}/commits/${enc(sha)}/pull-requests${buildQueryString({ limit, cursor })}`,
      undefined,
      undefined,
      signal
    );
    return mapResult(res, (env) => extractCursorPage(env, (pr) => pr));
  }

  public async workflowsPage(
    token: string,
    repositoryId: string,
    cursor = "",
    limit = 30,
    signal?: AbortSignal
  ): Promise<Result<CursorPage<Workflow>, ScmError>> {
    const res = await this.call<Workflow[]>(
      token,
      "GET",
      `${API_BASE}/repositories/${enc(repositoryId)}/workflows${buildQueryString({ limit, cursor })}`,
      undefined,
      undefined,
      signal
    );
    return mapResult(res, (env) => extractCursorPage(env, (w) => w));
  }

  public async workflowRunsPage(
    token: string,
    repositoryId: string,
    filters: Readonly<Partial<WorkflowRunFilters> & { cursor?: string; limit?: number }> = {},
    signal?: AbortSignal
  ): Promise<Result<CursorPage<WorkflowRunDetail>, ScmError>> {
    const qs = buildQueryString({
      workflowId: filters.workflowId,
      branch: filters.branch,
      status: filters.status,
      event: filters.event,
      sha: filters.sha,
      limit: filters.limit ?? 30,
      cursor: filters.cursor
    });
    const res = await this.call<WorkflowRunDetail[]>(
      token,
      "GET",
      `${API_BASE}/repositories/${enc(repositoryId)}/workflow-runs${qs}`,
      undefined,
      undefined,
      signal
    );
    return mapResult(res, (env) => extractCursorPage(env, (r) => r));
  }

  public workflowRun(
    token: string,
    repositoryId: string,
    runId: string,
    signal?: AbortSignal
  ): Promise<Result<WorkflowRunDetail, ScmError>> {
    return this.send<WorkflowRunDetail>(
      token,
      "GET",
      `${API_BASE}/repositories/${enc(repositoryId)}/workflow-runs/${enc(runId)}`,
      undefined,
      undefined,
      signal
    );
  }

  public async workflowRunJobsPage(
    token: string,
    repositoryId: string,
    runId: string,
    cursor = "",
    limit = 30,
    signal?: AbortSignal
  ): Promise<Result<CursorPage<WorkflowJob>, ScmError>> {
    const res = await this.call<WorkflowJob[]>(
      token,
      "GET",
      `${API_BASE}/repositories/${enc(repositoryId)}/workflow-runs/${enc(runId)}/jobs${buildQueryString({ limit, cursor })}`,
      undefined,
      undefined,
      signal
    );
    return mapResult(res, (env) => extractCursorPage(env, (j) => j));
  }

  public workflowRunLogs(
    token: string,
    repositoryId: string,
    runId: string,
    jobId?: string,
    signal?: AbortSignal
  ): Promise<Result<WorkflowLogsResult, ScmError>> {
    return this.send<WorkflowLogsResult>(
      token,
      "GET",
      `${API_BASE}/repositories/${enc(repositoryId)}/workflow-runs/${enc(runId)}/logs${buildQueryString({ jobId })}`,
      undefined,
      undefined,
      signal
    );
  }

  public async workflowRunArtifactsPage(
    token: string,
    repositoryId: string,
    runId: string,
    cursor = "",
    limit = 30,
    signal?: AbortSignal
  ): Promise<Result<CursorPage<WorkflowArtifact>, ScmError>> {
    const res = await this.call<WorkflowArtifact[]>(
      token,
      "GET",
      `${API_BASE}/repositories/${enc(repositoryId)}/workflow-runs/${enc(runId)}/artifacts${buildQueryString({ limit, cursor })}`,
      undefined,
      undefined,
      signal
    );
    return mapResult(res, (env) => extractCursorPage(env, (a) => a));
  }

  public dispatchWorkflow(
    token: string,
    repositoryId: string,
    workflowId: string,
    ref: string,
    inputs: Readonly<Record<string, string>>
  ): Promise<Result<ActionOutcome, ScmError>> {
    return this.send<ActionOutcome>(
      token,
      "POST",
      `${API_BASE}/repositories/${enc(repositoryId)}/workflows/${enc(workflowId)}/dispatch`,
      { ref, inputs }
    );
  }

  public rerunWorkflow(token: string, repositoryId: string, runId: string): Promise<Result<ActionOutcome, ScmError>> {
    return this.send<ActionOutcome>(
      token,
      "POST",
      `${API_BASE}/repositories/${enc(repositoryId)}/workflow-runs/${enc(runId)}/rerun`,
      {}
    );
  }

  public rerunFailedJobs(token: string, repositoryId: string, runId: string): Promise<Result<ActionOutcome, ScmError>> {
    return this.send<ActionOutcome>(
      token,
      "POST",
      `${API_BASE}/repositories/${enc(repositoryId)}/workflow-runs/${enc(runId)}/rerun-failed`,
      {}
    );
  }

  public cancelWorkflowRun(token: string, repositoryId: string, runId: string): Promise<Result<ActionOutcome, ScmError>> {
    return this.send<ActionOutcome>(
      token,
      "POST",
      `${API_BASE}/repositories/${enc(repositoryId)}/workflow-runs/${enc(runId)}/cancel`,
      {}
    );
  }

  public async ciBindingsPage(
    token: string,
    repositoryId: string,
    cursor = "",
    limit = 30,
    signal?: AbortSignal
  ): Promise<Result<CursorPage<CiBinding>, ScmError>> {
    const res = await this.call<BindingWire[]>(
      token,
      "GET",
      `${API_BASE}/repositories/${enc(repositoryId)}/ci-bindings${buildQueryString({ limit, cursor })}`,
      undefined,
      undefined,
      signal
    );
    return mapResult(res, (env) => extractCursorPage(env, toBinding));
  }

  public async bindCi(token: string, repositoryId: string, draft: BindingDraft): Promise<Result<CiBinding, ScmError>> {
    const res = await this.send<BindingWire>(
      token,
      "POST",
      `${API_BASE}/repositories/${enc(repositoryId)}/ci-bindings`,
      buildCreateBindingBody(draft)
    );
    return mapResult(res, toBinding);
  }

  public async trigger(token: string, b: CiBinding, d: TriggerDraft): Promise<Result<CiRun, ScmError>> {
    const res = await this.send<RunWire>(
      token,
      "POST",
      `${API_BASE}/ci-bindings/${enc(b.publicId)}/runs`,
      { ref: d.ref, commitSha: d.commitSha }
    );
    return mapResult(res, toRun);
  }

  public async ciRunsPage(
    token: string,
    bindingId: string,
    cursor = "",
    limit = 30,
    signal?: AbortSignal
  ): Promise<Result<CursorPage<CiRun>, ScmError>> {
    const res = await this.call<RunWire[]>(
      token,
      "GET",
      `${API_BASE}/ci-bindings/${enc(bindingId)}/runs${buildQueryString({ limit, cursor })}`,
      undefined,
      undefined,
      signal
    );
    return mapResult(res, (env) => extractCursorPage(env, toRun));
  }

  public async ciRun(token: string, runId: string, signal?: AbortSignal): Promise<Result<CiRun, ScmError>> {
    const res = await this.send<RunWire>(token, "GET", `${API_BASE}/ci-runs/${enc(runId)}`, undefined, undefined, signal);
    return mapResult(res, toRun);
  }

  public localStatus(token: string, repositoryId: string, signal?: AbortSignal): Promise<Result<LocalGitStatus | null, ScmError>> {
    return this.send<LocalGitStatus | null>(
      token,
      "GET",
      `${API_BASE}/repositories/${enc(repositoryId)}/local/status`,
      undefined,
      undefined,
      signal
    );
  }

  public async localJobsPage(
    token: string,
    repositoryId: string,
    opts: Readonly<{ status?: string; cursor?: string; limit?: number }> = {},
    signal?: AbortSignal
  ): Promise<Result<CursorPage<LocalGitJobView>, ScmError>> {
    const res = await this.call<LocalGitJobView[]>(
      token,
      "GET",
      `${API_BASE}/repositories/${enc(repositoryId)}/local/jobs${buildQueryString({ status: opts.status, cursor: opts.cursor, limit: opts.limit ?? 30 })}`,
      undefined,
      undefined,
      signal
    );
    return mapResult(res, (env) => extractCursorPage(env, (j) => j));
  }

  public localJobDetail(token: string, jobId: string, signal?: AbortSignal): Promise<Result<LocalGitJobDetail, ScmError>> {
    return this.send<LocalGitJobDetail>(token, "GET", `${API_BASE}/local/jobs/${enc(jobId)}`, undefined, undefined, signal);
  }

  public enqueueLocalGit(
    token: string,
    repositoryId: string,
    draft: LocalGitDraft
  ): Promise<Result<LocalGitJobView, ScmError>> {
    return this.send<LocalGitJobView>(
      token,
      "POST",
      `${API_BASE}/repositories/${enc(repositoryId)}/local/${draft.operation}`,
      buildLocalGitBody(draft)
    );
  }

  public async deadLettersPage(
    token: string,
    cursor = "",
    limit = 30,
    signal?: AbortSignal
  ): Promise<Result<CursorPage<DeadLetterItem>, ScmError>> {
    const res = await this.call<DeadLetterItem[]>(
      token,
      "GET",
      `${API_BASE}/webhooks/dead-letter${buildQueryString({ limit, cursor })}`,
      undefined,
      undefined,
      signal
    );
    return mapResult(res, (env) => extractCursorPage(env, (d) => d));
  }

  public replayDeadLetter(token: string, id: string): Promise<Result<DeadLetterItem, ScmError>> {
    return this.send<DeadLetterItem>(token, "POST", `${API_BASE}/webhooks/dead-letter/${enc(id)}/replay`, {});
  }

  private async send<T>(
    token: string,
    method: string,
    path: string,
    body?: unknown,
    version?: string,
    signal?: AbortSignal
  ): Promise<Result<T, ScmError>> {
    const res = await this.call<T>(token, method, path, body, version, signal);
    return res.success ? ok(res.data.data as T) : res;
  }

  private async call<T>(
    token: string,
    method: string,
    path: string,
    body?: unknown,
    version?: string,
    signal?: AbortSignal
  ): Promise<Result<Envelope<T>, ScmError>> {
    try {
      const init = buildRequestInit({ token, method, body, version, signal });
      const response = await fetch(`${this.baseUrl}${path}`, init);
      const payload = (await response.json().catch(() => null)) as (Envelope<T> & ProblemPayload) | null;
      if (response.ok) return ok(payload ?? {});
      return err(parseScmError(response.status, payload, response.headers.get("Retry-After")));
    } catch (e) {
      const isAbort = e instanceof Error && e.name === "AbortError";
      return err(
        new ScmError(
          isAbort ? "Request cancelled." : e instanceof Error ? e.message : String(e),
          "network",
          0,
          isAbort ? "ABORTED" : "",
          !isAbort,
          "",
          null,
          []
        )
      );
    }
  }
}
