import type { CallIds, ClusterResult } from "../adapter/cluster-overview.adapter";
import { CORRELATION_HEADER, REQUEST_HEADER, TRACE_HEADER } from "../models/cluster-management.model";
import { BYTE_STEP, BYTE_UNITS, EVENT_WARNING, MESSAGE_MAX_CHARS, MILLICORES_PER_CORE, PERCENT_CRITICAL, PERCENT_MAX, PERCENT_WARN, STATUS_TONES, TEXT, type Tone } from "../constants/cluster-overview.constants";
import { CLUSTER_PAGE_LIMIT, CURSOR_PARAM, LIMIT_PARAM, type ClaimWire, type EventWire, type FootprintQuery, type ListWire, type OverviewWire, type PageMetaWire, type PolicyNamespaceWire, type ProblemDetail, type QuotaWire, type VolumeWire, type WorkloadWire } from "../models/cluster-overview.model";

const MAX_FRACTION_DIGITS = 1;
const DECIMAL_STEP = 1000;
/** Kubernetes quantity suffixes: binary (Ki..Ei) and decimal (n, u, m, k..E). */
const QUANTITY_FACTORS: Record<string, number> = {
  "": 1, n: 1e-9, u: 1e-6, m: 1e-3, k: DECIMAL_STEP, M: DECIMAL_STEP ** 2, G: DECIMAL_STEP ** 3, T: DECIMAL_STEP ** 4, P: DECIMAL_STEP ** 5, E: DECIMAL_STEP ** 6,
  Ki: BYTE_STEP, Mi: BYTE_STEP ** 2, Gi: BYTE_STEP ** 3, Ti: BYTE_STEP ** 4, Pi: BYTE_STEP ** 5, Ei: BYTE_STEP ** 6
};
const QUANTITY_PATTERN = /^([0-9]+(?:\.[0-9]+)?)([a-zA-Z]*)$/;

/** Parses a Kubernetes quantity string ("500m", "2Gi", "4") to a plain number; null when it is not a quantity. */
export function parseQuantity(value: string | undefined): number | null {
  const match = QUANTITY_PATTERN.exec((value ?? "").trim());
  const factor = match ? QUANTITY_FACTORS[match[2] ?? ""] : undefined;
  return match && factor !== undefined ? Number(match[1]) * factor : null;
}

/** Percent of a quota used; null when either side is not a quantity or the hard limit is zero. */
export function quotaPercent(quota: Pick<QuotaWire, "used" | "hard">): number | null {
  const used = parseQuantity(quota.used);
  const hard = parseQuantity(quota.hard);
  return used === null || hard === null || hard <= 0 ? null : percent(used, hard);
}

export function formatBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes < 0) return "";
  let value = bytes;
  let unit = 0;
  while (value >= BYTE_STEP && unit < BYTE_UNITS.length - 1) { value /= BYTE_STEP; unit++; }
  return `${Number(value.toFixed(unit === 0 ? 0 : MAX_FRACTION_DIGITS))} ${BYTE_UNITS[unit]}`;
}

export function formatMillicores(millicores: number): string {
  if (!Number.isFinite(millicores) || millicores < 0) return "";
  return millicores >= MILLICORES_PER_CORE ? `${Number((millicores / MILLICORES_PER_CORE).toFixed(MAX_FRACTION_DIGITS))} cores` : `${Math.round(millicores)}m`;
}

/** Percent of total, clamped to 0..100; zero total gives 0 so the bar never shows NaN. */
export function percent(used: number, total: number): number {
  if (!Number.isFinite(used) || !Number.isFinite(total) || total <= 0) return 0;
  return Math.min(PERCENT_MAX, Math.max(0, Math.round((used / total) * PERCENT_MAX)));
}

export function toneFor(status: string): Tone { return STATUS_TONES[status] ?? "gray"; }
export function usageTone(pct: number): Tone { return pct >= PERCENT_CRITICAL ? "red" : pct >= PERCENT_WARN ? "yellow" : "green"; }

/** Health word from the overview: unreachable, degraded (nodes down or warnings) or healthy. */
export function healthOf(overview: OverviewWire): "healthy" | "degraded" | "unreachable" {
  if (!overview.identity.reachable) return "unreachable";
  return overview.health.nodesNotReady > 0 || overview.health.warningEvents > 0 ? "degraded" : "healthy";
}

export function truncateMessage(message: string, max = MESSAGE_MAX_CHARS): string {
  return message.length <= max ? message : `${message.slice(0, max - 1)}…`;
}

/** Warnings first, then newest first within each group. */
export function sortEvents(events: readonly EventWire[]): EventWire[] {
  return [...events].sort((a, b) => Number(b.type === EVENT_WARNING) - Number(a.type === EVENT_WARNING) || Date.parse(b.lastSeen) - Date.parse(a.lastSeen));
}

