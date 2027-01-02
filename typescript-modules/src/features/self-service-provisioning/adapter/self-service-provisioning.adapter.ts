import { httpError } from "../../../shared/errors/problem";
import { Result, ok, err } from "../../../shared/client-kernel/index";
import { newIdempotencyKey } from "../../../shared/utils.keys";
import { fetchAllPages } from "../../../shared/utils.pages";

const CLUSTERS_PATH = "/api/v1/clusters";
const GCP_CONNECTION_PATH = "/api/v1/clusters/gcp-connection";
const POSTURE_PATH = "/api/v1/clusters/posture";
const CLOUD_RESOURCES_PATH = "/api/v1/cloud-resources";
const RECONCILE_PATH = "/api/v1/cloud-resources/reconcile";

export interface GCPConnectionRequest {
  projectId: string;
  apiBaseUrl: string;
  credential: string;
  pollIntervalSeconds: number;
  operationTimeoutSeconds: number;
}

export interface GCPConnectionModel {
  tenantId: string;
  projectId: string;
  apiBaseUrl: string;
  credentialRef: string;
  pollIntervalSeconds: number;
  operationTimeoutSeconds: number;
  version: number;
  createdAt: string;
  updatedAt: string;
}

export function buildGcpConnectionRequest(input: GCPConnectionRequest): GCPConnectionRequest {
  return {
    projectId: input.projectId.trim(),
    apiBaseUrl: input.apiBaseUrl.trim(),
    credential: input.credential.trim(),
    pollIntervalSeconds: Math.trunc(input.pollIntervalSeconds),
    operationTimeoutSeconds: Math.trunc(input.operationTimeoutSeconds)
  };
}

export function validateGcpConnectionInput(input: {
  projectId: string;
  apiBaseUrl: string;
  credential: string;
  pollIntervalSeconds: number | "";
  operationTimeoutSeconds: number | "";
}): Partial<Record<keyof GCPConnectionRequest, string>> {
  const problems: Partial<Record<keyof GCPConnectionRequest, string>> = {};
  if (!input.projectId.trim()) {
    problems.projectId = "Project ID is required.";
  }
  const rawUrl = input.apiBaseUrl.trim();
  if (!rawUrl) {
    problems.apiBaseUrl = "API base URL is required.";
  } else {
    try {
      const parsed = new URL(rawUrl);
      if (!parsed.host || (parsed.protocol !== "https:" && parsed.protocol !== "http:")) {
        problems.apiBaseUrl = "API base URL must be an http(s) URL.";
      }
    } catch {
      problems.apiBaseUrl = "API base URL must be an http(s) URL.";
    }
  }
  if (!input.credential.trim()) {
    problems.credential = "Credential is required.";
  }
  if (typeof input.pollIntervalSeconds !== "number" || !Number.isInteger(input.pollIntervalSeconds) || input.pollIntervalSeconds <= 0) {
    problems.pollIntervalSeconds = "Poll interval must be a positive integer.";
  }
  if (typeof input.operationTimeoutSeconds !== "number" || !Number.isInteger(input.operationTimeoutSeconds) || input.operationTimeoutSeconds <= 0) {
    problems.operationTimeoutSeconds = "Operation timeout must be a positive integer.";
  }
  return problems;
}

export type ClusterStatus = "PROVISIONING" | "READY" | "DEGRADED" | "NON_COMPLIANT" | "FAILED";
export type ReleaseChannel = "RAPID" | "REGULAR" | "STABLE";

export interface GKEClusterSpec {
  clusterId: string;
  projectId: string;
  location: string;
  releaseChannel: ReleaseChannel;
  workloadPool: string;
  privateCluster: {
    enablePrivateNodes: boolean;
    enablePrivateEndpoint: boolean;
    masterIpv4CidrBlock: string;
  };
  shieldedNodes: {
    enabled: boolean;
    secureBoot: boolean;
    integrityMonitoring: boolean;
  };
  databaseEncryption: {
    state: "ENCRYPTED" | "DECRYPTED";
    keyName: string;
  };
  binaryAuthorization: {
    evaluationMode: "PROJECT_SINGLETON_POLICY_ENFORCE" | "DISABLED";
  };
  backupAgentEnabled: boolean;
  cloudServiceMeshMode: string;
  dataAccessLogsActive: boolean;
}

