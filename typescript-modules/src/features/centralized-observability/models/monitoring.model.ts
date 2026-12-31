/**
 * Blueprint: shapes of the monitoring connection and catalog APIs, and the pure rules that turn a catalog operation into a request.
 * Invariants: source ids are the fixed interface list; operations come only from the catalog.
 */
export const MONITORING_SOURCES = [
  "prometheus", "grafana", "loki", "tempo", "otel", "alertmanager", "node_exporter", "blackbox", "snmp", "cadvisor",
  "hubble", "calico", "apiserver", "kubelet", "scheduler", "controller_manager", "etcd", "aws", "gcp", "application"
] as const;
export const NOT_CONFIGURED_RULE = "SOURCE_NOT_CONFIGURED";

export interface Connection {
  readonly source: string;
  readonly baseUrl: string;
  readonly hasToken: boolean;
  readonly updatedAt: string;
  readonly version: number;
}

export interface Param {
  readonly name: string;
  readonly required: boolean;
}

export interface Operation {
  readonly id: string;
  readonly source: string;
  readonly group: string;
  readonly title: string;
  readonly method: string;
  readonly path: string;
  readonly params: readonly Param[] | null;
  readonly configured: boolean;
}

const placeholders = (path: string) => [...path.matchAll(/\{(\w+)\}/g)].map((m) => m[1]!);

/** The declared params, plus any path placeholder the catalog did not declare. */
export function fieldsOf(op: Operation): Param[] {
  const declared = op.params ?? [];
  const missing = placeholders(op.path).filter((name) => !declared.some((p) => p.name === name));
  return [...missing.map((name) => ({ name, required: true })), ...declared];
}

const bodyValue = (text: string): unknown => {
  if (!/^\s*[[{]/.test(text)) return text;
  try { return JSON.parse(text) as unknown; } catch { return text; }
};

/** Placeholders fill the path; the rest is the query of a GET, or the JSON body of anything else. Empty values are left out. */
export function buildRequest(op: Operation, values: Readonly<Record<string, string>>): { path: string; method: string; body?: string } {
  const inPath = placeholders(op.path);
  const path = op.path.replace(/\{(\w+)\}/g, (_, name: string) => encodeURIComponent(values[name] ?? ""));
  const rest = Object.entries(values).filter(([name, value]) => value !== "" && !inPath.includes(name));
  const method = op.method.toUpperCase();
  if (method !== "GET") return { path, method, body: JSON.stringify(Object.fromEntries(rest.map(([k, v]) => [k, bodyValue(v)]))) };
  const query = new URLSearchParams(rest).toString();
  return { path: query ? `${path}?${query}` : path, method };
}

export function filterOperations(ops: readonly Operation[], search: string, source: string): Operation[] {
  const needle = search.trim().toLowerCase();
  return ops.filter((op) => (!source || op.source === source) && `${op.title} ${op.group} ${op.source} ${op.path}`.toLowerCase().includes(needle));
}

export const groupsOf = (ops: readonly Operation[]) => [...new Set(ops.map((op) => op.group))].map((group) => ({ group, ops: ops.filter((op) => op.group === group) }));

/** A source operation wraps its answer in {contentType, body}; platform routes answer the data itself. */
export function resultOf(data: unknown): unknown {
  return data && typeof data === "object" && "contentType" in data && "body" in data ? data.body : data;
}

export function tableOf(body: unknown): { columns: string[]; rows: Record<string, unknown>[] } | null {
  if (!Array.isArray(body) || body.length === 0 || !body.every((r) => r && typeof r === "object" && !Array.isArray(r))) return null;
  const rows = body as Record<string, unknown>[];
  return { rows, columns: [...new Set(rows.flatMap((r) => Object.keys(r)))] };
}

export const isNotConfigured = (problem: unknown) => {
  const { code, errors } = (problem ?? {}) as { code?: string; errors?: { rule?: string }[] };
  return code === NOT_CONFIGURED_RULE || Boolean(errors?.some((e) => e.rule === NOT_CONFIGURED_RULE));
};
