import type { DockerSettingKey, DockerSettingSource } from "../models/docker-host.model";
import type { Tone } from "./cluster-overview.constants";

/** Values below mirror the contract (docker-runtime.schema.json, common.schema.json); the schema is the source of each. */
export const DOCKER_LOG_TAIL_DEFAULT = 200;
export const DOCKER_LOG_TAIL_MAX = 5000;
export const STOP_TIMEOUT_DEFAULT_SECONDS = 10;
export const STOP_TIMEOUT_MAX_SECONDS = 600;
export const CONNECT_TIMEOUT_DEFAULT_SECONDS = 10;
export const CONNECT_TIMEOUT_MAX_SECONDS = 60;
export const KILL_SIGNAL_DEFAULT = "SIGKILL";
export const NETWORK_DRIVER_DEFAULT = "bridge";
export const VOLUME_DRIVER_DEFAULT = "local";
export const RESTART_POLICY_DEFAULT = "NO";
export const IMAGE_TAG_DEFAULT = "latest";
export const HOST_CONNECTED_STATUS = "CONNECTED";
export const PORT_PROTOCOL_DEFAULT = "TCP";
export const OPERATION_SUCCEEDED = "SUCCEEDED";
export const OPERATION_FAILED = "FAILED";
export const OPERATION_CANCELLED = "CANCELLED";
/** Source keyword of a tmpfs mount line (`tmpfs:/target`); any other source is a volume name. */
export const MOUNT_TMPFS_SOURCE = "tmpfs";
export const MOUNT_READ_ONLY_FLAG = "ro";
export const ENV_SECRET_PREFIX = "secret:";
export const PORT_MIN = 1;
export const PORT_MAX = 65535;
export const ALIASES_MAX = 16;
/** docker_settings.app_id_label_key and deployment_id_label_key are varchar(128). */
export const DOCKER_LABEL_KEY_MAX = 128;
export const DOCKER_SETTINGS_MIN = 1;

/** Patterns of the schema: host name, container, network and volume names, image tag, platform. */
export const DOCKER_PATTERNS = {
  hostName: /^[a-z][a-z0-9-]{1,62}$/,
  objectName: /^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$/,
  volumeName: /^[A-Za-z0-9][A-Za-z0-9_.-]{0,254}$/,
  imageTag: /^[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}$/,
  envKey: /^[A-Za-z_][A-Za-z0-9_]{0,127}$/,
  labelKey: /^[a-z0-9]([a-z0-9._-]*[a-z0-9])?$/,
  platform: /^[a-z0-9]+\/[a-z0-9]+(\/[a-z0-9]+)?$/,
  port: /^(\d{1,5})(?::(\d{1,5}))?(?:\/([A-Za-z]+))?$/
} as const;

export const DOCKER_TABS = [
  { id: "hosts", label: "Hosts" },
  { id: "containers", label: "Containers" },
  { id: "networks", label: "Networks" },
  { id: "volumes", label: "Volumes" },
  { id: "images", label: "Images" },
  { id: "settings", label: "Settings" }
] as const;
export type DockerTabId = (typeof DOCKER_TABS)[number]["id"];

/** Status words of hosts, containers and operations as Mantine tone names. */
export const DOCKER_STATUS_TONES: Record<string, Tone> = {
  CONNECTED: "green", REGISTERED: "gray", UNREACHABLE: "red", DISABLED: "gray",
  RUNNING: "green", CREATED: "gray", PAUSED: "yellow", RESTARTING: "yellow", EXITED: "gray", DEAD: "red", REMOVING: "yellow",
  HEALTHY: "green", UNHEALTHY: "red", STARTING: "yellow", NONE: "gray",
  SUCCEEDED: "green", FAILED: "red", CANCELLED: "gray", ACCEPTED: "yellow"
};

