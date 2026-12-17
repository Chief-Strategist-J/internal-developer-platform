import type { ClusterResult } from "../adapter/cluster-overview.adapter";
import {
  DOCKER_LABEL_KEY_MAX, DOCKER_PATTERNS, DOCKER_SETTINGS_MIN, ENV_SECRET_PREFIX, HOST_CONNECTED_STATUS, MOUNT_READ_ONLY_FLAG, MOUNT_TMPFS_SOURCE, OPERATION_SUCCEEDED, PORT_MAX, PORT_MIN, PORT_PROTOCOL_DEFAULT
} from "../constants/docker-host.constants";
import {
  DOCKER_SETTING_KEYS, DOCKER_STATUS_NOT_CONFIGURED, DOCKER_STATUS_NOT_CONNECTED, PORT_PROTOCOLS, VOLUME_DELETION_NOT_APPROVED,
  type AsyncOperationWire, type DockerSettingKey, type DockerSettingsWire, type UpdateDockerSettingsRequest, type ContainerEnvInput, type ContainerMountWire, type DockerHostWire, type ImageRefWire, type PortMappingWire, type PortProtocol
} from "../models/docker-host.model";

type Failure = Extract<ClusterResult<unknown>, { ok: false }>;

/** 503: the server's Docker config is incomplete. */
export const isNotConfigured = (res: ClusterResult<unknown>): res is Failure => !res.ok && res.status === DOCKER_STATUS_NOT_CONFIGURED;
/** 409: the host is not CONNECTED, so Connect is the next step. */
export const isNotConnected = (res: ClusterResult<unknown>): res is Failure => !res.ok && res.status === DOCKER_STATUS_NOT_CONNECTED;
/** 422 VOLUME_DELETION_NOT_APPROVED: the delete needs an approval id. */
export const isVolumeApprovalMissing = (res: ClusterResult<unknown>): res is Failure => !res.ok && res.code === VOLUME_DELETION_NOT_APPROVED;
export const isConnected = (host: Pick<DockerHostWire, "status"> | null | undefined): boolean => host?.status === HOST_CONNECTED_STATUS;

const lines = (text: string) => text.split("\n").map((l) => l.trim()).filter(Boolean);
const SEPARATOR = "=";
const VOLUME_MOUNT_PARTS = 2;

/** One id or alias per line; empty input gives an empty list. */
export const parseLineList = (text: string): string[] => lines(text);

/** "80", "8080:80", "8080:80/UDP" (Docker order: [hostPort:]containerPort[/protocol]) lines to PortMapping (ports 1..65535, protocol TCP or UDP); null when any line is malformed. */
export function parsePortMappings(text: string): PortMappingWire[] | null {
  const out: PortMappingWire[] = [];
  for (const line of lines(text)) {
    const m = DOCKER_PATTERNS.port.exec(line);
    const containerPort = m ? Number(m[2] ?? m[1]) : 0;
    const hostPort = m?.[2] ? Number(m[1]) : undefined;
    const protocol = (m?.[3] ?? PORT_PROTOCOL_DEFAULT).toUpperCase() as PortProtocol;
    if (!m || containerPort < PORT_MIN || containerPort > PORT_MAX || (hostPort !== undefined && (hostPort < PORT_MIN || hostPort > PORT_MAX)) || !PORT_PROTOCOLS.includes(protocol)) return null;
    out.push({ containerPort, protocol, ...(hostPort !== undefined ? { hostPort } : {}) });
  }
  return out;
}

/** `KEY=value` or `KEY=secret:path` lines to env inputs. A secret line carries only the secret path, never a value. Null when a key or line is malformed. */
export function parseContainerEnv(text: string): ContainerEnvInput[] | null {
  const out: ContainerEnvInput[] = [];
  for (const line of lines(text)) {
    const at = line.indexOf(SEPARATOR);
    const key = at < 1 ? "" : line.slice(0, at).trim();
    if (!DOCKER_PATTERNS.envKey.test(key)) return null;
    const raw = line.slice(at + 1);
    if (raw.startsWith(ENV_SECRET_PREFIX)) {
      const path = raw.slice(ENV_SECRET_PREFIX.length).trim();
      if (!path) return null;
      out.push({ key, secretRef: { path } });
    } else out.push({ key, value: raw });
  }
  return out;
}

/** `volume:/target[:ro]` and `tmpfs:/target` lines to mounts; the target must be absolute. Null when a line is malformed. */
export function parseMounts(text: string): ContainerMountWire[] | null {
  const out: ContainerMountWire[] = [];
  for (const line of lines(text)) {
    const parts = line.split(":");
    const [source, target, flag] = parts;
    if (parts.length < VOLUME_MOUNT_PARTS || parts.length > VOLUME_MOUNT_PARTS + 1 || !source || !target?.startsWith("/") || (flag !== undefined && flag !== MOUNT_READ_ONLY_FLAG)) return null;
    out.push(source === MOUNT_TMPFS_SOURCE ? { type: "TMPFS", target, ...(flag ? { readOnly: true } : {}) } : { type: "VOLUME", source, target, ...(flag ? { readOnly: true } : {}) });
  }
  return out;
}

