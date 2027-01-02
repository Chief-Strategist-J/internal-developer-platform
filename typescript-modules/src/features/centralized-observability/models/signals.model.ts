/**
 * Blueprint: models, path/query builders, and SSE parser for observability reads and log source ops.
 * Invariants: query params match declared backend route allow-lists; zero unknown or empty params are emitted.
 */

export const SIGNALS_ROUTES = {
  logFields: "/api/v1/observability/logs/fields",
  logTail: "/api/v1/observability/logs/tail",
  logSources: "/api/v1/observability/logs/sources",
  metricsCatalog: "/api/v1/observability/metrics/catalog",
  metricsLabels: "/api/v1/observability/metrics/available-labels",
  recordingRules: "/api/v1/observability/metrics/recording-rules",
  metricsTarget: "/api/v1/observability/metrics/targets",
  metricsCoverage: "/api/v1/observability/metrics/coverage",
  traces: "/api/v1/observability/traces",
  traceServices: "/api/v1/observability/traces/services",
  networkLatency: "/api/v1/observability/network/latency",
  networkProbes: "/api/v1/observability/network/probes",
  networkDns: "/api/v1/observability/network/dns",
  networkErrors: "/api/v1/observability/network/errors"
} as const;

export interface OpsResource<TSpec = Record<string, unknown>, TStatus = Record<string, unknown>> {
  readonly id: string;
  readonly spec: TSpec;
  readonly status: TStatus;
  readonly version: number;
  readonly createdAt: string;
  readonly updatedAt: string;
}

export interface LogSourceSpec {
  readonly name: string;
  readonly serverId: string;
  readonly type: string;
  readonly path: string;
  readonly selector: string;
  readonly enabled: boolean;
}

export interface LogSourcePatch {
  readonly name?: string;
  readonly path?: string;
  readonly selector?: string;
  readonly enabled?: boolean;
}

export interface LogLineEvent {
  readonly timestamp: string;
  readonly line: string;
  readonly labels: Readonly<Record<string, string>>;
}

export interface MonitoringTarget {
  readonly job: string;
  readonly instance: string;
  readonly health: string;
  readonly lastScrape: string;
}

export interface Capability {
  readonly name: string;
  readonly status: string;
}

export interface CoverageReport {
  readonly serverId?: string;
  readonly verified: number;
  readonly applicable: number;
  readonly ratio: number | null;
  readonly capabilities: readonly Capability[];
  readonly targetsUp?: number;
  readonly targetsDown?: number;
}

export interface TimeWindowParams {
  readonly start?: string;
  readonly end?: string;
}

export interface PageParams {
  readonly limit?: number;
  readonly cursor?: string;
}

export interface LogFieldsParams extends TimeWindowParams, PageParams {
  readonly query: string;
}

export interface TraceSearchParams extends TimeWindowParams, PageParams {
  readonly q?: string;
  readonly tags?: string;
  readonly minDuration?: string;
  readonly maxDuration?: string;
}

export function cleanQueryParams(entries: ReadonlyArray<readonly [string, string | number | undefined]>): URLSearchParams {
  const params = new URLSearchParams();
  for (const [key, value] of entries) {
    if (value !== undefined && String(value).trim() !== "") params.set(key, String(value).trim());
  }
  return params;
}

export function buildLogFieldsQuery(p: LogFieldsParams): URLSearchParams {
  return cleanQueryParams([
    ["query", p.query],
    ["start", p.start],
    ["end", p.end],
    ["limit", p.limit],
    ["cursor", p.cursor]
  ]);
}

export function buildLogTailQuery(query: string): URLSearchParams {
  return cleanQueryParams([["query", query]]);
}

export function buildWindowQuery(p: TimeWindowParams & PageParams): URLSearchParams {
  return cleanQueryParams([
    ["start", p.start],
    ["end", p.end],
    ["limit", p.limit],
    ["cursor", p.cursor]
  ]);
}

export function buildTraceSearchQuery(p: TraceSearchParams): URLSearchParams {
  return cleanQueryParams([
    ["q", p.q],
    ["tags", p.tags],
    ["start", p.start],
    ["end", p.end],
    ["minDuration", p.minDuration],
    ["maxDuration", p.maxDuration],
    ["limit", p.limit],
    ["cursor", p.cursor]
  ]);
}

export function buildLogSourcePath(id: string): string {
  return `${SIGNALS_ROUTES.logSources}/${encodeURIComponent(id)}`;
}

export function buildMetricTargetPath(targetId: string): string {
  return `${SIGNALS_ROUTES.metricsTarget}/${encodeURIComponent(targetId)}`;
}

export function buildLogSourcePatchBody(patch: LogSourcePatch): LogSourcePatch {
  const out: { name?: string; path?: string; selector?: string; enabled?: boolean } = {};
  if (patch.name !== undefined) out.name = patch.name.trim();
  if (patch.path !== undefined) out.path = patch.path.trim();
  if (patch.selector !== undefined) out.selector = patch.selector.trim();
  if (patch.enabled !== undefined) out.enabled = patch.enabled;
  return out;
}

export interface ParsedSseEvent {
  readonly event: string;
  readonly data: string;
}

export function parseSseBlock(block: string): ParsedSseEvent | null {
  const lines = block.split(/\r?\n/);
  let event = "message";
  const dataLines: string[] = [];
  for (const line of lines) {
    if (line.startsWith("event:")) event = line.slice(6).trim();
    else if (line.startsWith("data:")) dataLines.push(line.slice(5).trimStart());
  }
  if (dataLines.length === 0) return null;
  return { event, data: dataLines.join("\n") };
}

export function drainSseBuffer(buffer: string): { events: ParsedSseEvent[]; rest: string } {
  const normalized = buffer.replace(/\r\n/g, "\n");
  const parts = normalized.split("\n\n");
  const rest = parts.pop() ?? "";
  const events: ParsedSseEvent[] = [];
  for (const part of parts) {
    const parsed = parseSseBlock(part);
    if (parsed) events.push(parsed);
  }
  return { events, rest };
}

export function parseLogLineEvent(raw: string): LogLineEvent | null {
  try {
    const parsed = JSON.parse(raw) as Partial<LogLineEvent>;
    if (typeof parsed.line !== "string" || typeof parsed.timestamp !== "string") return null;
    return { timestamp: parsed.timestamp, line: parsed.line, labels: parsed.labels ?? {} };
  } catch {
    return null;
  }
}

export function validateLogSourceSpec(spec: LogSourceSpec): string | null {
  if (!spec.name.trim()) return "Name is required.";
  if (!spec.type.trim()) return "Type is required.";
  if (!spec.path.trim() && !spec.selector.trim()) return "Provide a log path or selector.";
  return null;
}