export const DOCKER_TEXT = {
  requestFailed: "The Docker host API could not be reached.",
  hostLabel: "Docker host",
  containersTitle: "Containers",
  networksTitle: "Networks",
  volumesTitle: "Volumes",
  imagesTitle: "Images",
  refresh: "Refresh",
  hostPlaceholder: "Pick a registered Docker host",
  noHosts: "No Docker hosts are registered yet.",
  notConfiguredTitle: "Docker not configured",
  notConfigured: "The platform has no complete Docker server configuration yet, so the Docker API answers 503. Ask the platform owner to finish it, then refresh.",
  notConnectedTitle: "This host is not connected",
  notConnected: "Connect the host before listing or changing its containers, networks, volumes and images.",
  pickHost: "Pick a Docker host to manage its containers, networks, volumes and images.",
  connect: "Connect",
  connectConfirm: "Open a connection to this Docker host and check that its engine answers?",
  registerHost: "Register host",
  editHost: "Edit host",
  deleteHost: "Delete host",
  deleteHostConfirm: "Delete this Docker host from the platform? The host and its containers are not touched.",
  manage: "Manage",
  details: "Details",
  info: "Info",
  version: "Version",
  stats: "Stats",
  events: "Events",
  ping: "Ping",
  diskUsage: "Disk usage",
  changes: "Changes",
  inspect: "Inspect",
  top: "Processes",
  logs: "Logs",
  close: "Close",
  save: "Save",
  cancel: "Cancel",
  create: "Create",
  done: "Done.",
  none: "None",
  yes: "Yes",
  no: "No",
  statusFilter: "Status",
  labelFilter: "Label (key=value)",
  stateFilter: "State",
  appFilter: "Application id",
  fieldName: "Name",
  fieldEndpointType: "Endpoint type",
  fieldEndpointAddress: "Endpoint address",
  fieldSecretPath: "Credential secret path (TLS client bundle)",
  fieldSecretId: "Credential secret public id",
  fieldLabels: "Labels (key=value, one per line)",
  fieldDisabled: "Disabled",
  fieldVersion: "ETag of the last read (If-Match)",
  fieldImageRepository: "Image repository",
  fieldImageTag: "Image tag",
  fieldPorts: "Ports ([hostPort:]containerPort[/protocol], one per line)",
  fieldEnv: "Environment (KEY=value or KEY=secret:path, one per line)",
  fieldCpu: "CPU (for example 500m or 2)",
  fieldMemory: "Memory (for example 512Mi)",
  fieldRestartPolicy: "Restart policy",
  fieldCommand: "Command (words)",
  fieldNetworks: "Network ids (one per line)",
  fieldMounts: "Mounts (volume:/target[:ro] or tmpfs:/target, one per line)",
  fieldStart: "Start after create",
  fieldTimeout: "Timeout (seconds)",
  fieldSignal: "Signal",
  fieldNewName: "New name",
  fieldTail: "Last lines",
  fieldSince: "Since (RFC 3339 time)",
  fieldStream: "Stream",
  fieldDriver: "Driver",
  fieldInternal: "Internal",
  fieldAttachable: "Attachable",
  fieldSubnet: "Subnet",
  fieldGateway: "Gateway",
  fieldContainerId: "Container",
  noContainers: "No containers on this host. Create one on the Containers tab first.",
  noAttachedContainers: "No container is connected to this network.",
  fieldAliases: "Aliases (one per line)",
  fieldForce: "Force",
  fieldDriverOptions: "Driver options (key=value, one per line)",
  fieldConfirmName: "Type the volume name to confirm",
  fieldApprovalId: "Volume deletion approval id (optional)",
  fieldPlatform: "Platform (for example linux/amd64)",
  invalidLines: "Each line must be key=value.",
  invalidPorts: "Each port line must be a container port, optionally preceded by hostPort: and followed by /TCP or /UDP.",
  invalidEnv: "Each line must be KEY=value or KEY=secret:path.",
  invalidMounts: "Each line must be volume:/target[:ro] or tmpfs:/target.",
  invalidName: "The name does not match the allowed pattern.",
  loadLogs: "Load logs",
  noLogs: "No log lines were returned.",
  logsTruncated: "The log was cut at the server limit; narrow it with Last lines or Since.",
  logsNoFollow: "Following logs is not supported yet: each load returns one page.",
  tlsNeedsSecret: "A TCP_TLS host needs the secret path of its TLS client bundle.",
  start: "Start",
  stop: "Stop",
  stopConfirm: "Stop this container? It gets the timeout to shut down cleanly.",
  restart: "Restart",
  restartConfirm: "Restart this container?",
  kill: "Kill",
  killConfirm: "Send a signal to this container? SIGKILL ends it at once without cleanup.",
  rename: "Rename",
  createContainer: "Create container",
  deleteLabel: "Delete",
  forceDelete: "Force delete",
  deleteContainerConfirm: "Delete this container? This cannot be undone.",
  forceDeleteContainerConfirm: "Force delete this container, even while it runs? This cannot be undone.",
  createNetwork: "Create network",
  deleteNetworkConfirm: "Delete this network? Containers must be disconnected first.",
  connectNetwork: "Connect container",
  disconnectNetwork: "Disconnect container",
  createVolume: "Create volume",
  deleteVolume: "Delete volume",
  volumeApprovalNeeded: "This volume deletion has no approved request yet. Enter the approval id once the deletion is approved.",
  pullImage: "Pull image",
  pullSucceeded: "Image pulled.",
  pullFailed: "Image pull did not succeed.",
  deleteImageConfirm: "Delete this image from the host? This cannot be undone.",
  forceDeleteImageConfirm: "Force delete this image, even if containers use it? This cannot be undone.",
  hostStatsNote: "Host stats report only total memory and the container count; the other figures are not collected yet.",
  loadMore: "Load more"
} as const;

