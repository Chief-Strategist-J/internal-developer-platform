import { DOCKER_TEXT } from "../constants/docker-host.constants";
import { callIds, failureOf, pageFromEnvelope, pageParams } from "../controller/cluster-overview.helpers";
import { ETAG_HEADER, IF_MATCH_HEADER } from "../models/cluster-management.model";
import { IDEMPOTENCY_HEADER } from "../models/cluster-overview.model";
import {
  DOCKER_HOSTS_BASE, DOCKER_SETTINGS_BASE, MERGE_PATCH_CONTENT_TYPE,
  type AsyncOperationWire, type ConnectDockerHostRequest, type ConnectNetworkRequest, type ContainerChangesWire, type ContainerInspectWire, type ContainerQuery, type ContainerStatsWire, type ContainerTopWire,
  type CreateContainerRequest, type CreateNetworkRequest, type CreateVolumeRequest, type DisconnectNetworkRequest, type DockerContainerWire, type DockerDiskUsageWire, type DockerEventWire, type DockerHostInfoWire,
  type DockerHostStatsWire, type DockerHostVersionWire, type DockerHostWire, type DockerImageDetailWire, type DockerPingWire, type DockerSettingsWire, type DockerNetworkWire, type DockerVolumeWire, type EventsQuery, type HostImageWire, type HostQuery,
  type KillContainerRequest, type ListPageWire, type LogLineWire, type LogQuery, type PullImageRequest, type RegisterDockerHostRequest, type RenameContainerRequest,
  type StopContainerRequest, type UpdateDockerHostRequest, type UpdateDockerSettingsRequest, type VolumeDeleteQuery
} from "../models/docker-host.model";
import type { ClusterResult } from "./cluster-overview.adapter";

type Query = Record<string, string | number | boolean | null | undefined>;
interface Call { method?: string; query?: Query; body?: object; key?: string; ifMatch?: string; contentType?: string; base?: string }
type Page<R> = Promise<ClusterResult<ListPageWire<R>>>;
const enc = encodeURIComponent;
const JSON_CONTENT_TYPE = "application/json";

/**
 * One typed method per operation under /api/v1/docker/hosts plus the tenant settings under /api/v1/docker/settings. Success bodies are the contract's `{ success, statusCode, data, meta }` envelope: `data` is returned (null for 204),
 * `meta.page` is merged into list pages, and the `meta` ids plus the ETag header ride on the result. Failures are RFC 9457 problems with code, status and the trace, request and correlation ids.
 * Every mutation sends Idempotency-Key; host update and delete also send the required If-Match.
 */
export class DockerHostHttpAdapter {
  constructor(private readonly baseUrl: string, private readonly token: string) {}

  private async call<T>(path: string, o: Call = {}): Promise<ClusterResult<T>> {
    const query = new URLSearchParams(Object.entries(o.query ?? {}).filter((e): e is [string, string | number | boolean] => e[1] !== null && e[1] !== undefined && e[1] !== "").map(([k, v]) => [k, String(v)]));
    const qs = query.toString() ? `?${query}` : "";
    const res = await fetch(`${this.baseUrl}${o.base ?? DOCKER_HOSTS_BASE}${path}${qs}`, {
      method: o.method ?? "GET", cache: "no-store", body: o.body ? JSON.stringify(o.body) : undefined,
      headers: {
        Authorization: `Bearer ${this.token}`, ...(o.body ? { "Content-Type": o.contentType ?? JSON_CONTENT_TYPE } : {}),
        ...(o.key ? { [IDEMPOTENCY_HEADER]: o.key } : {}), ...(o.ifMatch ? { [IF_MATCH_HEADER]: o.ifMatch } : {})
      }
    }).catch(() => null);
    const body = await res?.json().catch(() => null);
    if (res?.ok) return { ok: true, data: (body?.data ?? body) as T, page: pageFromEnvelope(body), ids: callIds(body, res.headers), etag: res.headers.get(ETAG_HEADER) ?? undefined };
    return failureOf(res, body, DOCKER_TEXT.requestFailed);
  }

