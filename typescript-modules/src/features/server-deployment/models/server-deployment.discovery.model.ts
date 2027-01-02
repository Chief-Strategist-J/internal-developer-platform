export interface CursorQuery {
  limit?: number;
  cursor?: string;
}

export interface ValidationResult {
  valid: boolean;
}

export interface CursorPage<T> {
  items: T[];
  truncated: boolean;
  nextCursor?: string;
  hasMore: boolean;
  partial?: boolean;
  warnings?: string[];
}

export type DiscoveryStatus = "RUNNING" | "SUCCEEDED" | "FAILED" | "CANCELLED";
export type DiscoverySectionState = "READ" | "NOT_INSTALLED" | "NOT_RUNNING" | "PERMISSION_DENIED" | "FAILED";

export interface DiscoverySection {
  name: string;
  state: DiscoverySectionState;
  items: unknown[];
  truncated: boolean;
}

export interface DiscoveryJob {
  id: string;
  serverId: string;
  status: DiscoveryStatus;
  failure?: string;
  sections?: DiscoverySection[];
  createdAt: string;
}

export interface SectionSummary {
  name: string;
  state: DiscoverySectionState;
  count: number;
  truncated?: boolean;
}

export interface Inventory {
  jobId: string;
  discoveredAt: string;
  sections: SectionSummary[];
}

export interface Activity {
  id: string;
  type: string;
  actorId: string;
  occurredAt: string;
}

export interface Job {
  id: string;
  kind: string;
  resourceId: string;
  status: string;
  failure?: string;
  createdAt: string;
}

export interface RotateKeyRequest {
  privateKey: string;
}

export interface RemoteCommand {
  id: string;
  serverId: string;
  planId: string;
  target: string;
  actorId: string;
  command: string;
  succeeded: boolean;
  createdAt: string;
}

const enc = encodeURIComponent;
const API_BASE = "/api/v1/server-deployment";

export const DISCOVERY_PATHS = {
  api: API_BASE,
  jobs: `${API_BASE}/jobs`,
  job: (jobId: string) => `${API_BASE}/jobs/${enc(jobId)}`,
  jobLogs: (jobId: string) => `${API_BASE}/jobs/${enc(jobId)}/logs`,
  jobEvents: (jobId: string) => `${API_BASE}/jobs/${enc(jobId)}/events`,
  jobCancel: (jobId: string) => `${API_BASE}/jobs/${enc(jobId)}/cancel`,
  jobCancelValidate: (jobId: string) => `${API_BASE}/jobs/${enc(jobId)}/cancel:validate`,
  jobRetry: (jobId: string) => `${API_BASE}/jobs/${enc(jobId)}/retry`,
  jobRetryValidate: (jobId: string) => `${API_BASE}/jobs/${enc(jobId)}/retry:validate`,
  discovery: (serverId: string) => `${API_BASE}/servers/${enc(serverId)}/discovery`,
  discoveryValidate: (serverId: string) => `${API_BASE}/servers/${enc(serverId)}/discovery:validate`,
  discoveryJob: (serverId: string, jobId: string) => `${API_BASE}/servers/${enc(serverId)}/discovery/${enc(jobId)}`,
  discoveryRetry: (serverId: string, jobId: string) => `${API_BASE}/servers/${enc(serverId)}/discovery/${enc(jobId)}/retry`,
  discoveryRetryValidate: (serverId: string, jobId: string) => `${API_BASE}/servers/${enc(serverId)}/discovery/${enc(jobId)}/retry:validate`,
  discoveryCancel: (serverId: string, jobId: string) => `${API_BASE}/servers/${enc(serverId)}/discovery/${enc(jobId)}/cancel`,
  discoveryCancelValidate: (serverId: string, jobId: string) => `${API_BASE}/servers/${enc(serverId)}/discovery/${enc(jobId)}/cancel:validate`,
  discoveryCapabilities: (serverId: string, jobId: string) => `${API_BASE}/servers/${enc(serverId)}/discovery/${enc(jobId)}/capabilities`,
  discoveryPermissions: (serverId: string, jobId: string) => `${API_BASE}/servers/${enc(serverId)}/discovery/${enc(jobId)}/permissions`,
  discoveryWarnings: (serverId: string, jobId: string) => `${API_BASE}/servers/${enc(serverId)}/discovery/${enc(jobId)}/warnings`,
  discoveryAudit: (serverId: string, jobId: string) => `${API_BASE}/servers/${enc(serverId)}/discovery/${enc(jobId)}/audit`,
  inventory: (serverId: string) => `${API_BASE}/servers/${enc(serverId)}/inventory`,
  inventorySection: (serverId: string, section: string) => `${API_BASE}/servers/${enc(serverId)}/inventory/${enc(section)}`,
  runtimes: (serverId: string) => `${API_BASE}/servers/${enc(serverId)}/inventory/runtimes`,
  activity: (serverId: string) => `${API_BASE}/servers/${enc(serverId)}/activity`,
  rotate: (serverId: string) => `${API_BASE}/servers/${enc(serverId)}/credentials/rotate`,
  rotateValidate: (serverId: string) => `${API_BASE}/servers/${enc(serverId)}/credentials/rotate:validate`,
  remoteCommands: `${API_BASE}/audit/remote-commands`,
  monitoringChanges: `${API_BASE}/audit/monitoring-changes`
} as const;

export function buildCursorQuery(query?: CursorQuery): string {
  if (!query) return "";
  const params = new URLSearchParams();
  if (query.limit !== undefined && Number.isInteger(query.limit) && query.limit > 0) {
    params.set("limit", String(query.limit));
  }
  if (query.cursor?.trim()) {
    params.set("cursor", query.cursor.trim());
  }
  const encoded = params.toString();
  return encoded ? `?${encoded}` : "";
}

/** Matches backend RequireIfMatch format: quoted integer version (`"1"`). */
export function formatIfMatch(versionOrEtag: string | number): string {
  if (typeof versionOrEtag === "number") return `"${versionOrEtag}"`;
  const trimmed = versionOrEtag.trim();
  if (!trimmed) return "";
  if (trimmed.startsWith('"') && trimmed.endsWith('"')) return trimmed;
  return `"${trimmed}"`;
}

export function parseEtagVersion(etag: string | null | undefined): number | null {
  if (!etag) return null;
  const cleaned = etag.trim().replace(/^W\//i, "").replace(/^"|"$/g, "");
  if (!/^\d+$/.test(cleaned)) return null;
  return Number(cleaned);
}

export function rotationKeyError(privateKey: string): string {
  return privateKey.includes("PRIVATE KEY") ? "" : "Paste the full private key, including the BEGIN and END lines";
}

export const discoveryCanCancel = (status: DiscoveryStatus) => status === "RUNNING";
export const discoveryCanRetry = (status: DiscoveryStatus) => status === "FAILED" || status === "CANCELLED";
export const jobCanCancel = (status: string) => status === "RUNNING";
export const jobCanRetry = (status: string) => status === "FAILED" || status === "CANCELLED";
