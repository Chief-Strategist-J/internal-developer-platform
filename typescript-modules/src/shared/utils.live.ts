import { label, show } from "./utils.plain";

// API reads come back as a list, a paged object, or a single record; the table wants rows.
export function rowsOf(data: unknown): Array<Record<string, unknown>> {
  if (Array.isArray(data)) return data.map((r) => (r && typeof r === "object" ? r as Record<string, unknown> : { value: r }));
  if (!data || typeof data !== "object") return [];
  const record = data as Record<string, unknown>;
  const list = Object.values(record).find(Array.isArray);
  if (list) return rowsOf(list);
  if (record["settings"] && typeof record["settings"] === "object") {
    return Object.entries(record["settings"] as Record<string, { value?: unknown; source?: unknown }>).map(([setting, v]) => ({ setting, value: v.value, source: v.source }));
  }
  return Object.entries(record).map(([field, value]) => ({ field, value }));
}

function isPrimitive(value: unknown): value is string | number | boolean {
  return typeof value === "string" || typeof value === "number" || typeof value === "boolean";
}

function formatScalar(value: unknown, column: string): string {
  if (value === null || value === undefined || value === "") return "—";
  if (typeof value === "boolean") return value ? "Yes" : "No";
  if (typeof value === "number" && /usd$/i.test(column)) return `$${value.toLocaleString("en-US")}`;
  return show(String(value), column);
}

function formatLeaf(value: unknown, column: string): string {
  if (value === null || value === undefined || value === "") return "—";
  if (Array.isArray(value)) {
    if (value.length === 0) return "—";
    if (value.length <= 3 && value.every(isPrimitive)) return value.map((item) => formatScalar(item, column)).join(", ");
    return `${value.length} ${value.length === 1 ? "item" : "items"}`;
  }
  if (typeof value === "object") {
    const keys = Object.keys(value);
    return keys.length === 0 ? "—" : `${keys.length} ${keys.length === 1 ? "field" : "fields"}`;
  }
  return formatScalar(value, column);
}

function formatRecord(record: Record<string, unknown>): string {
  const entries = Object.entries(record).filter(([, v]) => v !== null && v !== undefined && v !== "");
  if (entries.length === 0) return "—";
  const shown = entries.slice(0, 3).map(([k, v]) => `${label(k)}: ${formatLeaf(v, k)}`).join(", ");
  return entries.length > 3 ? `${shown} (+${entries.length - 3} more)` : shown;
}

export function cell(value: unknown, column = ""): string {
  if (value === null || value === undefined || value === "") return "—";
  if (Array.isArray(value)) {
    if (value.length === 0) return "—";
    if (value.length <= 3 && value.every(isPrimitive)) return value.map((item) => formatScalar(item, column)).join(", ");
    return `${value.length} ${value.length === 1 ? "item" : "items"}`;
  }
  if (typeof value === "object") return formatRecord(value as Record<string, unknown>);
  return formatScalar(value, column);
}

// The image inventory API reads the tenant from the query only.
export function readUrl(path: string, headers: Record<string, string>): string {
  return path.endsWith("/image-security/inventory") ? `${path}?tenantId=${encodeURIComponent(headers["X-Tenant-ID"] ?? "")}` : path;
}

// Several read APIs require the tenant as a header; the server still checks it against the token.
export function authHeaders(token: string): Record<string, string> {
  try {
    const claims = JSON.parse(atob((token.split(".")[1] ?? "").replaceAll("-", "+").replaceAll("_", "/"))) as { tenantId?: string };
    return { Authorization: `Bearer ${token}`, ...(claims.tenantId ? { "X-Tenant-ID": claims.tenantId } : {}) };
  } catch {
    return { Authorization: `Bearer ${token}` };
  }
}