export const DOCKER_COLUMNS = {
  name: "Name", status: "Status", endpoint: "Endpoint", engine: "Engine", labels: "Labels", lastConnected: "Last connected", version: "Version", actions: "Actions",
  image: "Image", state: "State", health: "Health", ports: "Ports", networks: "Networks", created: "Created", id: "Id", driver: "Driver", scope: "Scope", subnet: "Subnet",
  gateway: "Gateway", containers: "Containers", flags: "Flags", size: "Size", inUse: "In use by", retained: "Retained", tags: "Tags", usedBy: "Containers using it"
} as const;

export const DOCKER_SETTING_LABELS: Record<DockerSettingKey, string> = {
  requestTimeoutSeconds: "Request timeout (seconds)", pullTimeoutSeconds: "Image pull timeout (seconds)", defaultLogTail: "Default log lines",
  maxLogTail: "Largest log request (lines)", appIdLabelKey: "App id label key", deploymentIdLabelKey: "Deployment id label key"
};
export const DOCKER_SETTING_HINTS: Record<DockerSettingKey, string> = {
  requestTimeoutSeconds: "How long one call to a Docker engine may take before it is cancelled.",
  pullTimeoutSeconds: "How long an image pull may take before it is cancelled.",
  defaultLogTail: "Log lines returned when a log request does not name a tail.",
  maxLogTail: "The largest tail a log request may ask for. It cannot be lower than the default log lines.",
  appIdLabelKey: "Container and volume label that carries the owning app id. Lowercase, reverse-DNS style.",
  deploymentIdLabelKey: "Container label that carries the deployment run id. Lowercase, reverse-DNS style, different from the app id label."
};
export const DOCKER_SOURCE_LABELS: Record<DockerSettingSource, string> = { default: "Default", tenant: "Tenant" };
export const DOCKER_SOURCE_TONES: Record<DockerSettingSource, Tone> = { default: "gray", tenant: "green" };
export const DOCKER_SETTINGS_TEXT = {
  title: "Docker settings",
  loading: "Loading settings…",
  save: "Save settings",
  reset: "Reset to defaults",
  resetConfirm: "Remove every tenant override and use the server defaults again?",
  ceilingPrefix: "Allowed up to",
  invalid: "Every field needs a value inside its allowed range; label keys are lowercase letters, digits, dots, dashes and underscores.",
  serverOnlyTitle: "Set by the server",
  engineApiVersion: "Docker Engine API version",
  maxResponseBytes: "Largest engine response (bytes)",
  allowListNote: "The hosts and sockets tenants may register are set by the server administrator and cannot be changed here."
} as const;

