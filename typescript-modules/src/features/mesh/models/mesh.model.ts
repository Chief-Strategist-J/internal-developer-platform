/**
 * Mesh models: the screens, the endpoints each one reads and how rows are shaped for a table.
 */
import { NETWORK_ENDPOINTS as E } from "../../../shared/constants/network.constants";

export const LOCAL_CLUSTER = "local";
export const SETTINGS_PATH = "/api/v1/mesh/settings";

const SECONDS_PER_MINUTE = 60;

export interface MeshPanel {
  readonly label: string;
  readonly path: string;
  /** "range" panels send from/to, "window" panels send window seconds. */
  readonly time?: "range" | "window";
}

export const CLUSTER_PANELS: readonly MeshPanel[] = [
  { label: "Overview", path: E.mesh },
  { label: "Status", path: E.meshStatus },
  { label: "Version", path: E.meshVersion },
  { label: "Capabilities", path: E.meshCapabilities },
  { label: "Control plane", path: E.meshControlPlane },
  { label: "Workloads", path: E.meshWorkloads },
  { label: "Topology", path: E.meshTopology, time: "window" }
];

export const OBSERVABILITY_PANELS: readonly MeshPanel[] = [
  { label: "Summary", path: E.meshObsOverview, time: "range" },
  { label: "Topology", path: E.meshObsTopology, time: "range" },
  { label: "Traffic", path: E.meshObsTraffic, time: "range" },
  { label: "Latency", path: E.meshObsLatency, time: "range" },
  { label: "Errors", path: E.meshObsErrors, time: "range" },
  { label: "Throughput", path: E.meshObsThroughput, time: "range" },
  { label: "Connections", path: E.meshObsConnections, time: "range" },
  { label: "Traces", path: E.meshObsTraces, time: "range" }
];

export const SERVICE_PANELS: readonly MeshPanel[] = [
  { label: "Details", path: E.meshServiceByID },
  { label: "Health", path: E.meshServiceHealth, time: "window" },
  { label: "Versions", path: E.meshServiceVersions },
  { label: "Endpoints", path: E.meshServiceEndpoints },
  { label: "Routes", path: E.meshServiceRoutes },
  { label: "Traffic", path: E.meshServiceTraffic, time: "window" },
  { label: "Callers", path: E.meshServiceCallers, time: "window" },
  { label: "Dependencies", path: E.meshServiceDependencies, time: "window" },
  { label: "Metrics", path: E.meshServiceMetrics, time: "range" },
  { label: "Version metrics", path: E.meshObsServiceVersions, time: "range" },
  { label: "Request metrics", path: E.meshObsServiceMetrics, time: "range" },
  { label: "Traces", path: E.meshServiceTraces, time: "range" },
  { label: "Logs", path: E.meshServiceLogs, time: "range" }
];

export interface MeshTarget {
  readonly clusterId: string;
  readonly minutes: string;
  readonly serviceId?: string;
  readonly traceId?: string;
  readonly namespace?: string;
}

export function meshUrl(path: string, target: MeshTarget, time?: MeshPanel["time"], now = new Date()): string {
  const url = path
    .replace("{clusterId}", encodeURIComponent(target.clusterId))
    .replace("{id}", encodeURIComponent(target.serviceId ?? ""))
    .replace("{traceId}", encodeURIComponent(target.traceId ?? ""))
    .replace("{namespace}", encodeURIComponent(target.namespace ?? ""));
  const seconds = Number(target.minutes) * SECONDS_PER_MINUTE;
  const params = new URLSearchParams();
  if (time === "window" && seconds > 0) params.set("window", String(seconds));
  if (time === "range" && seconds > 0) {
    params.set("from", new Date(now.getTime() - seconds * 1000).toISOString());
    params.set("to", now.toISOString());
  }
  return params.size ? `${url}?${params}` : url;
}

export type MeshRow = Record<string, unknown>;

