import { TEXT } from "../constants/cluster-overview.constants";
import {
  CLUSTER_API_BASE, CLUSTER_PATHS, DRY_RUN_QUERY, IDEMPOTENCY_HEADER, STATUS_BAD_REQUEST, STATUS_NOT_FOUND,
  type AutoscalerWire, type ClaimCreateInput, type ClaimWire, type CreateResultWire, type EventWire, type FootprintQuery, type FootprintWire,
  type IngressWire, type ListWire, type NamespaceCreateInput, type NamespaceWire, type NetworkPoliciesWire, type NodeWire, type OverviewWire,
  type PodWire, type ProblemDetail, type ServiceWire, type StorageClassWire, type VolumeWire, type WorkloadKind, type WorkloadWire
} from "../models/cluster-overview.model";
import { problemText } from "../controller/cluster-overview.helpers";

export type ClusterResult<T> = { ok: true; data: T } | { ok: false; problem: string; status?: number };

export class ClusterOverviewHttpAdapter {
  constructor(private readonly baseUrl: string, private readonly token: string) {}

  private async call<T>(path: string, init?: RequestInit, extraHeaders?: Record<string, string>): Promise<ClusterResult<T>> {
    const res = await fetch(`${this.baseUrl}${CLUSTER_API_BASE}${path}`, {
      ...init, cache: "no-store",
      headers: { Authorization: `Bearer ${this.token}`, ...(init?.body ? { "Content-Type": "application/json" } : {}), ...extraHeaders }
    }).catch(() => null);
    const body = await res?.json().catch(() => null);
    if (res?.ok) return { ok: true, data: (body?.data ?? body) as T };
    return { ok: false, problem: problemText(body as ProblemDetail | null, TEXT.loadFailed), status: res?.status };
  }

  private list<T>(path: string, params: Record<string, string | null | undefined> = {}) {
    const query = new URLSearchParams(Object.entries(params).filter((e): e is [string, string] => Boolean(e[1])));
    const suffix = query.toString();
    return this.call<ListWire<T>>(suffix ? `${path}?${suffix}` : path);
  }

  overview() { return this.call<OverviewWire>(CLUSTER_PATHS.overview); }
  nodes() { return this.list<NodeWire>(CLUSTER_PATHS.nodes); }
  namespaces() { return this.list<NamespaceWire>(CLUSTER_PATHS.namespaces); }
  services(namespace?: string | null) { return this.list<ServiceWire>(CLUSTER_PATHS.services, { namespace }); }
  ingresses(namespace?: string | null) { return this.list<IngressWire>(CLUSTER_PATHS.ingresses, { namespace }); }
  networkPolicies(namespace?: string | null) {
    return this.call<NetworkPoliciesWire>(namespace ? `${CLUSTER_PATHS.networkPolicies}?namespace=${encodeURIComponent(namespace)}` : CLUSTER_PATHS.networkPolicies);
  }
  claims(namespace?: string | null) { return this.list<ClaimWire>(CLUSTER_PATHS.claims, { namespace }); }
  volumes() { return this.list<VolumeWire>(CLUSTER_PATHS.volumes); }
  storageClasses() { return this.list<StorageClassWire>(CLUSTER_PATHS.storageClasses); }
  /** One kind per call. */
  workloads(kind: WorkloadKind, namespace?: string | null) { return this.list<WorkloadWire>(CLUSTER_PATHS.workloads, { kind, namespace }); }
  pods(namespace?: string | null) { return this.list<PodWire>(CLUSTER_PATHS.pods, { namespace }); }
  autoscalers(namespace?: string | null) { return this.list<AutoscalerWire>(CLUSTER_PATHS.autoscalers, { namespace }); }
  events(namespace?: string | null) { return this.list<EventWire>(CLUSTER_PATHS.events, { namespace }); }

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