/** Plain-language explanations shown behind every info icon. */
export const DOCKER_DESCRIPTIONS = {
  dockerTabs: "Each tab manages one part of a registered Docker host: the host record itself, its containers, networks, volumes and images. Settings holds the limits that apply to all your hosts.",
  dockerSettings: "Limits and label keys your tenant uses for every Docker host. A value marked Default follows the server; saving a changed value makes it a tenant override. Reset returns everything to the defaults.",
  dockerSettingsServerOnly: "These values belong to the server and cannot be changed per tenant. Which hosts and sockets may be registered is also server-only.",
  dockerHosts: "A Docker host is a machine whose Docker engine the platform manages. Connect it once, then manage what runs on it.",
  dockerHostPicker: "Choose which registered Docker host the Containers, Networks, Volumes and Images tabs work on.",
  dockerHostDetail: "The stored record of the host: its endpoint, status, engine summary and labels. The credential is only a reference to a secret, never its value.",
  dockerHostInfo: "Counts of running, paused and stopped containers and images, plus the engine's operating system and storage driver.",
  dockerHostVersion: "The Docker engine and API version of the host.",
  dockerHostStats: "Memory and container figures of the host. Only total memory and the container count are collected today.",
  dockerHostPing: "Checks whether the Docker engine on this host responds to a ping.",
  dockerHostDiskUsage: "Disk usage reported by the Docker engine across layers, images, containers, volumes and build cache.",
  dockerContainerChanges: "Filesystem changes inside the container since it was started.",
  dockerImageDetail: "Metadata for a single image on this host: tags, digests, size, architecture, OS and labels.",
  dockerHostEvents: "Recent engine events of the host: containers, images, networks and volumes being created, started or removed.",
  dockerRegisterHost: "Registers a Docker host. A registry host uses a unix socket or a TCP endpoint with TLS; a TLS host also needs the secret path of its client bundle.",
  dockerEditHost: "Changes the host's name, labels or disabled flag. The ETag of the last read guards against overwriting someone else's change.",
  dockerContainers: "Containers on the host with their state. Start, stop, restart, kill, rename or delete them, and read their logs and usage.",
  dockerCreateContainer: "Creates a container from an image. Privileged mode, host networking and host bind mounts are not available on this API.",
  dockerContainerLogs: "One page of the container's log, newest lines last. Following a live log is not supported yet.",
  dockerContainerStats: "Current CPU, memory, network and disk use of the container.",
  dockerContainerTop: "The processes running inside the container.",
  dockerContainerInspect: "A typed view of the container: command, limits, restart count and environment variable names. Values are never shown.",
  dockerStop: "Stops the container; the timeout is how long it gets to exit before it is killed.",
  dockerKill: "Sends a signal to the container. SIGKILL ends it at once without cleanup.",
  dockerRename: "Gives the container a new name; the id does not change.",
  dockerNetworks: "Docker networks on the host and the containers attached to them.",
  dockerCreateNetwork: "Creates a network. Internal networks have no outside access; attachable ones let containers join later.",
  dockerNetworkAttach: "Attaches a container to the network, or detaches it. Force detaches even if the container is busy.",
  dockerVolumes: "Volumes keep data beyond the life of a container. They are never removed by deleting a container or an application.",
  dockerCreateVolume: "Creates a named volume with the chosen driver.",
  dockerDeleteVolume: "Removing a volume destroys its data, so it needs the exact name and an approved deletion request.",
  dockerImages: "Images stored on the host and how many containers use each.",
  dockerPullImage: "Downloads an image to the host. The pull runs to the end before the answer comes back, so a large image takes a while."
} as const;
export type DockerDescriptionKey = keyof typeof DOCKER_DESCRIPTIONS;
