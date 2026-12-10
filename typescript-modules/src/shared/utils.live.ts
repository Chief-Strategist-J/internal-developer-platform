import { show } from "./utils.plain";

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

export function cell(value: unknown, column = ""): string {
  if (value === null || value === undefined || value === "") return "—";
  if (typeof value === "boolean") return value ? "Yes" : "No";
  if (typeof value === "number" && /usd$/i.test(column)) return `$${value.toLocaleString("en-US")}`;
  if (typeof value === "object") return Object.keys(value).length === 0 ? "—" : JSON.stringify(value);
  return show(String(value), column);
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
