/**
 * Wire shapes of the Docker host API (`/api/v1/docker/hosts/...`), field for field from
 * openapi/kubernetes-workload-provisioning/v1/openapi.yaml and json-schema/kubernetes-workload-provisioning/v1/docker-runtime.schema.json
 * (with common/v1/common.schema.json). A field with `?` is optional in the contract; every other field is required.
 */
export const DOCKER_HOSTS_BASE = "/api/v1/docker/hosts";
/** GET, PUT and DELETE of the per-tenant Docker settings (openapi DockerSettings schemas). */
export const DOCKER_SETTINGS_BASE = "/api/v1/docker/settings";
/** Merge patch media type of PATCH /api/v1/docker/hosts/{hostId}. */
export const MERGE_PATCH_CONTENT_TYPE = "application/merge-patch+json";
/** The API answers 503 until the Docker server config is complete, and 409 when the host is not CONNECTED. */
export const DOCKER_STATUS_NOT_CONFIGURED = 503;
export const DOCKER_STATUS_NOT_CONNECTED = 409;
/** Problem code of DELETE volume without an approved deletion request. */
export const VOLUME_DELETION_NOT_APPROVED = "VOLUME_DELETION_NOT_APPROVED";

export type StringMap = Record<string, string>;

// ---- Shared contract values
export const DOCKER_HOST_STATUSES = ["REGISTERED", "CONNECTED", "UNREACHABLE", "DISABLED"] as const;
export type DockerHostStatus = (typeof DOCKER_HOST_STATUSES)[number];
/** The schema also lists SSH and AGENT; the API rejects them with 422 on create, so the form offers only these two. */
export const DOCKER_ENDPOINT_TYPES = ["UNIX_SOCKET", "TCP_TLS"] as const;
export type DockerEndpointType = (typeof DOCKER_ENDPOINT_TYPES)[number] | "SSH" | "AGENT";
export const NETWORK_DRIVERS = ["bridge", "overlay", "macvlan", "ipvlan"] as const;
export type NetworkDriver = (typeof NETWORK_DRIVERS)[number];
export const KILL_SIGNALS = ["SIGKILL", "SIGTERM", "SIGINT", "SIGHUP", "SIGUSR1", "SIGUSR2"] as const;
export type KillSignal = (typeof KILL_SIGNALS)[number];
export const RESTART_POLICIES = ["NO", "ALWAYS", "ON_FAILURE", "UNLESS_STOPPED"] as const;
export type RestartPolicy = (typeof RESTART_POLICIES)[number];
export const LOG_STREAMS = ["STDOUT", "STDERR"] as const;
export type LogStream = (typeof LOG_STREAMS)[number];
export const PORT_PROTOCOLS = ["TCP", "UDP"] as const;
export type PortProtocol = (typeof PORT_PROTOCOLS)[number];
export const MOUNT_TYPES = ["VOLUME", "TMPFS"] as const;
export type MountType = (typeof MOUNT_TYPES)[number];
export const CONTAINER_STATES = ["CREATED", "RUNNING", "PAUSED", "RESTARTING", "EXITED", "DEAD", "REMOVING"] as const;
export type ContainerState = (typeof CONTAINER_STATES)[number];
export type AsyncOperationStatus = "ACCEPTED" | "RUNNING" | "SUCCEEDED" | "FAILED" | "CANCELLED";

/** SecretRef: a pointer into secrets-management; the API never carries secret values. */
export interface SecretRefWire { path: string; publicId?: string; key?: string; version?: number }
export interface ImageRefWire { repository: string; tag?: string; digest?: string }
export interface PortMappingWire { name?: string; containerPort: number; protocol: PortProtocol; hostPort?: number }
export interface ResourceSpecWire { cpu?: string; memory?: string }

// ---- Query shapes
export interface HostQuery { status?: string | null; label?: string | null }
export interface EventsQuery { since?: string | null; until?: string | null; type?: string | null }
export interface ContainerQuery { state?: string | null; appId?: string | null }
export interface LogQuery { since?: string | null; tail?: number | null; stream?: string | null }
export interface VolumeDeleteQuery { confirmName?: string; volumeDeletionApprovalId?: string }

