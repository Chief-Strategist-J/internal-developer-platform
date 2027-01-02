import { TEXT } from "../constants/cluster-overview.constants";
import { callIds, failureOf, pageFromEnvelope, pageParams } from "../controller/cluster-overview.helpers";
import { DRY_RUN_QUERY, IDEMPOTENCY_HEADER } from "../models/cluster-overview.model";
import {
  ETAG_HEADER, IF_MATCH_HEADER, MANAGED_CLUSTERS_BASE,
  type ClaimWire, type ClusterCapabilitiesWire, type ClusterConnectResultWire, type ClusterHealthReportWire, type ClusterNetworkWire, type ClusterRefreshResultWire, type ClusterVersionInfoWire, type ClusterWire,
  type ConfigMapDetailWire, type ConfigMapWire, type ContainerWire, type CreateClusterClaimRequest, type CreateClusterNamespaceRequest, type CreateClusterWorkloadRequest, type CreateConfigMapRequest,
  type CreateResultWire, type CreateSecretRequest, type CreateServiceRequest, type DeleteResultWire, type DrainNodeRequest, type DrainNodeResultWire, type EndpointQuery, type EndpointsWire,
  type EventQuery, type EventWire, type ExecResultWire, type IngressWire, type LimitRangeWire, type ListPageWire, type NamespaceWire, type NamespacedRef, type NetworkPolicyReportWire,
  type NodeAggregateWire, type NodeDetailWire, type NodeMetricsWire, type NodeWire, type PodDetailWire, type PodExecRequest, type PodLogQuery, type PodLogsWire, type PodMetricsWire,
  type PodQuery, type PodRef, type PodWire, type QuotaWire, type RollbackWorkloadRequest, type ScaleWorkloadRequest, type ScopeQuery, type SecretMetaWire, type ServiceWire,
  type StorageClassWire, type UpdateClusterMetadataRequest, type UpdateClusterWorkloadRequest, type UpdateConfigMapRequest, type UpdateNamespaceRequest, type UpdateServiceRequest,
  type VolumeWire, type WorkloadDetailWire, type WorkloadRef, type WorkloadRevisionWire, type WorkloadStatusWire, type WorkloadWire
} from "../models/cluster-management.model";
import type { CapacityLimitListWire, CapacityLimitWire } from "../models/cluster-capacity.model";
import type { ClusterResult } from "./cluster-overview.adapter";

type Query = Record<string, string | number | boolean | null | undefined>;
interface Call { method?: string; query?: Query; body?: object; key?: string; ifMatch?: string; dryRun?: boolean }
type Page<R> = Promise<ClusterResult<ListPageWire<R>>>;
const enc = encodeURIComponent;
const wl = (r: WorkloadRef) => `/workloads/${enc(r.kind)}/${enc(r.namespace)}/${enc(r.name)}`;
const ns = (base: string, r: NamespacedRef) => `${base}/${enc(r.namespace)}/${enc(r.name)}`;
const podPath = (r: PodRef) => `/pods/${enc(r.namespace)}/${enc(r.podName)}`;
const nodePath = (n: string) => `/nodes/${enc(n)}`;

/**
 * One typed method per endpoint under /api/v1/clusters/{clusterId}. Success bodies are the contract's `{ success, statusCode, data, meta }` envelope: `data` is returned,
 * `meta.page` is merged into list pages, and the `meta` ids plus the ETag header ride on the result. Failures are RFC 9457 problems with code, status and the trace, request and correlation ids.
 */
export class ClusterManagementHttpAdapter {
  constructor(private readonly baseUrl: string, private readonly token: string, private readonly clusterId: string) {}

