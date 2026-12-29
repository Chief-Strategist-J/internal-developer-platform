import { rowsOf } from "./utils.live";

export type BackendListKind = "services" | "environments" | "reasons" | "runs" | "namespaces" | "plans";
export type ListRows = ReadonlyArray<Record<string, unknown>>;

export interface BackendListOption {
  readonly value: string;
  readonly label: string;
}

interface ListSource {
  readonly path: string;
  readonly valueKey: string;
  readonly labelKey: string;
  /** Query parameter that carries the tenant, for list endpoints that require it. */
  readonly tenantParam?: string;
}

// ASSUMED (not yet confirmed against the backend): reasons, namespaces (column "name" or plain strings), plans.replicas.
export const BACKEND_LISTS: Readonly<Record<BackendListKind, ListSource>> = {
  services: { path: "/api/v1/services", valueKey: "name", labelKey: "name" },
  environments: { path: "/v1/environments", valueKey: "type_ref", labelKey: "type_ref" },
  reasons: { path: "/api/v1/automated-rollback/rollbacks/reasons", valueKey: "code", labelKey: "label" },
  runs: { path: "/api/v1/deployments", valueKey: "id", labelKey: "id", tenantParam: "tenant_id" },
  namespaces: { path: "/api/v1/cluster/namespaces", valueKey: "name", labelKey: "name" },
  plans: { path: "/api/v1/deployment-strategies/plans", valueKey: "name", labelKey: "name" }
};

export const BACKEND_CREATE_PATHS = {
  services: "/api/v1/services",
  environments: "/v1/environments",
  namespaces: "/api/v1/cluster/namespaces",
  reasons: "/api/v1/automated-rollback/rollbacks/reasons"
} as const;

export function listUrl(kind: BackendListKind, baseUrl: string, tenant: string): string {
  const source = BACKEND_LISTS[kind];
  return `${baseUrl}${source.path}${source.tenantParam ? `?${source.tenantParam}=${encodeURIComponent(tenant)}` : ""}`;
}

/** Rows of a list response: array, {items}, or envelope data. */
export function listRows(body: unknown): ListRows {
  const data = body && typeof body === "object" && "data" in body ? (body as { data: unknown }).data : body;
  return rowsOf(data);
}

const textOf = (row: Record<string, unknown>, key: string): string => {
  const v = row[key] ?? (key === "name" ? row["value"] : undefined);
  return typeof v === "string" ? v.trim() : "";
};

export function toOptions(rows: ListRows, valueKey: string, labelKey = valueKey): BackendListOption[] {
  const seen = new Set<string>();
  const options: BackendListOption[] = [];
  for (const row of rows) {
    const value = textOf(row, valueKey);
    if (!value || seen.has(value)) continue;
    seen.add(value);
    options.push({ value, label: textOf(row, labelKey) || value });
  }
  return options;
}

export function parseListOptions(kind: BackendListKind, body: unknown): BackendListOption[] {
  const source = BACKEND_LISTS[kind];
  return toOptions(listRows(body), source.valueKey, source.labelKey);
}

// ---- Generic create form: which fields are API-backed, and how dependent values follow their parents ----

export interface FormFieldSource {
  readonly kind: BackendListKind;
  readonly valueKey: string;
  /** Only rows whose `rowKey` equals the current value of form field `parent` are offered. */
  readonly filter?: { readonly parent: string; readonly rowKey: string };
  /** Dialog target for "+ Create new ...", when a create endpoint exists. */
  readonly createPath?: string;
}

export const FORM_FIELD_SOURCES: Readonly<Record<string, Readonly<Record<string, FormFieldSource>>>> = {
  "/api/v1/deployments": {
    service_name: { kind: "services", valueKey: "name", createPath: BACKEND_CREATE_PATHS.services },
    environment: { kind: "environments", valueKey: "type_ref", createPath: BACKEND_CREATE_PATHS.environments },
    namespace: { kind: "namespaces", valueKey: "name", createPath: BACKEND_CREATE_PATHS.namespaces },
    image_repository: { kind: "runs", valueKey: "image_repository" },
    image_digest: { kind: "runs", valueKey: "image_digest", filter: { parent: "image_repository", rowKey: "image_repository" } },
    strategy: { kind: "plans", valueKey: "name" }
  }
};

export const FORM_LIST_KINDS = (path: string): BackendListKind[] => [...new Set(Object.values(FORM_FIELD_SOURCES[path] ?? {}).map((s) => s.kind).concat(derivedKinds(path)))];

/** Numeric fields filled from another list (read-only when derived from a plan, editable when from the last run). */
export interface DerivedNumber {
  readonly kind: BackendListKind;
  readonly parent: string;
  readonly parentKey: string;
  readonly rowKey: string;
  readonly readOnly: boolean;
}

export const FORM_DERIVED_NUMBERS: Readonly<Record<string, Readonly<Record<string, DerivedNumber>>>> = {
  "/api/v1/deployments": {
    replicas: { kind: "plans", parent: "strategy", parentKey: "name", rowKey: "replicas", readOnly: true },
    port: { kind: "runs", parent: "service_name", parentKey: "service_name", rowKey: "port", readOnly: false }
  }
};

function derivedKinds(path: string): BackendListKind[] {
  return Object.values(FORM_DERIVED_NUMBERS[path] ?? {}).map((d) => d.kind);
}

export function optionsForFormField(source: FormFieldSource, rows: ListRows, values: Record<string, unknown>): BackendListOption[] {
  const filtered = source.filter ? rows.filter((r) => textOf(r, source.filter!.rowKey) === String(values[source.filter!.parent] ?? "")) : rows;
  if (source.filter && !values[source.filter.parent]) return [];
  return toOptions(filtered, source.valueKey);
}

/** The number a derived field should hold for the chosen parent, or undefined when none is known. Latest run wins for runs. */
export function derivedNumberValue(spec: DerivedNumber, rows: ListRows, values: Record<string, unknown>): number | undefined {
  const parent = String(values[spec.parent] ?? "");
  if (!parent) return undefined;
  const matches = rows.filter((r) => textOf(r, spec.parentKey) === parent);
  const latest = spec.kind === "runs" ? [...matches].sort((a, b) => String(b["created_at"] ?? "").localeCompare(String(a["created_at"] ?? "")))[0] : matches[0];
  const n = latest?.[spec.rowKey];
  return typeof n === "number" && n > 0 ? n : undefined;
}
