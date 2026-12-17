import type { Result } from "../../../shared/client-kernel/index";
import type { NoticeLike } from "../../../shared/ui/problem-alert";
import type { GKEClusterRecordModel } from "../../self-service-provisioning/adapter/self-service-provisioning.adapter";
import type { ClusterResult } from "../adapter/cluster-overview.adapter";
import { MANAGE_TEXT, SECRET_VALUE_FIELDS } from "../constants/cluster-management.constants";
import type { EnvVarRef, ListPageWire, ServicePortSpec, StringMap } from "../models/cluster-management.model";
import type { CreateResultWire } from "../models/cluster-overview.model";

/** A failed call as the shared notice shape, so the problem alert's trace meta (code, status, trace, request and correlation id) renders. */
export function noticeOf(res: Extract<ClusterResult<unknown>, { ok: false }>): NoticeLike {
  return { ok: false, text: res.problem, status: res.status, code: res.code, traceId: res.traceId, requestId: res.requestId, correlationId: res.correlationId };
}

/** A successful call as a notice, carrying the ids of the response meta. */
export function doneNotice(res: Extract<ClusterResult<unknown>, { ok: true }>): NoticeLike {
  return { ok: true, text: MANAGE_TEXT.done, traceId: res.ids?.traceId, requestId: res.ids?.requestId, correlationId: res.ids?.correlationId };
}

const SEPARATOR = "=";
const PORT_PATTERN = /^(\d{1,5})(?::(\d{1,5}))?(?:\/([A-Za-z]+))?$/;
const PORT_MIN = 1;
const PORT_MAX = 65535;

/** "key=value" lines to a map; null when any non-empty line has no key or no separator. Empty input gives an empty map. */
export function parseKeyValueLines(text: string): StringMap | null {
  const out: StringMap = {};
  for (const line of text.split("\n").map((l) => l.trim()).filter(Boolean)) {
    const at = line.indexOf(SEPARATOR);
    if (at < 1) return null;
    out[line.slice(0, at).trim()] = line.slice(at + 1);
  }
  return out;
}

/** "80", "80:8080", "80:8080/UDP" lines to ServicePortSpec (port 1..65535, targetPort 0..65535); null when any line is malformed. */
export function parsePortLines(text: string): ServicePortSpec[] | null {
  const ports: ServicePortSpec[] = [];
  for (const line of text.split("\n").map((l) => l.trim()).filter(Boolean)) {
    const m = PORT_PATTERN.exec(line);
    const port = m ? Number(m[1]) : 0;
    const target = m?.[2] ? Number(m[2]) : undefined;
    if (!m || port < PORT_MIN || port > PORT_MAX || (target !== undefined && target > PORT_MAX)) return null;
    ports.push({ port, ...(target !== undefined ? { targetPort: target } : {}), ...(m[3] ? { protocol: m[3].toUpperCase() } : {}) });
  }
  return ports;
}

const REF_PATTERN = /^(configmap|secret):([^/]+)\/(.+)$/;
/**
 * Env lines to EnvVarRef: `NAME=value`, `NAME=configmap:name/key` or `NAME=secret:name/key`. Null when any line is malformed.
 * A secret reference carries only the secret's name and key, never a value.
 */
export function parseEnvLines(text: string): EnvVarRef[] | null {
  const out: EnvVarRef[] = [];
  for (const line of text.split("\n").map((l) => l.trim()).filter(Boolean)) {
    const at = line.indexOf(SEPARATOR);
    if (at < 1) return null;
    const name = line.slice(0, at).trim();
    const raw = line.slice(at + 1);
    const m = REF_PATTERN.exec(raw);
    out.push(m ? { name, ...(m[1] === "secret" ? { secretRef: m[2] } : { configMapRef: m[2] }), key: m[3] } : { name, value: raw });
  }
  return out;
}

/** Whitespace-separated words to a list (an exec command or container args); null when empty. */
export function parseWords(text: string): string[] | null {
  const words = text.trim().split(/\s+/).filter(Boolean);
  return words.length ? words : null;
}

/** Removes secret value fields at any depth; the secrets endpoints are metadata only, this is a second line of defence for every viewer. */
export function stripSecretValues<T>(value: T): T {
  if (Array.isArray(value)) return value.map(stripSecretValues) as T;
  if (value && typeof value === "object") {
    return Object.fromEntries(Object.entries(value).filter(([k]) => !(SECRET_VALUE_FIELDS as readonly string[]).includes(k)).map(([k, v]) => [k, stripSecretValues(v)])) as T;
  }
  return value;
}

/** Rows of a list page. */
export const itemsOf = <R>(data: ListPageWire<R> | null | undefined): R[] => data?.items ?? [];

/**
 * The dry run and the real create answer with the created object (or ClusterCreateResult); fill the shape the shared dialog shows.
 * `dryRun` and `created` come from the body when it has them (ClusterCreateResult), otherwise from which call it was.
 */
export function toCreateResult<D extends { kind?: string; namespace?: string; name: string; dryRun?: boolean; created?: boolean }>(res: ClusterResult<D>, kind: string, dryRun: boolean): ClusterResult<CreateResultWire> {
  if (!res.ok) return res;
  const d = res.data;
  return { ...res, data: { kind: d.kind ?? kind, namespace: d.namespace, name: d.name, dryRun: d.dryRun ?? dryRun, created: d.created ?? !dryRun } };
}

/** The self-service adapter answers with Result; the shared list hooks use ClusterResult. */
export function fromResult<T, U>(res: Result<T, Error>, map: (data: T) => U): ClusterResult<U> {
  return res.success ? { ok: true, data: map(res.data) } : { ok: false, problem: res.error.message };
}

/** A registered cluster record (GKEClusterRecord) as a row. */
export interface RegisteredClusterRow { name: string; status: string; location: string; projectId: string; releaseChannel: string; driftCount: number; compliant: boolean; version: number; updatedAt: string }
export function clusterRecordRow(r: GKEClusterRecordModel): RegisteredClusterRow {
  return { name: r.spec.clusterId, status: r.status, location: r.spec.location, projectId: r.spec.projectId, releaseChannel: r.spec.releaseChannel, driftCount: r.posture.driftCount, compliant: r.posture.compliant, version: r.version, updatedAt: r.updatedAt };
}