  private async call<T>(path: string, o: Call = {}): Promise<ClusterResult<T>> {
    const query = new URLSearchParams(Object.entries(o.query ?? {}).filter((e): e is [string, string | number | boolean] => e[1] !== null && e[1] !== undefined && e[1] !== "").map(([k, v]) => [k, String(v)]));
    if (o.dryRun) query.set(...(DRY_RUN_QUERY.split("=") as [string, string]));
    const qs = query.toString() ? `?${query}` : "";
    const res = await fetch(`${this.baseUrl}${MANAGED_CLUSTERS_BASE}/${enc(this.clusterId)}${path}${qs}`, {
      method: o.method ?? "GET", cache: "no-store", body: o.body ? JSON.stringify(o.body) : undefined,
      headers: {
        Authorization: `Bearer ${this.token}`, ...(o.body ? { "Content-Type": "application/json" } : {}),
        ...(o.key ? { [IDEMPOTENCY_HEADER]: o.key } : {}), ...(o.ifMatch ? { [IF_MATCH_HEADER]: o.ifMatch } : {})
      }
    }).catch(() => null);
    const body = await res?.json().catch(() => null);
    if (res?.ok) return { ok: true, data: (body?.data ?? body) as T, page: pageFromEnvelope(body), ids: callIds(body, res.headers), etag: res.headers.get(ETAG_HEADER) ?? undefined };
    return failureOf(res, body, TEXT.loadFailed);
  }

  private get = <T>(path: string, query?: Query) => this.call<T>(path, { query });
  private del = <T>(path: string) => this.call<T>(path, { method: "DELETE" });
  private post = <T>(path: string, key: string, body?: object, o: Omit<Call, "method" | "key" | "body"> = {}) => this.call<T>(path, { ...o, method: "POST", key, body });
  private patch = <T>(path: string, key: string, body: object, ifMatch?: string) => this.call<T>(path, { method: "PATCH", key, body, ifMatch });
  /** `limit` (1..200) and `cursor` are the contract's Limit and Cursor parameters; the cursor is sent back with unchanged filters. meta.page is merged into the page so Load more can follow it. */
  private async list<R>(path: string, query: Query = {}, cursor?: string): Page<R> {
    const res = await this.get<ListPageWire<R>>(path, { ...query, ...(cursor ? pageParams(cursor) : {}) });
    return res.ok ? { ...res, data: { ...res.data, ...res.page } } : res;
  }

  // Cluster
  detail() { return this.get<ClusterWire>(""); }
  /** If-Match is required: the ETag header of the last read of this cluster. */
  updateMetadata(body: UpdateClusterMetadataRequest, key: string, ifMatch: string) { return this.patch<ClusterWire>("", key, body, ifMatch); }
  unregister(ifMatch?: string) { return this.call<DeleteResultWire>("", { method: "DELETE", ifMatch }); }
  connect(key: string) { return this.post<ClusterConnectResultWire>("/connect", key); }
  health() { return this.get<ClusterHealthReportWire>("/health"); }
  version() { return this.get<ClusterVersionInfoWire>("/version"); }
  capabilities() { return this.get<ClusterCapabilitiesWire>("/capabilities"); }
  network() { return this.get<ClusterNetworkWire>("/network"); }
  events(q: EventQuery = {}, cursor?: string) { return this.list<EventWire>("/events", { namespace: q.namespace, type: q.type }, cursor); }
  refresh(key: string) { return this.post<ClusterRefreshResultWire>("/refresh", key); }

  // Capacity limits: If-Match is the quoted version of the current limit, "0" when there is none.
  capacityLimits() { return this.get<CapacityLimitListWire>("/capacity-limits"); }
  setCapacityLimit(node: string, cpuMillis: number | null, version: number, key: string) {
    return this.call<CapacityLimitWire>(`${nodePath(node)}/capacity-limit`, { method: "PUT", body: { cpuMillis }, key, ifMatch: `"${version}"` });
  }

  // Nodes: the contract answers with a node page or, alternatively, the aggregate
  nodes(cursor?: string) { return this.list<NodeWire>("/nodes", {}, cursor) as Promise<ClusterResult<ListPageWire<NodeWire> | NodeAggregateWire>>; }
  node(name: string) { return this.get<NodeDetailWire>(nodePath(name)); }
  nodePods(name: string, cursor?: string) { return this.list<PodWire>(`${nodePath(name)}/pods`, {}, cursor); }
  nodeMetrics(name: string) { return this.get<NodeMetricsWire>(`${nodePath(name)}/metrics`); }
  nodeEvents(name: string, cursor?: string) { return this.list<EventWire>(`${nodePath(name)}/events`, {}, cursor); }
  cordon(name: string, key: string) { return this.post<NodeWire>(`${nodePath(name)}/cordon`, key); }
  uncordon(name: string, key: string) { return this.post<NodeWire>(`${nodePath(name)}/uncordon`, key); }
  drain(name: string, body: DrainNodeRequest, key: string) { return this.post<DrainNodeResultWire>(`${nodePath(name)}/drain`, key, body); }