export interface MeshNamespace {
  readonly name: string;
  readonly enrolled: boolean;
  readonly protected: boolean;
  readonly pods: number;
  readonly sidecarPods: number;
  readonly restartRequiredPods: number;
}

export interface MeshService {
  readonly id: string;
  readonly namespace: string;
  readonly name: string;
  readonly type: string;
  readonly enrolled: boolean;
}

export interface MeshSettings {
  readonly configured: boolean;
  readonly requestTimeoutSeconds: number;
  readonly maxItems: number;
  readonly defaultWindowSeconds: number;
  readonly maxWindowSeconds: number;
  readonly windowChoicesMinutes: readonly number[];
  readonly version: number;
}

export type MeshSettingsDraft = Record<"requestTimeoutSeconds" | "maxItems" | "defaultWindowSeconds" | "maxWindowSeconds" | "windowChoicesMinutes", string>;

export const SETTINGS_FIELDS: readonly (readonly [keyof MeshSettingsDraft, string])[] = [
  ["requestTimeoutSeconds", "Request timeout (seconds)"],
  ["maxItems", "Maximum items per list"],
  ["defaultWindowSeconds", "Default telemetry window (seconds)"],
  ["maxWindowSeconds", "Maximum telemetry window (seconds)"],
  ["windowChoicesMinutes", "Time window choices (minutes, comma separated)"]
];

/** Empty until saved: the platform assumes no limit of its own. */
export function toDraft(settings: MeshSettings | null): MeshSettingsDraft {
  const show = (value: number | undefined) => (settings?.configured ? String(value) : "");
  return {
    requestTimeoutSeconds: show(settings?.requestTimeoutSeconds),
    maxItems: show(settings?.maxItems),
    defaultWindowSeconds: show(settings?.defaultWindowSeconds),
    maxWindowSeconds: show(settings?.maxWindowSeconds),
    windowChoicesMinutes: settings?.windowChoicesMinutes.join(", ") ?? ""
  };
}

export function fromDraft(draft: MeshSettingsDraft, version: number) {
  return {
    requestTimeoutSeconds: Number(draft.requestTimeoutSeconds),
    maxItems: Number(draft.maxItems),
    defaultWindowSeconds: Number(draft.defaultWindowSeconds),
    maxWindowSeconds: Number(draft.maxWindowSeconds),
    windowChoicesMinutes: draft.windowChoicesMinutes.split(",").map((part) => Number(part.trim())).filter((n) => n > 0),
    version
  };
}

export interface MeshValidation {
  readonly valid: boolean;
  readonly findings: readonly { readonly severity: string; readonly message: string }[];
}

export function cell(value: unknown): string {
  if (value === null || value === undefined) return "not collected";
  return typeof value === "object" ? JSON.stringify(value) : String(value);
}

/** Splits any response into its scalar fields and one table per list, so no field is dropped. */
export function sections(data: unknown): { fields: [string, string][]; tables: [string, MeshRow[]][] } {
  if (Array.isArray(data)) return { fields: [], tables: [["rows", data as MeshRow[]]] };
  const fields: [string, string][] = [];
  const tables: [string, MeshRow[]][] = [];
  const walk = (record: MeshRow, prefix: string) => {
    for (const [name, value] of Object.entries(record)) {
      const key = `${prefix}${name}`;
      if (Array.isArray(value)) tables.push([key, value.map((row) => (typeof row === "object" ? (row as MeshRow) : { value: row }))]);
      else if (value && typeof value === "object" && Object.keys(value).length > 0) walk(value as MeshRow, `${key}.`);
      else fields.push([key, cell(value)]);
    }
  };
  walk((data ?? {}) as MeshRow, "");
  return { fields, tables };
}

/** Why the answer carries no telemetry, or empty when it was collected or does not apply. */
export function telemetryGap(data: unknown): string {
  const telemetry = (data as { telemetry?: { collected?: boolean; reason?: string } } | null)?.telemetry;
  return telemetry?.collected === false ? (telemetry.reason ?? "") : "";
}