export interface PostureCheckResultModel {
  controlId: string;
  description: string;
  passed: boolean;
  remediation?: string;
}

export interface ClusterPostureReportModel {
  clusterId: string;
  compliant: boolean;
  checks: readonly PostureCheckResultModel[];
  driftCount: number;
  evaluatedAt: string;
}

export interface GKEClusterRecordModel {
  spec: GKEClusterSpec;
  status: ClusterStatus;
  posture: ClusterPostureReportModel;
  version: number;
  createdAt: string;
  updatedAt: string;
}

export interface WorkloadIdentityBindingInput {
  gsa_email: string;
  ksa_name: string;
  namespace: string;
  project_id: string;
  role_bindings: readonly string[];
  metadata: {
    request_id: string;
    owner: string;
    cost_center: string;
    workload_id: string;
    environment: string;
  };
}

export interface ResourceManifestResultModel {
  resource_id: string;
  resource_type: string;
  manifest_yaml: string;
  created_at: string;
}

export interface LedgerReconciliationReportModel {
  total_managed: number;
  active_count: number;
  orphaned_count: number;
  orphaned_resource_ids: readonly string[];
}

interface Envelope<T> {
  data?: T;
  code?: string;
  detail?: string;
  traceId?: string;
}

function buildAuthHeaders(token: string): Record<string, string> {
  try {
    const part = token.split(".")[1] ?? "";
    const claims = JSON.parse(atob(part.replaceAll("-", "+").replaceAll("_", "/"))) as { tenantId?: string };
    return {
      Authorization: `Bearer ${token}`,
      ...(claims.tenantId ? { "X-Tenant-Id": claims.tenantId } : {})
    };
  } catch {
    return { Authorization: `Bearer ${token}` };
  }
}

export interface ClusterRecordPage { items: readonly GKEClusterRecordModel[]; hasMore: boolean; nextCursor?: string }
const CLUSTER_PAGE_LIMIT = "200";

/** Everything the registration form asks for; the rest are the platform's secure defaults. */
export interface GkeClusterSpecInput { clusterId: string; projectId: string; location: string; releaseChannel: ReleaseChannel; kmsKeyName: string; privateCluster: boolean; backupAgentEnabled: boolean }
export function buildGkeClusterSpec(i: GkeClusterSpecInput): GKEClusterSpec {
  const projectId = i.projectId.trim();
  return {
    clusterId: i.clusterId.trim(),
    projectId,
    location: i.location.trim(),
    releaseChannel: i.releaseChannel,
    workloadPool: `${projectId}.svc.id.goog`,
    privateCluster: { enablePrivateNodes: i.privateCluster, enablePrivateEndpoint: i.privateCluster, masterIpv4CidrBlock: "172.16.0.0/28" },
    shieldedNodes: { enabled: true, secureBoot: true, integrityMonitoring: true },
    databaseEncryption: { state: "ENCRYPTED", keyName: i.kmsKeyName.trim() },
    binaryAuthorization: { evaluationMode: "PROJECT_SINGLETON_POLICY_ENFORCE" },
    backupAgentEnabled: i.backupAgentEnabled,
    cloudServiceMeshMode: "MANAGED",
    dataAccessLogsActive: true
  };
}

export class SelfServiceProvisioningHttpAdapter {
  constructor(private readonly baseUrl: string) {}

  public async listClusters(token: string): Promise<Result<readonly GKEClusterRecordModel[], Error>> {
    const res = await this.call<GKEClusterRecordModel[]>(token, "GET", CLUSTERS_PATH);
    return res.success ? ok(res.data ?? []) : res;
  }

  /** GET /api/v1/clusters with the contract's limit and cursor; `meta.page` says whether another page follows. */
  public async listClustersPage(token: string, cursor?: string): Promise<Result<ClusterRecordPage, Error>> {
    try {
      const query = new URLSearchParams({ limit: CLUSTER_PAGE_LIMIT, ...(cursor ? { cursor } : {}) });
      const response = await fetch(`${this.baseUrl}${CLUSTERS_PATH}?${query}`, { headers: { Authorization: `Bearer ${token}` }, cache: "no-store" });
      const payload = (await response.json().catch(() => null)) as (Envelope<GKEClusterRecordModel[]> & { meta?: { page?: { hasMore?: boolean; nextCursor?: string } } }) | null;
      if (response.ok && payload?.data !== undefined) return ok({ items: payload.data, hasMore: payload.meta?.page?.hasMore === true, nextCursor: payload.meta?.page?.nextCursor });
      return err(httpError(response.status, payload, failureMessage(response, payload)));
    } catch (e) {
      return err(e instanceof Error ? e : new Error(String(e)));
    }
  }