  // Namespaces
  namespaces(cursor?: string) { return this.list<NamespaceWire>("/namespaces", {}, cursor); }
  checkNamespace(body: CreateClusterNamespaceRequest, key: string) { return this.post<CreateResultWire>("/namespaces", key, body, { dryRun: true }); }
  createNamespace(body: CreateClusterNamespaceRequest, key: string) { return this.post<CreateResultWire>("/namespaces", key, body); }
  namespace(name: string) { return this.get<NamespaceWire>(`/namespaces/${enc(name)}`); }
  updateNamespace(name: string, body: UpdateNamespaceRequest, key: string, ifMatch?: string) { return this.patch<NamespaceWire>(`/namespaces/${enc(name)}`, key, body, ifMatch); }
  deleteNamespace(name: string) { return this.del<DeleteResultWire>(`/namespaces/${enc(name)}`); }
  namespaceQuotas(name: string, cursor?: string) { return this.list<QuotaWire>(`/namespaces/${enc(name)}/quotas`, {}, cursor); }
  namespaceLimits(name: string, cursor?: string) { return this.list<LimitRangeWire>(`/namespaces/${enc(name)}/limits`, {}, cursor); }
  namespaceEvents(name: string, cursor?: string) { return this.list<EventWire>(`/namespaces/${enc(name)}/events`, {}, cursor); }

  // Workloads
  workloads(q: ScopeQuery & { kind?: string | null } = {}, cursor?: string) { return this.list<WorkloadWire>("/workloads", { namespace: q.namespace, kind: q.kind }, cursor); }
  checkWorkload(body: CreateClusterWorkloadRequest, key: string) { return this.post<WorkloadDetailWire>("/workloads", key, body, { dryRun: true }); }
  createWorkload(body: CreateClusterWorkloadRequest, key: string) { return this.post<WorkloadDetailWire>("/workloads", key, body); }
  workload(r: WorkloadRef) { return this.get<WorkloadDetailWire>(wl(r)); }
  updateWorkload(r: WorkloadRef, body: UpdateClusterWorkloadRequest, key: string) { return this.patch<WorkloadDetailWire>(wl(r), key, body); }
  deleteWorkload(r: WorkloadRef) { return this.del<DeleteResultWire>(wl(r)); }
  scaleWorkload(r: WorkloadRef, body: ScaleWorkloadRequest, key: string) { return this.post<WorkloadStatusWire>(`${wl(r)}/scale`, key, body); }
  restartWorkload(r: WorkloadRef, key: string) { return this.post<WorkloadStatusWire>(`${wl(r)}/restart`, key); }
  workloadHistory(r: WorkloadRef, cursor?: string) { return this.list<WorkloadRevisionWire>(`${wl(r)}/history`, {}, cursor); }
  workloadStatus(r: WorkloadRef) { return this.get<WorkloadStatusWire>(`${wl(r)}/status`); }
  rollbackWorkload(r: WorkloadRef, body: RollbackWorkloadRequest, key: string) { return this.post<WorkloadStatusWire>(`${wl(r)}/rollback`, key, body); }

  // Pods
  pods(q: PodQuery = {}, cursor?: string) { return this.list<PodWire>("/pods", { namespace: q.namespace, node: q.node, phase: q.phase }, cursor); }
  pod(r: PodRef) { return this.get<PodDetailWire>(podPath(r)); }
  podContainers(r: PodRef, cursor?: string) { return this.list<ContainerWire>(`${podPath(r)}/containers`, {}, cursor); }
  podLogs(r: PodRef, q: PodLogQuery = {}) {
    return this.get<PodLogsWire>(`${podPath(r)}/logs`, { container: q.container, tailLines: q.tailLines, sinceSeconds: q.sinceSeconds, timestamps: q.timestamps, previous: q.previous });
  }
  podEvents(r: PodRef, cursor?: string) { return this.list<EventWire>(`${podPath(r)}/events`, {}, cursor); }
  podMetrics(r: PodRef) { return this.get<PodMetricsWire>(`${podPath(r)}/metrics`); }
  deletePod(r: PodRef, key: string) { return this.post<DeleteResultWire>(`${podPath(r)}/delete`, key); }
  /** Fails closed with 403 unless exec is switched on. */
  execPod(r: PodRef, body: PodExecRequest, key: string) { return this.post<ExecResultWire>(`${podPath(r)}/exec`, key, body); }

