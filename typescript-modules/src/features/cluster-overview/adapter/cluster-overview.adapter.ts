import { TEXT } from "../constants/cluster-overview.constants";
import { ETAG_HEADER } from "../models/cluster-management.model";
import {
  CLUSTER_API_BASE, CLUSTER_PATHS, DRY_RUN_QUERY, IDEMPOTENCY_HEADER, STATUS_BAD_REQUEST, STATUS_NOT_FOUND,
  type AutoscalerWire, type ClaimCreateInput, type ClaimWire, type CreateResultWire, type EventWire, type FootprintQuery, type FootprintWire,
  type IngressWire, type ListWire, type NamespaceCreateInput, type NamespaceWire, type NetworkPoliciesWire, type NodeWire, type OverviewWire,
  type PageMetaWire, type PodWire, type ServiceWire, type StorageClassWire, type VolumeWire, type WorkloadKind, type WorkloadWire
} from "../models/cluster-overview.model";
import { callIds, failureOf, pageFromEnvelope, pageParams } from "../controller/cluster-overview.helpers";

/** Ids of one call (response meta and X-Trace-Id, X-Request-Id, X-Correlation-Id headers) and the ETag of a read. */
export interface CallIds { traceId?: string; requestId?: string; correlationId?: string }
export type ClusterResult<T> = { ok: true; data: T; page?: PageMetaWire; ids?: CallIds; etag?: string } | ({ ok: false; problem: string; status?: number; code?: string } & CallIds);

export class ClusterOverviewHttpAdapter {
  constructor(private readonly baseUrl: string, private readonly token: string) {}

  private async call<T>(path: string, init?: RequestInit, extraHeaders?: Record<string, string>): Promise<ClusterResult<T>> {
    const res = await fetch(`${this.baseUrl}${CLUSTER_API_BASE}${path}`, {
      ...init, cache: "no-store",
      headers: { Authorization: `Bearer ${this.token}`, ...(init?.body ? { "Content-Type": "application/json" } : {}), ...extraHeaders }
    }).catch(() => null);
    const body = await res?.json().catch(() => null);
    if (res?.ok) return { ok: true, data: (body?.data ?? body) as T, page: pageFromEnvelope(body), ids: callIds(body, res.headers), etag: res.headers.get(ETAG_HEADER) ?? undefined };
    return failureOf(res, body, TEXT.loadFailed);
  }

  /** Asks for the API page cap and, with `cursor`, the page after it; `hasMore` and `nextCursor` come from meta.page. */
  private async list<T>(path: string, params: Record<string, string | null | undefined> = {}, cursor?: string): Promise<ClusterResult<ListWire<T>>> {
    const query = new URLSearchParams(Object.entries({ ...params, ...pageParams(cursor) }).filter((e): e is [string, string] => Boolean(e[1])));
    const res = await this.call<ListWire<T>>(`${path}?${query}`);
    return res.ok ? { ...res, data: { ...res.data, ...res.page } } : res;
  }

  overview() { return this.call<OverviewWire>(CLUSTER_PATHS.overview); }
  nodes(cursor?: string) { return this.list<NodeWire>(CLUSTER_PATHS.nodes, {}, cursor); }
  namespaces(cursor?: string) { return this.list<NamespaceWire>(CLUSTER_PATHS.namespaces, {}, cursor); }
  services(namespace?: string | null, cursor?: string) { return this.list<ServiceWire>(CLUSTER_PATHS.services, { namespace }, cursor); }
  ingresses(namespace?: string | null, cursor?: string) { return this.list<IngressWire>(CLUSTER_PATHS.ingresses, { namespace }, cursor); }
  networkPolicies(namespace?: string | null) {
    return this.call<NetworkPoliciesWire>(namespace ? `${CLUSTER_PATHS.networkPolicies}?namespace=${encodeURIComponent(namespace)}` : CLUSTER_PATHS.networkPolicies);
  }
  claims(namespace?: string | null, cursor?: string) { return this.list<ClaimWire>(CLUSTER_PATHS.claims, { namespace }, cursor); }
  volumes(cursor?: string) { return this.list<VolumeWire>(CLUSTER_PATHS.volumes, {}, cursor); }
  storageClasses(cursor?: string) { return this.list<StorageClassWire>(CLUSTER_PATHS.storageClasses, {}, cursor); }
  /** One kind per call. */
  workloads(kind: WorkloadKind, namespace?: string | null, cursor?: string) { return this.list<WorkloadWire>(CLUSTER_PATHS.workloads, { kind, namespace }, cursor); }
  pods(namespace?: string | null, cursor?: string) { return this.list<PodWire>(CLUSTER_PATHS.pods, { namespace }, cursor); }
  autoscalers(namespace?: string | null, cursor?: string) { return this.list<AutoscalerWire>(CLUSTER_PATHS.autoscalers, { namespace }, cursor); }
  events(namespace?: string | null, cursor?: string) { return this.list<EventWire>(CLUSTER_PATHS.events, { namespace }, cursor); }

  async footprint(query: FootprintQuery): Promise<ClusterResult<FootprintWire>> {
    const params = new URLSearchParams();
    if (query.runId?.trim()) params.set("runId", query.runId.trim());
    else { params.set("service", (query.service ?? "").trim()); params.set("namespace", (query.namespace ?? "").trim()); }
    const res = await this.call<FootprintWire>(`${CLUSTER_PATHS.footprint}?${params}`);
    if (res.ok) return res;
    if (res.status === STATUS_NOT_FOUND) return { ...res, problem: TEXT.footprintNotFound };
    if (res.status === STATUS_BAD_REQUEST) return { ...res, problem: TEXT.footprintNeedInput };
    return res;
  }

  checkNamespace(input: NamespaceCreateInput, key: string) { return this.post<CreateResultWire>(CLUSTER_PATHS.namespaces, input, key, true); }
  createNamespace(input: NamespaceCreateInput, key: string) { return this.post<CreateResultWire>(CLUSTER_PATHS.namespaces, input, key, false); }
  checkClaim(input: ClaimCreateInput, key: string) { return this.post<CreateResultWire>(CLUSTER_PATHS.claims, input, key, true); }
  createClaim(input: ClaimCreateInput, key: string) { return this.post<CreateResultWire>(CLUSTER_PATHS.claims, input, key, false); }

  private post<T>(path: string, input: object, key: string, dryRun: boolean) {
    return this.call<T>(`${path}${dryRun ? `?${DRY_RUN_QUERY}` : ""}`, { method: "POST", body: JSON.stringify(input) }, { [IDEMPOTENCY_HEADER]: key });
  }
}
