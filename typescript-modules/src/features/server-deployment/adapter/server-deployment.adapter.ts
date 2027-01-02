import { httpError } from "../../../shared/errors/problem";
import { listRows } from "../../../shared/backend-lists";
import { keyForAttempt } from "../../../shared/utils.keys";
import { authHeaders } from "../../../shared/utils.live";
import { fetchAllPages } from "../../../shared/utils.pages";
import { buildCursorQuery, formatIfMatch, type CursorPage, type CursorQuery } from "../models/server-deployment.discovery.model";
import type { Page } from "../models/server-deployment.model";

export interface RequestOptions {
  /** Optimistic concurrency token sent as `If-Match` (numbers are quoted as `"<n>"`). */
  ifMatch?: string | number;
  /** Defaults to true for POST/PATCH; set false on `:validate` / `/validate` twins that take no Idempotency-Key. */
  idempotent?: boolean;
  /** Omit request body so `Content-Length` stays 0 for bodyless POST endpoints. */
  noBody?: boolean;
}

export class ServerDeploymentHttpAdapter {
  private readonly attempts = new Map<string, string>();

  constructor(private readonly baseUrl: string, private readonly token: string) {}

  private async call(path: string, method = "GET", body?: object, options?: RequestOptions, allPages = false): Promise<any> {
    const needsIdempotency = (method === "POST" || method === "PATCH") && options?.idempotent !== false;
    const serialized = options?.noBody || body === undefined ? undefined : JSON.stringify(body);
    const attempt = needsIdempotency ? `${method} ${path} ${serialized ?? ""}` : "";
    const ifMatch = options?.ifMatch !== undefined ? formatIfMatch(options.ifMatch) : "";
    const headers: Record<string, string> = {
      ...authHeaders(this.token),
      ...(serialized !== undefined ? { "Content-Type": "application/json" } : {}),
      ...(ifMatch ? { "If-Match": ifMatch } : {}),
      ...(attempt ? { "Idempotency-Key": keyForAttempt(this.attempts, attempt) } : {})
    };
    const url = `${this.baseUrl}${path}`;
    const init: RequestInit = { method, headers, body: serialized, cache: "no-store" };
    const result = await (allPages ? fetchAllPages(url, init) : fetch(url, init).then(async (response) => ({ response, body: await response.json().catch(() => null) }))).catch(() => null);
    if (!result) throw new Error("The server could not be reached.");
    const { response, body: json } = result;
    // A 5xx or a lost response leaves the outcome unknown, so a retry keeps its key.
    if (attempt && response.status < 500) this.attempts.delete(attempt);
    if (!response.ok) throw httpError(response.status, json, `${json?.detail ?? json?.title ?? `Request failed: HTTP ${response.status}`}${json?.traceId ? ` (trace ${json.traceId})` : ""}`);
    return json;
  }

  public async list<T>(path: string): Promise<T[]> {
    const json = await this.call(path, "GET", undefined, undefined, true);
    return (json?.data?.items ?? listRows(json)) as T[];
  }

  public async page<T>(path: string): Promise<Page<T>> {
    const json = await this.call(path, "GET", undefined, undefined, true);
    return { items: (json?.data?.items ?? listRows(json)) as T[], truncated: json?.data?.truncated === true };
  }

  /** Reads cursor-paginated endpoints using `meta.page` (`nextCursor`, `hasMore`). */
  public async cursorPage<T>(path: string, query?: CursorQuery): Promise<CursorPage<T>> {
    const json = await this.call(`${path}${buildCursorQuery(query)}`);
    const pageMeta = json?.meta?.page as { nextCursor?: string; hasMore?: boolean; partial?: boolean; warnings?: string[] } | undefined;
    const items = (Array.isArray(json?.data) ? json.data : (json?.data?.items ?? listRows(json))) as T[];
    const hasMore = pageMeta?.hasMore === true || json?.data?.truncated === true;
    return {
      items,
      truncated: hasMore,
      hasMore,
      ...(pageMeta?.nextCursor ? { nextCursor: pageMeta.nextCursor } : {}),
      ...(pageMeta?.partial !== undefined ? { partial: pageMeta.partial } : {}),
      ...(pageMeta?.warnings ? { warnings: pageMeta.warnings } : {})
    };
  }

  public async read<T>(path: string): Promise<T> {
    return (await this.call(path))?.data as T;
  }

  public async post<T>(path: string, body?: object, options?: RequestOptions): Promise<T> {
    const payload = options?.noBody ? undefined : (body ?? {});
    return (await this.call(path, "POST", payload, options))?.data as T;
  }

  public async postEmpty<T>(path: string, options?: Omit<RequestOptions, "noBody">): Promise<T> {
    return (await this.call(path, "POST", undefined, { ...options, noBody: true }))?.data as T;
  }

  /** Calls a validation twin: POST without Idempotency-Key and without body when omitted. */
  public async validate<T = { valid: boolean }>(path: string, body?: object): Promise<T> {
    return (await this.call(path, "POST", body, { idempotent: false, noBody: body === undefined }))?.data as T;
  }

  public async patch<T>(path: string, body: object, options?: RequestOptions): Promise<T> {
    return (await this.call(path, "PATCH", body, options))?.data as T;
  }

  public async put<T>(path: string, body: object, options?: RequestOptions): Promise<T> {
    return (await this.call(path, "PUT", body, options))?.data as T;
  }

  public async remove<T = void>(path: string, options?: RequestOptions): Promise<T> {
    return (await this.call(path, "DELETE", undefined, options))?.data as T;
  }
}