  // Services, ingresses, policies, endpoints
  services(q: ScopeQuery = {}, cursor?: string) { return this.list<ServiceWire>("/services", { namespace: q.namespace }, cursor); }
  checkService(body: CreateServiceRequest, key: string) { return this.post<ServiceWire>("/services", key, body, { dryRun: true }); }
  createService(body: CreateServiceRequest, key: string) { return this.post<ServiceWire>("/services", key, body); }
  service(r: NamespacedRef) { return this.get<ServiceWire>(ns("/services", r)); }
  updateService(r: NamespacedRef, body: UpdateServiceRequest, key: string) { return this.patch<ServiceWire>(ns("/services", r), key, body); }
  deleteService(r: NamespacedRef) { return this.del<DeleteResultWire>(ns("/services", r)); }
  ingresses(q: ScopeQuery = {}, cursor?: string) { return this.list<IngressWire>("/ingresses", { namespace: q.namespace }, cursor); }
  ingress(r: NamespacedRef) { return this.get<IngressWire>(ns("/ingresses", r)); }
  /** The report is not a page: policies plus per-namespace isolation. */
  networkPolicies(q: ScopeQuery = {}) { return this.get<NetworkPolicyReportWire>("/network-policies", { namespace: q.namespace }); }
  endpoints(q: EndpointQuery = {}, cursor?: string) { return this.list<EndpointsWire>("/endpoints", { namespace: q.namespace, service: q.service }, cursor); }

  // Storage
  storageClasses(cursor?: string) { return this.list<StorageClassWire>("/storage/classes", {}, cursor); }
  persistentVolumes(q: ScopeQuery = {}, cursor?: string) { return this.list<VolumeWire>("/storage/persistent-volumes", { namespace: q.namespace }, cursor); }
  claims(q: ScopeQuery = {}, cursor?: string) { return this.list<ClaimWire>("/storage/persistent-volume-claims", { namespace: q.namespace }, cursor); }
  checkClaim(body: CreateClusterClaimRequest, key: string) { return this.post<CreateResultWire>("/storage/persistent-volume-claims", key, body, { dryRun: true }); }
  createClaim(body: CreateClusterClaimRequest, key: string) { return this.post<CreateResultWire>("/storage/persistent-volume-claims", key, body); }
  claim(r: NamespacedRef) { return this.get<ClaimWire>(ns("/storage/persistent-volume-claims", r)); }
  deleteClaim(r: NamespacedRef) { return this.del<DeleteResultWire>(ns("/storage/persistent-volume-claims", r)); }

  // Config maps
  configMaps(q: ScopeQuery = {}, cursor?: string) { return this.list<ConfigMapWire>("/config-maps", { namespace: q.namespace }, cursor); }
  checkConfigMap(body: CreateConfigMapRequest, key: string) { return this.post<ConfigMapDetailWire>("/config-maps", key, body, { dryRun: true }); }
  createConfigMap(body: CreateConfigMapRequest, key: string) { return this.post<ConfigMapDetailWire>("/config-maps", key, body); }
  configMap(r: NamespacedRef) { return this.get<ConfigMapDetailWire>(ns("/config-maps", r)); }
  updateConfigMap(r: NamespacedRef, body: UpdateConfigMapRequest, key: string) { return this.patch<ConfigMapDetailWire>(ns("/config-maps", r), key, body); }
  deleteConfigMap(r: NamespacedRef) { return this.del<DeleteResultWire>(ns("/config-maps", r)); }

  // Secrets: metadata only
  secrets(q: ScopeQuery = {}, cursor?: string) { return this.list<SecretMetaWire>("/secrets", { namespace: q.namespace }, cursor); }
  checkSecret(body: CreateSecretRequest, key: string) { return this.post<SecretMetaWire>("/secrets", key, body, { dryRun: true }); }
  saveSecret(body: CreateSecretRequest, key: string) { return this.post<SecretMetaWire>("/secrets", key, body); }
  secretMetadata(r: NamespacedRef) { return this.get<SecretMetaWire>(ns("/secrets", r)); }
}