  public async getGcpConnection(token: string): Promise<Result<GCPConnectionModel | null, Error>> {
    try {
      const response = await fetch(`${this.baseUrl}${GCP_CONNECTION_PATH}`, {
        method: "GET",
        headers: buildAuthHeaders(token),
        cache: "no-store"
      });
      if (response.status === 404) {
        return ok(null);
      }
      const payload = (await response.json().catch(() => null)) as Envelope<GCPConnectionModel> | null;
      if (response.ok && payload && payload.data !== undefined) {
        return ok(payload.data);
      }
      return err(httpError(response.status, payload, failureMessage(response, payload)));
    } catch (e) {
      return err(e instanceof Error ? e : new Error(String(e)));
    }
  }

  public putGcpConnection(token: string, input: GCPConnectionRequest, version?: number): Promise<Result<GCPConnectionModel, Error>> {
    return this.call<GCPConnectionModel>(token, "PUT", GCP_CONNECTION_PATH, buildGcpConnectionRequest(input), version);
  }

  public getCluster(token: string, clusterId: string): Promise<Result<GKEClusterRecordModel, Error>> {
    return this.call<GKEClusterRecordModel>(token, "GET", `${CLUSTERS_PATH}?clusterId=${encodeURIComponent(clusterId)}`);
  }

  public provisionCluster(token: string, spec: GKEClusterSpec): Promise<Result<GKEClusterRecordModel, Error>> {
    return this.call<GKEClusterRecordModel>(token, "POST", CLUSTERS_PATH, spec);
  }

  public validatePosture(token: string, clusterId: string): Promise<Result<ClusterPostureReportModel, Error>> {
    return this.call<ClusterPostureReportModel>(token, "GET", `${POSTURE_PATH}?clusterId=${encodeURIComponent(clusterId)}`);
  }

  public provisionCloudResource(token: string, spec: WorkloadIdentityBindingInput): Promise<Result<ResourceManifestResultModel, Error>> {
    return this.call<ResourceManifestResultModel>(token, "POST", CLOUD_RESOURCES_PATH, spec);
  }

  public reconcileLedger(token: string, activeWorkloadIds: readonly string[]): Promise<Result<LedgerReconciliationReportModel, Error>> {
    return this.call<LedgerReconciliationReportModel>(token, "POST", RECONCILE_PATH, { activeWorkloadIds });
  }

  private async call<T>(token: string, method: string, path: string, body?: unknown, version?: number): Promise<Result<T, Error>> {
    try {
      const isMutation = method === "POST";
      const { response, body: page } = await fetchAllPages(`${this.baseUrl}${path}`, {
        method,
        headers: {
          ...buildAuthHeaders(token),
          ...(isMutation ? { "Idempotency-Key": newIdempotencyKey() } : {}),
          ...(body !== undefined ? { "Content-Type": "application/json" } : {}),
          ...(version ? { "If-Match": `"${version}"` } : {})
        },
        ...(body !== undefined ? { body: JSON.stringify(body) } : {})
      });
      const payload = page as Envelope<T> | null;
      if (response.ok && payload && payload.data !== undefined) {
        return ok(payload.data);
      }
      return err(httpError(response.status, payload, failureMessage(response, payload)));
    } catch (e) {
      return err(e instanceof Error ? e : new Error(String(e)));
    }
  }
}

/** Problem detail plus every id the contract declares (code, trace, request, correlation), headers filling in for the body. */
function failureMessage(response: Response, payload: { detail?: string; code?: string; traceId?: string; requestId?: string; correlationId?: string } | null): string {
  const message = payload?.detail ?? `Request failed: HTTP ${response.status}`;
  const ids = [
    ["code", payload?.code],
    ["trace", payload?.traceId ?? response.headers.get("X-Trace-Id")],
    ["request", payload?.requestId ?? response.headers.get("X-Request-Id")],
    ["correlation", payload?.correlationId ?? response.headers.get("X-Correlation-Id")]
  ].filter(([, v]) => v).map(([k, v]) => `${k} ${v}`);
  return ids.length ? `${message} (${ids.join(", ")})` : message;
}