// ---- Requests
export interface DockerHostEndpointWire { type: DockerEndpointType; address: string }
export interface RegisterDockerHostRequest { name: string; endpoint: DockerHostEndpointWire; credentialRef?: SecretRefWire; labels?: StringMap }
/** JSON merge patch; at least one property. */
export interface UpdateDockerHostRequest { name?: string; endpoint?: DockerHostEndpointWire; credentialRef?: SecretRefWire; labels?: StringMap; disabled?: boolean }
/** timeoutSeconds 1..60. */
export interface ConnectDockerHostRequest { timeoutSeconds?: number }
/** Send either value or secretRef; secret values are never returned. */
export interface ContainerEnvInput { key: string; value?: string; secretRef?: SecretRefWire }
export interface ContainerMountWire { type: MountType; source?: string; target: string; readOnly?: boolean }
export interface CreateContainerRequest {
  name: string; image: ImageRefWire; env?: ContainerEnvInput[]; ports?: PortMappingWire[]; resources?: ResourceSpecWire; networkIds?: string[];
  mounts?: ContainerMountWire[]; command?: string[]; restartPolicy?: RestartPolicy; labels?: StringMap; start?: boolean;
}
/** timeoutSeconds 0..600. */
export interface StopContainerRequest { timeoutSeconds?: number }
export interface KillContainerRequest { signal?: KillSignal }
export interface RenameContainerRequest { name: string }
export interface CreateNetworkRequest { name: string; driver?: NetworkDriver; internal?: boolean; attachable?: boolean; subnet?: string; gateway?: string; labels?: StringMap }
export interface ConnectNetworkRequest { containerId: string; aliases?: string[] }
export interface DisconnectNetworkRequest { containerId: string; force?: boolean }
export interface CreateVolumeRequest { name: string; driver?: string; driverOptions?: StringMap; labels?: StringMap }
/** registryId is not offered: the API answers 422 for it. */
export interface PullImageRequest { image: ImageRefWire; platform?: string }

// ---- Envelope and paging
export interface ListPageWire<R> { items: R[]; truncated: boolean; partial: boolean; hasMore?: boolean; nextCursor?: string }

