import { BACKEND_LISTS, listRows } from "./backend-lists";
import type { ClusterSnapshot } from "./cluster-inventory";

export type RefKind = "namespace" | "application" | "serviceId" | "imageRepository" | "imageDigest" | "cluster" | "environment" | "tenant" | "repository" | "appId" | "deploymentId" | "rolloutId" | "incidentId" | "runId" | "gatewayId";
export interface RefSources { tenant: string; snapshot: ClusterSnapshot | null; services: { id: string; name: string }[]; repositories: string[] }

const BY_LABEL: readonly [RegExp, RefKind][] = [
  [/^application id/i, "appId"],
  [/^application (name|reference)/i, "application"],
  [/^deployment id/i, "deploymentId"],
  [/^rollout id/i, "rolloutId"],
  [/^incident id/i, "incidentId"],
  [/^run id$/i, "runId"],
  [/^gateway id/i, "gatewayId"],
  [/^namespace/i, "namespace"],
  [/^(workload name|service name|service)\b(?! (id|level|account|ref|catalog|entries))/i, "application"],
  [/^service id/i, "serviceId"],
  [/^(image repository|target image)/i, "imageRepository"],
  [/digest/i, "imageDigest"],
  [/^(cluster id|primary cluster|dr cluster)/i, "cluster"],
  [/^(environment|target env|source env)/i, "environment"],
  [/^tenant/i, "tenant"]
];

export const kindFor = (label: string): RefKind | null => BY_LABEL.find(([pattern]) => pattern.test(label))?.[1] ?? null;

export function optionsFor(kind: RefKind | null, s: RefSources): string[] {
  const images = s.snapshot?.apps.map((a) => a.image) ?? [];
  const found: Record<RefKind, string[]> = {
    namespace: s.snapshot?.namespaces ?? [],
    application: [...(s.snapshot?.apps.map((a) => a.name) ?? []), ...s.services.map((v) => v.name)],
    serviceId: s.services.map((v) => v.id),
    imageRepository: images.map((i) => i.split("@")[0]!.replace(/:[^:/]+$/, "")),
    imageDigest: images.filter((i) => i.includes("@")).map((i) => i.split("@")[1]!),
    cluster: s.snapshot ? [s.snapshot.cluster] : [],
    environment: s.snapshot?.namespaces ?? [],
    tenant: s.tenant ? [s.tenant] : [],
    repository: s.repositories,
    appId: [], deploymentId: [], rolloutId: [], incidentId: [], runId: [], gatewayId: []
  };
  return kind ? [...new Set(found[kind].filter(Boolean))].sort() : [];
}

export interface RefRow { value: string; label: string }

/** List endpoint that supplies the choices of a kind; loaded only when such a field is on screen. */
export function listPathFor(kind: RefKind, s: RefSources): string | null {
  const paths: Partial<Record<RefKind, string>> = {
    cluster: "/api/v1/clusters",
    environment: BACKEND_LISTS.environments.path,
    appId: "/api/v1/apps",
    deploymentId: `${BACKEND_LISTS.runs.path}?tenant_id=${encodeURIComponent(s.tenant)}`,
    rolloutId: "/api/v1/deployment-strategies/rollouts",
    incidentId: "/api/v1/incidents",
    runId: "/api/v1/cost-allocation/runs",
    gatewayId: s.snapshot ? `/api/v1/clusters/${encodeURIComponent(s.snapshot.cluster)}/mesh/gateways` : undefined
  };
  return paths[kind] ?? null;
}

/** Create endpoint behind the "Create new" button of a kind. */
export const CREATE_PATHS: Partial<Record<RefKind, string>> = {
  cluster: "/api/v1/clusters",
  application: BACKEND_LISTS.services.path,
  serviceId: BACKEND_LISTS.services.path
};

const ID_KEYS = ["publicId", "id", "clusterId", "deploymentId", "runId", "env_uid", "type_ref", "name"];

export function rowsToRefs(kind: RefKind, body: unknown): RefRow[] {
  const keys = kind === "environment" ? ["name", "type_ref"] : ID_KEYS;
  return listRows(body).flatMap((row) => {
    const text = (names: string[]) => names.map((n) => row[n]).find((v): v is string => typeof v === "string" && v !== "");
    const value = text(keys);
    return value ? [{ value, label: text(["name", "displayName", "title"]) ?? value }] : [];
  });
}
