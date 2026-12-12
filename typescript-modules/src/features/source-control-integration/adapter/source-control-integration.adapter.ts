import { Result, ok, err } from "../../../shared/client-kernel/index";
import {
  API_BASE, BindingDraft, Branch, CommitPage, CiBinding, CiRun, Connection, ConnectionAction, ConnectionDraft, Detection, ErrorKind,
  FieldProblem, PROBLEM_TEXT, Provider, Repository, RepositoryDraft, ScmError, TriggerDraft
} from "../models/source-control-integration.model";

/** Guard against a server that keeps returning cursors; not a page size. */
export const MAX_PAGES = 200;
const PROBLEM_JSON = "application/problem+json";

interface Envelope<T> { data?: T; meta?: { traceId?: string; page?: { nextCursor?: string; hasMore?: boolean } } }
interface Problem { title?: string; detail?: string; code?: string; retryable?: boolean; traceId?: string; errors?: FieldProblem[] }

const KIND_BY_STATUS: Readonly<Record<number, ErrorKind>> = {
  400: "invalid", 401: "unauthenticated", 403: "forbidden", 404: "not_found", 409: "conflict",
  412: "precondition_failed", 422: "unprocessable", 428: "precondition_required", 429: "rate_limited", 503: "unavailable"
};

/** Retry-After is delta-seconds or an HTTP date (RFC 9110). */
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

const enc = encodeURIComponent;
const query = (params: Record<string, string | undefined>): string => {
  const q = new URLSearchParams();
  for (const [k, v] of Object.entries(params)) if (v) q.set(k, v);
  const s = q.toString();
  return s ? `?${s}` : "";
};

export class SourceControlHttpAdapter {
  constructor(private readonly baseUrl: string) {}

  public providers(token: string): Promise<Result<Provider[], ScmError>> {
    return this.listAll<Provider>(token, `${API_BASE}/providers`);
  }

  public detect(token: string, url: string): Promise<Result<Detection, ScmError>> {
    return this.send<Detection>(token, "POST", `${API_BASE}/detect`, { url });
  }

  public connections(token: string): Promise<Result<Connection[], ScmError>> {
    return this.listAll<Connection>(token, `${API_BASE}/connections`);
  }

  public connection(token: string, id: string): Promise<Result<Connection, ScmError>> {
    return this.send<Connection>(token, "GET", `${API_BASE}/connections/${enc(id)}`);
  }

  /** Sends only the declared fields, so a stray property (for example a token) can never reach the wire. */
  public createConnection(token: string, d: ConnectionDraft): Promise<Result<Connection, ScmError>> {
    const { name, providerType, authScheme, baseUrl, credentialRef } = d;
    return this.send<Connection>(token, "POST", `${API_BASE}/connections`, { name, providerType, authScheme, baseUrl, credentialRef });
  }

  public act(token: string, c: Connection, action: ConnectionAction): Promise<Result<Connection, ScmError>> {
    const path = `${API_BASE}/connections/${enc(c.publicId)}/${action}`;
    return this.send<Connection>(token, "POST", path, {}, c.version);
  }

  public repositories(token: string, connectionId = ""): Promise<Result<Repository[], ScmError>> {
    return this.listAll<Repository>(token, `${API_BASE}/repositories${query({ connectionId })}`);
  }

  public registerRepository(token: string, d: RepositoryDraft): Promise<Result<Repository, ScmError>> {
    const { connectionId, owner, name, purposes } = d;
    return this.send<Repository>(token, "POST", `${API_BASE}/repositories`, { connectionId, owner, name, purposes });
  }

  public deleteRepository(token: string, r: Repository): Promise<Result<null, ScmError>> {
    return this.send<null>(token, "DELETE", `${API_BASE}/repositories/${enc(r.publicId)}`, undefined, r.version);
  }

  public branches(token: string, repositoryId: string): Promise<Result<Branch[], ScmError>> {
    return this.listAll<Branch>(token, `${API_BASE}/repositories/${enc(repositoryId)}/branches`);
  }

  /** History can be long, so it is read one page at a time rather than followed to the end. */
  public async commits(token: string, repositoryId: string, branch: string, cursor = ""): Promise<Result<CommitPage, ScmError>> {
    const res = await this.call<CommitPage["items"]>(token, "GET", `${API_BASE}/repositories/${enc(repositoryId)}/commits${query({ branch, cursor })}`);
    if (!res.success) return res;
    return ok({ items: res.data.data ?? [], nextCursor: res.data.meta?.page?.nextCursor ?? "" });
  }

  public ciBindings(token: string, repositoryId: string): Promise<Result<CiBinding[], ScmError>> {
    return this.listAll<CiBinding>(token, `${API_BASE}/repositories/${enc(repositoryId)}/ci-bindings`);
  }

  public bindCi(token: string, repositoryId: string, d: BindingDraft): Promise<Result<CiBinding, ScmError>> {
    const { ciSystem, pipelineRef } = d;
    return this.send<CiBinding>(token, "POST", `${API_BASE}/repositories/${enc(repositoryId)}/ci-bindings`, { ciSystem, pipelineRef });
  }

  public trigger(token: string, b: CiBinding, d: TriggerDraft): Promise<Result<CiRun, ScmError>> {
    const { ref, commitSha } = d;
    return this.send<CiRun>(token, "POST", `${API_BASE}/repositories/${enc(b.repositoryId)}/ci-bindings/${enc(b.publicId)}/trigger`, { ref, commitSha });
  }

  public runs(token: string, b: CiBinding): Promise<Result<CiRun[], ScmError>> {
    return this.listAll<CiRun>(token, `${API_BASE}/repositories/${enc(b.repositoryId)}/ci-bindings/${enc(b.publicId)}/runs`);
  }

  /** Follows meta.page.nextCursor until the server says there is no more. */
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