// ---- Data contract rows
export interface DockerEngineSummaryWire { engineVersion?: string; apiVersion?: string; os?: string; architecture?: string }
export interface DockerHostWire {
  tenantId: string; id: string; name: string; endpoint: DockerHostEndpointWire; credentialRef?: SecretRefWire; status: DockerHostStatus; engine?: DockerEngineSummaryWire;
  labels?: StringMap; lastConnectedAt?: string; version: number; createdAt: string; updatedAt?: string;
}
export interface DockerHostInfoWire {
  hostId: string; containersRunning: number; containersPaused: number; containersStopped: number; images: number; cpuCount?: number; memoryTotalBytes?: number;
  storageDriver?: string; kernelVersion?: string; operatingSystem?: string; observedAt: string;
}
export interface DockerHostVersionWire {
  engineVersion: string; apiVersion: string; minApiVersion?: string; gitCommit?: string; goVersion?: string; os?: string; architecture?: string; buildTime?: string;
}
/** The server fills only memoryTotalBytes and containerCount today; the other fields stay absent. */
export interface DockerHostStatsWire {
  hostId: string; cpuPercent?: number; memoryUsedBytes?: number; memoryTotalBytes?: number; diskUsedBytes?: number; diskTotalBytes?: number; containerCount?: number; collectedAt: string;
}
export interface DockerPingWire { hostId: string; status: string }
export interface DockerDiskUsageItemWire { count: number; sizeBytes: number }
export interface DockerDiskUsageWire {
  hostId: string; layersSizeBytes: number; images: DockerDiskUsageItemWire; containers: DockerDiskUsageItemWire; volumes: DockerDiskUsageItemWire; buildCache: DockerDiskUsageItemWire;
}
export interface ContainerChangeWire { path: string; kind: string }
export interface ContainerChangesWire { changes: ContainerChangeWire[] }
export interface DockerImageDetailWire {
  id: string; hostId: string; repoTags: string[]; repoDigests: string[]; sizeBytes: number; architecture: string; os: string; createdAt: string; labels: StringMap;
}
export interface DockerEventWire { id: string; time: string; type: string; action: string; actorId?: string; attributes?: StringMap }
export interface ContainerNetworkAttachmentWire { networkId: string; name?: string; ipAddress?: string; aliases?: string[] }
export interface DockerContainerWire {
  tenantId: string; id: string; hostId: string; name: string; image: ImageRefWire; state: ContainerState; statusText?: string; exitCode?: number; health?: string;
  ports?: PortMappingWire[]; networks?: ContainerNetworkAttachmentWire[]; mounts?: ContainerMountWire[]; restartPolicy?: RestartPolicy; labels?: StringMap;
  appId?: string; deploymentId?: string; createdAt: string; startedAt?: string; finishedAt?: string;
}
export interface LogLineWire { sequence: number; timestamp: string; stream?: string; source?: string; message: string }
export interface ContainerStatsWire {
  containerId: string; cpuPercent?: number; memoryUsageBytes?: number; memoryLimitBytes?: number; memoryPercent?: number; networkRxBytes?: number; networkTxBytes?: number;
  blockReadBytes?: number; blockWriteBytes?: number; pids?: number; collectedAt: string;
}
export interface ContainerTopWire { titles: string[]; processes: string[][] }
export interface ContainerInspectWire {
  container: DockerContainerWire; environmentKeys?: string[]; command?: string[]; workingDir?: string; user?: string; restartCount?: number; oomKilled?: boolean;
  privileged?: boolean; readOnlyRootFilesystem?: boolean; memoryLimitBytes?: number; cpuLimitNanos?: number;
}
export interface DockerNetworkWire {
  tenantId: string; id: string; hostId: string; name: string; driver: NetworkDriver; scope?: string; internal?: boolean; attachable?: boolean; subnet?: string; gateway?: string;
  containers?: { containerId: string; name?: string; ipv4Address?: string }[]; labels?: StringMap; createdAt: string;
}
export interface DockerVolumeWire {
  tenantId: string; id: string; hostId: string; name: string; driver: string; sizeBytes?: number; inUseByContainerIds?: string[]; appId?: string; retained?: boolean; labels?: StringMap; createdAt: string;
}
export interface HostImageWire { tenantId: string; id: string; hostId: string; repoTags: string[]; repoDigests?: string[]; sizeBytes: number; containerCount?: number; createdAt: string }
/** Image pull is synchronous: the 202 answer already carries the finished operation. */
export interface AsyncOperationWire {
  id: string; kind: string; status: AsyncOperationStatus; resource: { type: string; id: string; href?: string }; statusUrl: string; createdAt: string; updatedAt?: string; completedAt?: string;
  error?: { code: string; detail: string; retryable: boolean };
}

// ---- Per-tenant settings (GET/PUT/DELETE /api/v1/docker/settings)
export const DOCKER_SETTING_SOURCES = ["default", "tenant"] as const;
export type DockerSettingSource = (typeof DOCKER_SETTING_SOURCES)[number];
export const DOCKER_SETTING_KEYS = ["requestTimeoutSeconds", "pullTimeoutSeconds", "defaultLogTail", "maxLogTail", "appIdLabelKey", "deploymentIdLabelKey"] as const;
export type DockerSettingKey = (typeof DOCKER_SETTING_KEYS)[number];
export interface DockerSettingsValuesWire {
  requestTimeoutSeconds: number; pullTimeoutSeconds: number; defaultLogTail: number; maxLogTail: number; appIdLabelKey: string; deploymentIdLabelKey: string;
}
/** PUT replaces every override: a field that is left out goes back to the server default. */
export type UpdateDockerSettingsRequest = Partial<DockerSettingsValuesWire>;
export interface DockerSettingsWire {
  settings: DockerSettingsValuesWire;
  source: Record<DockerSettingKey, DockerSettingSource>;
  ceilings: { requestTimeoutSecondsMax: number; pullTimeoutSecondsMax: number; maxLogTailCeiling: number };
  serverOnly: { engineApiVersion: string; maxResponseBytes: number };
  /** 0 while the tenant has no override row; otherwise the number behind the ETag. */
  version: number;
}