export function paginate<T>(rows: readonly T[], page: number, size: number): T[] { return rows.slice(page * size, (page + 1) * size); }
export function pageCount(total: number, size: number): number { return Math.max(1, Math.ceil(total / size)); }

export { safeHttpUrl } from "../../../shared/utils.url";

/** Query params of one list page: always the API cap as `limit`, plus `cursor` when following nextCursor. */
export function pageParams(cursor?: string | null): Record<string, string> {
  return { [LIMIT_PARAM]: String(CLUSTER_PAGE_LIMIT), ...(cursor ? { [CURSOR_PARAM]: cursor } : {}) };
}

/** Reads `meta.page` from the response envelope; absent or malformed means no more pages. */
export function pageFromEnvelope(body: unknown): PageMetaWire {
  const page = (body as { meta?: { page?: PageMetaWire } } | null)?.meta?.page;
  return { hasMore: page?.hasMore === true, ...(typeof page?.nextCursor === "string" && page.nextCursor ? { nextCursor: page.nextCursor } : {}) };
}

/** The "more rows exist" notice shows when the API has another page or the cluster source itself was cut off. */
export function hasMoreRows(list: Partial<Pick<ListWire<unknown>, "hasMore" | "truncated">> | null | undefined): boolean {
  return Boolean(list?.hasMore || list?.truncated);
}

/** Appends a further page to what is already shown; non-list payloads are replaced. */
export function mergePages<T>(prev: T, next: T): T {
  const a = prev as unknown as Partial<ListWire<unknown>>;
  const b = next as unknown as Partial<ListWire<unknown>>;
  if (!Array.isArray(a.items) || !Array.isArray(b.items)) return next;
  return { ...next, items: [...a.items, ...b.items] } as T;
}

/** Namespaces that have no default-deny policy in either direction. */
export function namespacesWithoutDefaultDeny(namespaces: readonly PolicyNamespaceWire[]): string[] {
  return namespaces.filter((n) => !n.defaultDenyIngress && !n.defaultDenyEgress).map((n) => n.namespace);
}

export function ruleCount(rules: number | readonly unknown[]): number { return typeof rules === "number" ? rules : rules.length; }
export function labelsText(labels: Record<string, string> | undefined): string {
  const entries = Object.entries(labels ?? {});
  return entries.length ? entries.map(([k, v]) => `${k}=${v}`).join(", ") : TEXT.none;
}
/** CronJob reports active jobs as ready and has no desired count. */
export function readyText(w: Pick<WorkloadWire, "kind" | "ready" | "desired">): string {
  return w.kind === "CronJob" ? `${w.ready} ${TEXT.activeJobs}` : `${w.ready}/${w.desired}`;
}

export interface StorageTotals { requested: number; allocated: number; provided: number; claims: number; unbound: number }
const quantityOrZero = (value: string | undefined) => parseQuantity(value) ?? 0;
export function summarizeStorage(claims: readonly ClaimWire[], volumes: readonly VolumeWire[]): StorageTotals {
  return {
    requested: claims.reduce((sum, c) => sum + quantityOrZero(c.requested), 0),
    allocated: claims.reduce((sum, c) => sum + quantityOrZero(c.capacity), 0),
    provided: volumes.reduce((sum, v) => sum + quantityOrZero(v.capacity), 0),
    claims: claims.length,
    unbound: claims.filter((c) => c.phase !== "Bound").length
  };
}

export function footprintQueryError(query: FootprintQuery): boolean {
  const run = (query.runId ?? "").trim();
  return !(run || ((query.service ?? "").trim() && (query.namespace ?? "").trim()));
}

/** Polling runs only while the tab is mounted, visible and the user switched it on. */
export function shouldPoll(state: { enabled: boolean; mounted: boolean; hidden: boolean }): boolean {
  return state.enabled && state.mounted && !state.hidden;
}

export function problemText(body: ProblemDetail | null | undefined, fallback: string): string {
  return body?.detail || body?.title || fallback;
}

type Meta = { traceId?: string; requestId?: string; correlationId?: string };
/** Trace, request and correlation ids of a call: the envelope `meta` (or problem body) first, then the response headers. */
export function callIds(body: unknown, headers?: Headers | null): CallIds {
  const m = ((body as { meta?: Meta } | null)?.meta ?? body ?? {}) as Meta;
  return {
    traceId: m.traceId ?? headers?.get(TRACE_HEADER) ?? undefined,
    requestId: m.requestId ?? headers?.get(REQUEST_HEADER) ?? undefined,
    correlationId: m.correlationId ?? headers?.get(CORRELATION_HEADER) ?? undefined
  };
}

/** The failure result of a call: the problem's detail or title, its code, the HTTP status and the ids. */
export function failureOf(res: Response | null, body: unknown, fallback: string): Extract<ClusterResult<never>, { ok: false }> {
  const p = body as (ProblemDetail & { code?: string }) | null;
  return { ok: false, problem: problemText(p, fallback), status: res?.status, code: p?.code, ...callIds(body, res?.headers) };
}