  private get = <T>(path: string, query?: Query) => this.call<T>(path, { query });
  private post = <T>(path: string, key: string, body?: object) => this.call<T>(path, { method: "POST", key, body });
  private remove = (path: string, key: string, query?: Query, ifMatch?: string) => this.call<null>(path, { method: "DELETE", key, query, ifMatch });
  /** `limit` (1..200) and `cursor` are the contract's Limit and Cursor parameters; meta.page is merged into the page so Load more can follow it. */
  private async list<R>(path: string, query: Query = {}, cursor?: string): Page<R> {
    const res = await this.get<ListPageWire<R>>(path, { ...query, ...pageParams(cursor) });
    return res.ok ? { ...res, data: { ...res.data, ...res.page } } : res;
  }
  private static host = (id: string) => `/${enc(id)}`;
  private static container = (host: string, id: string) => `/${enc(host)}/containers/${enc(id)}`;
  private static network = (host: string, id: string) => `/${enc(host)}/networks/${enc(id)}`;
  private static volume = (host: string, id: string) => `/${enc(host)}/volumes/${enc(id)}`;
  private static image = (host: string, id: string) => `/${enc(host)}/images/${enc(id)}`;

  // Settings: per-tenant overrides over the server defaults; ifMatch is omitted only while the tenant has no override row (version 0).
  settings() { return this.call<DockerSettingsWire>("", { base: DOCKER_SETTINGS_BASE }); }
  putSettings(body: UpdateDockerSettingsRequest, key: string, ifMatch?: string) { return this.call<DockerSettingsWire>("", { base: DOCKER_SETTINGS_BASE, method: "PUT", key, body, ifMatch }); }
  resetSettings(key: string, ifMatch?: string) { return this.call<null>("", { base: DOCKER_SETTINGS_BASE, method: "DELETE", key, ifMatch }); }

  // Hosts
  hosts(q: HostQuery = {}, cursor?: string) { return this.list<DockerHostWire>("", { status: q.status, label: q.label }, cursor); }
  registerHost(body: RegisterDockerHostRequest, key: string) { return this.post<DockerHostWire>("", key, body); }
  /** The ETag header of the result is the If-Match that update and delete require. */
  host(id: string) { return this.get<DockerHostWire>(DockerHostHttpAdapter.host(id)); }
  updateHost(id: string, body: UpdateDockerHostRequest, key: string, ifMatch: string) {
    return this.call<DockerHostWire>(DockerHostHttpAdapter.host(id), { method: "PATCH", key, body, ifMatch, contentType: MERGE_PATCH_CONTENT_TYPE });
  }
  deleteHost(id: string, key: string, ifMatch: string) { return this.remove(DockerHostHttpAdapter.host(id), key, undefined, ifMatch); }
  connectHost(id: string, key: string, body?: ConnectDockerHostRequest) { return this.post<DockerHostWire>(`${DockerHostHttpAdapter.host(id)}/connect`, key, body); }
  hostInfo(id: string) { return this.get<DockerHostInfoWire>(`${DockerHostHttpAdapter.host(id)}/info`); }
  hostVersion(id: string) { return this.get<DockerHostVersionWire>(`${DockerHostHttpAdapter.host(id)}/version`); }
  hostStats(id: string) { return this.get<DockerHostStatsWire>(`${DockerHostHttpAdapter.host(id)}/stats`); }
  pingHost(id: string) { return this.get<DockerPingWire>(`${DockerHostHttpAdapter.host(id)}/ping`); }
  hostDiskUsage(id: string) { return this.get<DockerDiskUsageWire>(`${DockerHostHttpAdapter.host(id)}/system/df`); }
  hostEvents(id: string, q: EventsQuery = {}, cursor?: string) { return this.list<DockerEventWire>(`${DockerHostHttpAdapter.host(id)}/events`, { since: q.since, until: q.until, type: q.type }, cursor); }

