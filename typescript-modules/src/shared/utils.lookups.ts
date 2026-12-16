// Where the choices for a form field come from, so people search and pick instead of typing.
import { FEATURE_SOURCES } from "../app/sources";
import { Field } from "./utils.actions";
import type { MasterKey } from "./master-data";

export type Rows = ReadonlyArray<Record<string, unknown>>;

const plain = (name: string) => name.replace(/[_-]/g, "").toLowerCase();
const SERVICES = "/api/v1/services";
const ENVIRONMENTS = "/v1/environments";

// field -> [list to read, columns that hold the value]
const FROM_LIST: Readonly<Record<string, readonly [string, readonly string[]]>> = {
  serviceid: [SERVICES, ["id"]], workloadid: [SERVICES, ["id"]],
  servicename: [SERVICES, ["name"]], appname: [SERVICES, ["name"]], appref: [SERVICES, ["name"]], workloadname: [SERVICES, ["name"]],
  typeref: ["/v1/env-types", ["id", "name"]], classref: ["/v1/env-classes", ["id", "name"]],
  sourceenv: [ENVIRONMENTS, ["env_uid", "uid", "id"]], targetenv: [ENVIRONMENTS, ["env_uid", "uid", "id"]],
  environment: [ENVIRONMENTS, ["type_ref"]], targetenvironment: [ENVIRONMENTS, ["type_ref"]],
  planid: ["/api/v1/dr/plans", ["planId", "id"]]
};

const FROM_MASTER: Readonly<Record<string, MasterKey>> = {
  region: "regions", regions: "regions", location: "regions", primaryregion: "regions", drregion: "regions", allowedregions: "regions", dataresidencyregions: "regions",
  approverrole: "approverRoles", approverroles: "approverRoles", requesterroles: "approverRoles"
};

// Asking for a list that has no read API only produces errors in the browser.
const READABLE = new Set<string>([...Object.values(FEATURE_SOURCES).flat().map((s) => s.path), ...Object.values(FROM_LIST).map(([list]) => list)]);

export const masterKeyFor = (field: string): MasterKey | undefined => FROM_MASTER[plain(field)];

/** The collection an {id} in the path belongs to, e.g. /v1/flows for /v1/flows/{id}:approve. */
const collection = (path: string) => path.split("/{")[0]!;

export function listPaths(path: string, fields: readonly Field[]): string[] {
  const wanted = fields.flatMap((f) => [FROM_LIST[plain(f.name)]?.[0], f.inPath ? collection(path) : undefined]);
  const extra = path === ENVIRONMENTS || fields.some((f) => plain(f.name) === "typeref") ? ["/v1/env-classes"] : [];
  return [...new Set([path, ...wanted, ...extra])].filter((p): p is string => typeof p === "string" && READABLE.has(p));
}

function column(rows: Rows, names: readonly string[]): unknown[] {
  return rows.map((row) => {
    for (const name of names) {
      const key = Object.keys(row).find((k) => plain(k) === plain(name));
      if (key) return row[key];
    }
    return undefined;
  });
}

export function choices(field: Field, path: string, lists: Readonly<Record<string, Rows>>, extra: readonly string[]): string[] {
  const from = FROM_LIST[plain(field.name)];
  const found = [
    ...(from ? column(lists[from[0]] ?? [], from[1]) : []),
    ...(field.inPath ? column(lists[collection(path)] ?? [], [field.name, "id", "uid", "env_uid", "publicId", "runId", "planId"]) : []),
    ...column(lists[path] ?? [], [field.name]),
    ...extra
  ].flat();
  return [...new Set(found.filter((v): v is string => typeof v === "string" && v.trim() !== ""))];
}

export const slug = (text: string) => text.toLowerCase().split(/[^a-z0-9]+/).filter(Boolean).join("-");
