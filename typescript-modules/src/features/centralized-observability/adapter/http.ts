/**
 * Blueprint: shared HTTP/problem/idempotency/ETag/SSE helpers for centralized-observability adapters.
 * Invariants: mutations always include Idempotency-Key; If-Match supports numeric version or exact ETag string; 204 returns undefined safely.
 */
import { parseProblemPayload } from "../../../shared/errors/problem";
import { newIdempotencyKey } from "../../../shared/utils.keys";
import { authHeaders } from "../../../shared/utils.live";
import { fetchAllPages } from "../../../shared/utils.pages";
import { problem } from "../../../shared/utils.plain";
import { isNotConfigured } from "../models/monitoring.model";
import { drainSseBuffer, parseLogLineEvent, type LogLineEvent } from "../models/signals.model";
import { MonitoringError, problemOf } from "./monitoring.adapter";

export { MonitoringError, problemOf };

export interface RequestOptions {
  readonly method?: "GET" | "POST" | "PATCH" | "PUT" | "DELETE";
  readonly body?: unknown;
  readonly ifMatch?: string | number;
  readonly idempotencyKey?: string;
  readonly fetcher?: typeof fetch;
}

export interface ETaggedResponse<T> {
  readonly data: T;
  readonly etag: string | null;
}

export function buildUrl(base: string, path: string, query?: URLSearchParams): string {
  const qs = query?.toString() ?? "";
  return qs ? `${base}${path}?${qs}` : `${base}${path}`;
}

export function formatIfMatch(ifMatch: string | number): string {
  if (typeof ifMatch === "number") return `"${ifMatch}"`;
  const trimmed = ifMatch.trim();
  return trimmed;
}

export function buildRequestHeaders(token: string, opts: RequestOptions = {}): Record<string, string> {
  const method = opts.method ?? "GET";
  const hasBody = opts.body !== undefined;
  return {
    ...authHeaders(token),
    ...(hasBody ? { "Content-Type": "application/json" } : {}),
    ...(method === "GET" ? {} : { "Idempotency-Key": opts.idempotencyKey ?? newIdempotencyKey() }),
    ...(opts.ifMatch === undefined || String(opts.ifMatch).trim() === "" ? {} : { "If-Match": formatIfMatch(opts.ifMatch) })
  };
}

export async function requestWithETag<T>(url: string, token: string, opts: RequestOptions = {}): Promise<ETaggedResponse<T>> {
  const method = opts.method ?? "GET";
  const headers = buildRequestHeaders(token, opts);
  const init: RequestInit = {
    method,
    headers,
    ...(opts.body !== undefined ? { body: JSON.stringify(opts.body) } : {})
  };
  const fetcher = opts.fetcher ?? fetch;
  if (method === "GET") {
    const { response, body } = await fetchAllPages(url, init, fetcher);
    if (!response.ok) throw new MonitoringError(parseProblemPayload(response.status, body, problem(response.status)), isNotConfigured(body));
    return { data: (body?.data ?? body) as T, etag: response.headers.get("ETag") };
  }
  const response = await fetcher(url, init);
  if (response.status === 204) return { data: undefined as T, etag: response.headers.get("ETag") };
  const body = await response.json().catch(() => null);
  if (!response.ok) throw new MonitoringError(parseProblemPayload(response.status, body, problem(response.status)), isNotConfigured(body));
  return { data: (body?.data ?? body) as T, etag: response.headers.get("ETag") };
}

export async function requestData<T>(url: string, token: string, opts: RequestOptions = {}): Promise<T> {
  const { data } = await requestWithETag<T>(url, token, opts);
  return data;
}

export async function requestList<T>(url: string, token: string, fetcher?: typeof fetch): Promise<T[]> {
  const data = await requestData<unknown>(url, token, { fetcher });
  return Array.isArray(data) ? (data as T[]) : [];
}

export async function streamLogTail(
  url: string,
  token: string,
  handlers: Readonly<{
    onLine: (event: LogLineEvent) => void;
    onError?: (detail: string) => void;
  }>,
  signal?: AbortSignal,
  fetcher: typeof fetch = fetch
): Promise<void> {
  const response = await fetcher(url, {
    method: "GET",
    headers: { ...authHeaders(token), Accept: "text/event-stream" },
    signal
  });
  if (!response.ok) {
    const payload = await response.json().catch(() => null);
    throw new MonitoringError(parseProblemPayload(response.status, payload, problem(response.status)), isNotConfigured(payload));
  }
  if (!response.body) return;
  const reader = response.body.getReader();
  const decoder = new TextDecoder();
  let buffer = "";
  while (true) {
    const { value, done } = await reader.read();
    if (done) break;
    buffer += decoder.decode(value, { stream: true });
    const drained = drainSseBuffer(buffer);
    buffer = drained.rest;
    for (const evt of drained.events) {
      if (evt.event === "error") {
        handlers.onError?.("Log tail stream reported an error.");
        return;
      }
      if (evt.event === "line" || evt.event === "message") {
        const parsed = parseLogLineEvent(evt.data);
        if (parsed) handlers.onLine(parsed);
      }
    }
  }
}