  // Containers
  containers(host: string, q: ContainerQuery = {}, cursor?: string) { return this.list<DockerContainerWire>(`/${enc(host)}/containers`, { state: q.state, appId: q.appId }, cursor); }
  createContainer(host: string, body: CreateContainerRequest, key: string) { return this.post<DockerContainerWire>(`/${enc(host)}/containers`, key, body); }
  container(host: string, id: string) { return this.get<DockerContainerWire>(DockerHostHttpAdapter.container(host, id)); }
  deleteContainer(host: string, id: string, key: string, force = false) { return this.remove(DockerHostHttpAdapter.container(host, id), key, { force: force || undefined }); }
  startContainer(host: string, id: string, key: string) { return this.post<DockerContainerWire>(`${DockerHostHttpAdapter.container(host, id)}/start`, key); }
  stopContainer(host: string, id: string, body: StopContainerRequest, key: string) { return this.post<DockerContainerWire>(`${DockerHostHttpAdapter.container(host, id)}/stop`, key, body); }
  restartContainer(host: string, id: string, body: StopContainerRequest, key: string) { return this.post<DockerContainerWire>(`${DockerHostHttpAdapter.container(host, id)}/restart`, key, body); }
  killContainer(host: string, id: string, body: KillContainerRequest, key: string) { return this.post<DockerContainerWire>(`${DockerHostHttpAdapter.container(host, id)}/kill`, key, body); }
  renameContainer(host: string, id: string, body: RenameContainerRequest, key: string) { return this.post<DockerContainerWire>(`${DockerHostHttpAdapter.container(host, id)}/rename`, key, body); }
  /** `follow` is not sent: the API does not stream yet, so logs are always one page. */
  containerLogs(host: string, id: string, q: LogQuery = {}, cursor?: string) { return this.list<LogLineWire>(`${DockerHostHttpAdapter.container(host, id)}/logs`, { since: q.since, tail: q.tail, stream: q.stream }, cursor); }
  containerStats(host: string, id: string) { return this.get<ContainerStatsWire>(`${DockerHostHttpAdapter.container(host, id)}/stats`); }
  containerTop(host: string, id: string) { return this.get<ContainerTopWire>(`${DockerHostHttpAdapter.container(host, id)}/top`); }
  containerChanges(host: string, id: string) { return this.get<ContainerChangesWire>(`${DockerHostHttpAdapter.container(host, id)}/changes`); }
  inspectContainer(host: string, id: string) { return this.get<ContainerInspectWire>(`${DockerHostHttpAdapter.container(host, id)}/inspect`); }

  // Networks
  networks(host: string, cursor?: string) { return this.list<DockerNetworkWire>(`/${enc(host)}/networks`, {}, cursor); }
  createNetwork(host: string, body: CreateNetworkRequest, key: string) { return this.post<DockerNetworkWire>(`/${enc(host)}/networks`, key, body); }
  network(host: string, id: string) { return this.get<DockerNetworkWire>(DockerHostHttpAdapter.network(host, id)); }
  deleteNetwork(host: string, id: string, key: string) { return this.remove(DockerHostHttpAdapter.network(host, id), key); }
  connectNetwork(host: string, id: string, body: ConnectNetworkRequest, key: string) { return this.post<DockerNetworkWire>(`${DockerHostHttpAdapter.network(host, id)}/connect`, key, body); }
  disconnectNetwork(host: string, id: string, body: DisconnectNetworkRequest, key: string) { return this.post<DockerNetworkWire>(`${DockerHostHttpAdapter.network(host, id)}/disconnect`, key, body); }

  // Volumes
  volumes(host: string, cursor?: string) { return this.list<DockerVolumeWire>(`/${enc(host)}/volumes`, {}, cursor); }
  createVolume(host: string, body: CreateVolumeRequest, key: string) { return this.post<DockerVolumeWire>(`/${enc(host)}/volumes`, key, body); }
  volume(host: string, id: string) { return this.get<DockerVolumeWire>(DockerHostHttpAdapter.volume(host, id)); }
  /** Answers 422 VOLUME_DELETION_NOT_APPROVED until `volumeDeletionApprovalId` names an approved request. */
  deleteVolume(host: string, id: string, key: string, q: VolumeDeleteQuery = {}) { return this.remove(DockerHostHttpAdapter.volume(host, id), key, { confirmName: q.confirmName, volumeDeletionApprovalId: q.volumeDeletionApprovalId }); }

  // Images
  images(host: string, cursor?: string) { return this.list<HostImageWire>(`/${enc(host)}/images`, {}, cursor); }
  image(host: string, id: string) { return this.get<DockerImageDetailWire>(DockerHostHttpAdapter.image(host, id)); }
  /** Synchronous: the 202 answer carries the finished AsyncOperation. */
  pullImage(host: string, body: PullImageRequest, key: string) { return this.post<AsyncOperationWire>(`/${enc(host)}/images/pull`, key, body); }
  deleteImage(host: string, id: string, key: string, force = false) { return this.remove(DockerHostHttpAdapter.image(host, id), key, { force: force || undefined }); }
}