/** Image reference of a repository and an optional tag; a digest is accepted after `@` in the repository. */
export function imageRefOf(repository: string, tag: string): ImageRefWire {
  const repo = repository.trim();
  const at = repo.indexOf("@");
  return at > 0 ? { repository: repo.slice(0, at), digest: repo.slice(at + 1) } : { repository: repo, tag: tag.trim() };
}

/** "repository:tag" or "repository@digest", as shown in tables. */
export function imageText(image: ImageRefWire): string {
  return image.digest ? `${image.repository}@${image.digest}` : image.tag ? `${image.repository}:${image.tag}` : image.repository;
}

export function portText(ports: readonly PortMappingWire[] | undefined): string {
  return (ports ?? []).map((p) => `${p.hostPort ? `${p.hostPort}:` : ""}${p.containerPort}/${p.protocol}`).join(", ");
}

export const isValidImageTag = (tag: string): boolean => tag.trim() === "" || DOCKER_PATTERNS.imageTag.test(tag.trim());

/** Image pull answers 202 with the finished operation: success only when it reports SUCCEEDED; failure carries the operation's own error detail when it has one. */
export function pullOutcome(op: AsyncOperationWire): { ok: boolean; status: string; detail?: string } {
  return { ok: op.status === OPERATION_SUCCEEDED, status: op.status, detail: op.error?.detail };
}

/** A label map as editable `key=value` lines. */
export const labelLines = (labels: Record<string, string> | undefined): string => Object.entries(labels ?? {}).map(([k, v]) => `${k}=${v}`).join("\n");

/** Drops undefined, empty-string and empty-object properties so an untouched field is never sent. */
export function omitEmpty<O extends object>(o: O): Partial<O> {
  return Object.fromEntries(Object.entries(o).filter(([, v]) => v !== undefined && v !== "" && !(v && typeof v === "object" && !Array.isArray(v) && !Object.keys(v).length))) as Partial<O>;
}

/** A number input value (number or blank string) as a number, or undefined when blank. */
export const numberOrUndefined = (v: number | string): number | undefined => (typeof v === "number" ? v : v.trim() === "" ? undefined : Number(v));

// ---- Per-tenant settings
export type SettingsForm = Record<DockerSettingKey, string>;
const NUMERIC_SETTINGS = ["requestTimeoutSeconds", "pullTimeoutSeconds", "defaultLogTail", "maxLogTail"] as const;

/** If-Match for PUT and DELETE: the quoted row version; none while the tenant has no override row (version 0). */
export const settingsIfMatch = (version: number): string | undefined => (version > 0 ? `"${version}"` : undefined);

export const settingsForm = (s: DockerSettingsWire): SettingsForm => Object.fromEntries(DOCKER_SETTING_KEYS.map((k) => [k, String(s.settings[k])])) as SettingsForm;

/** The server ceiling that bounds a numeric setting, undefined for the label keys. */
export function settingsCeiling(s: DockerSettingsWire, key: DockerSettingKey): number | undefined {
  const { ceilings } = s;
  const byKey: Partial<Record<DockerSettingKey, number>> = {
    requestTimeoutSeconds: ceilings.requestTimeoutSecondsMax, pullTimeoutSeconds: ceilings.pullTimeoutSecondsMax, defaultLogTail: ceilings.maxLogTailCeiling, maxLogTail: ceilings.maxLogTailCeiling
  };
  return byKey[key];
}

/** PUT replaces all overrides, so a field is sent when it is already a tenant override or the user changed it; null when a value is outside its range or pattern. */
export function settingsBody(s: DockerSettingsWire, form: SettingsForm): UpdateDockerSettingsRequest | null {
  const body: Record<string, number | string> = {};
  for (const key of DOCKER_SETTING_KEYS) {
    const raw = form[key].trim();
    if (s.source[key] !== "tenant" && raw === String(s.settings[key])) continue;
    if ((NUMERIC_SETTINGS as readonly string[]).includes(key)) {
      const n = Number(raw);
      if (raw === "" || !Number.isInteger(n) || n < DOCKER_SETTINGS_MIN || n > (settingsCeiling(s, key) ?? n)) return null;
      body[key] = n;
    } else {
      if (raw.length > DOCKER_LABEL_KEY_MAX || !DOCKER_PATTERNS.labelKey.test(raw)) return null;
      body[key] = raw;
    }
  }
  return body as UpdateDockerSettingsRequest;
}
