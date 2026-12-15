import { BYTE_STEP, BYTE_UNITS, EVENT_WARNING, MESSAGE_MAX_CHARS, MILLICORES_PER_CORE, PERCENT_CRITICAL, PERCENT_MAX, PERCENT_WARN, STATUS_TONES, TEXT, type Tone } from "../constants/cluster-overview.constants";
import type { ClaimWire, EventWire, FootprintQuery, OverviewWire, PolicyNamespaceWire, ProblemDetail, QuotaWire, VolumeWire, WorkloadWire } from "../models/cluster-overview.model";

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

/** Only http(s) links become clickable; anything else is shown as plain text. */
export function safeHttpUrl(value: string): string | null {
  try {
    const url = new URL(value);
    return url.protocol === "http:" || url.protocol === "https:" ? url.href : null;
  } catch { return null; }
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
