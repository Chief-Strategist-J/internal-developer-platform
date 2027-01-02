/**
 * Blueprint: shapes and pure rules of the reliability overview, as the OpenAPI publishes them.
 */
export type ServiceState = "DOWN" | "DEGRADED" | "UNKNOWN" | "OPERATIONAL";

export interface ServiceStatus {
  readonly name: string;
  readonly state: ServiceState;
  readonly p95Ms: number | null;
  readonly thresholdMs: number | null;
  readonly samples: number;
  readonly failedSamples: number;
  readonly lastCheckedAt: string | null;
  readonly checkIntervalSeconds: number;
  readonly stale: boolean;
}

export interface ServiceStatusSummary {
  readonly asOf: string;
  readonly windowSeconds: number;
  readonly checkIntervalSeconds: number | null;
  readonly total: number;
  readonly operational: number;
  readonly services: readonly ServiceStatus[];
}

export const TIME_RANGE_CHOICES = [
  { value: "1h", label: "Last 1 h" },
  { value: "6h", label: "Last 6 h" },
  { value: "24h", label: "Last 24 h" },
  { value: "7d", label: "Last 7 d" },
  { value: "30d", label: "Last 30 d" }
] as const;
export type TimeRange = (typeof TIME_RANGE_CHOICES)[number]["value"];
export const DEFAULT_RANGE: TimeRange = "24h";

export interface OverviewFilter {
  readonly environment: string;
  readonly cluster: string;
  readonly serviceIds: readonly string[];
  readonly timeRange: TimeRange;
}

export interface ViewInput extends OverviewFilter {
  readonly name: string;
  readonly scope: "private" | "tenant";
  readonly pinnedCards: readonly string[];
}

export interface SavedView extends ViewInput {
  readonly id: string;
  readonly ownerId: string;
  readonly version: number;
}

/** BR-SW-07: the worst state comes first. */
const WORST_FIRST: readonly ServiceState[] = ["DOWN", "DEGRADED", "UNKNOWN", "OPERATIONAL"];
export const worstFirst = (services: readonly ServiceStatus[]) =>
  [...services].sort((a, b) => WORST_FIRST.indexOf(a.state) - WORST_FIRST.indexOf(b.state) || a.name.localeCompare(b.name));

/** "341 ms", "1.8 s", or "Unknown" when there is no sample. */
export function formatMs(ms: number | null | undefined): string {
  if (ms === null || ms === undefined) return "Unknown";
  return ms >= 1000 ? `${Number((ms / 1000).toFixed(2))} s` : `${Math.round(ms)} ms`;
}

export function formatWindow(seconds: number): string {
  if (seconds % 3600 === 0) return `${seconds / 3600} h`;
  return seconds % 60 === 0 ? `${seconds / 60} min` : `${seconds} s`;
}

/** The filter and range as link parameters (BR-VIEW-03): names and ids only. */
export function filterParams(filter: OverviewFilter): URLSearchParams {
  const params = new URLSearchParams({ range: filter.timeRange });
  if (filter.environment) params.set("environment", filter.environment);
  if (filter.cluster) params.set("cluster", filter.cluster);
  for (const id of filter.serviceIds) params.append("serviceId", id);
  return params;
}

export function filterFromSearch(search: string): OverviewFilter {
  const params = new URLSearchParams(search);
  const range = TIME_RANGE_CHOICES.find((c) => c.value === params.get("range"))?.value ?? DEFAULT_RANGE;
  return { environment: params.get("environment") ?? "", cluster: params.get("cluster") ?? "", serviceIds: params.getAll("serviceId"), timeRange: range };
}

export type DayStatus = "DOWN" | "SLOW" | "UP" | "NO_DATA";

export interface UptimeDay {
  readonly date: string;
  readonly status: DayStatus;
  readonly totalChecks: number;
  readonly downtimeSeconds: number;
}

export interface UptimeService {
  readonly name: string;
  readonly uptimePercent: number | null;
  readonly observedDays: number;
  readonly days: readonly UptimeDay[];
}

export interface UptimeSummary {
  readonly asOf: string;
  readonly days: number;
  readonly downDays: number;
  readonly services: readonly UptimeService[];
}

export const downtimeOf = (service: UptimeService) => (service.days ?? []).reduce((sum, d) => sum + d.downtimeSeconds, 0);

/** "33 min down", "1 h 57 min down". */
export function formatDowntime(seconds: number): string {
  if (seconds === 0) return "no downtime";
  if (seconds < 60) return `${seconds} s down`;
  const minutes = Math.round(seconds / 60);
  return minutes < 60 ? `${minutes} min down` : `${Math.floor(minutes / 60)} h ${minutes % 60} min down`;
}

/** Tenant settings of the overview; null means nobody has set it. */
export interface OverviewSettings {
  readonly hostAlertPercent: number | null;
  readonly hostTopN: number | null;
  readonly slowRatioPercent: number | null;
  readonly regionDegradedPercent: number | null;
}

export const SETTING_FIELDS: readonly { key: keyof OverviewSettings; label: string }[] = [
  { key: "hostAlertPercent", label: "Host CPU alert line (%)" },
  { key: "hostTopN", label: "Hot hosts to show" },
  { key: "slowRatioPercent", label: "Share of slow checks that marks a day slow (%)" },
  { key: "regionDegradedPercent", label: "Slower than usual that marks a region degraded (%)" }
];

export interface HotHost {
  readonly instance: string;
  readonly name: string;
  readonly zone: string | null;
  readonly cpuPercent: number;
  readonly memoryPercent: number | null;
  readonly aboveAlert: boolean;
}

export interface HotHostSummary {
  readonly asOf: string;
  readonly alertPercent: number;
  readonly totalHosts: number;
  readonly aboveCount: number;
  readonly withoutMetrics: number;
  readonly hosts: readonly HotHost[];
}

export interface LatencyPoint {
  readonly at: string;
  readonly p50Ms: number | null;
  readonly p95Ms: number | null;
  readonly p99Ms: number | null;
}

export interface LatencySummary {
  readonly asOf: string;
  readonly range: TimeRange;
  readonly serviceName: string;
  readonly points: readonly LatencyPoint[];
  readonly medianP95Ms: number | null;
  readonly deltaPercent: number | null;
  readonly thresholdMs: number | null;
  readonly changes: readonly { readonly kind: string; readonly summary: string; readonly occurredAt: string }[];
  readonly changesAvailable: boolean;
}

/** SVG path of one series in a width by height box; a gap breaks the line (BR-LAT-01). */
export function linePath(values: readonly (number | null)[], max: number, width: number, height: number): string {
  let open = false;
  return values.map((v, i) => {
    if (v === null) {
      open = false;
      return "";
    }
    const x = values.length > 1 ? (i * width) / (values.length - 1) : 0;
    const command = `${open ? "L" : "M"}${x.toFixed(1)} ${(height - (v / max) * height).toFixed(1)}`;
    open = true;
    return command;
  }).join("");
}

/** Top of a three step axis: 1, 2, 2.5 or 5 times a power of ten per step, covering the value. */
export function niceMax(value: number): number {
  const raw = value / 3 || 1;
  const power = 10 ** Math.floor(Math.log10(raw));
  return 3 * power * [1, 2, 2.5, 5, 10].find((m) => m * power >= raw)!;
}
