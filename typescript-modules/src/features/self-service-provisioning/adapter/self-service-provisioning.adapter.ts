import { Result, ok, err } from "../../../shared/client-kernel/index";
import { newIdempotencyKey } from "../../../shared/utils.keys";

const CLUSTERS_PATH = "/api/v1/clusters";
const POSTURE_PATH = "/api/v1/clusters/posture";
const CLOUD_RESOURCES_PATH = "/api/v1/cloud-resources";
const RECONCILE_PATH = "/api/v1/cloud-resources/reconcile";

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

export class SelfServiceProvisioningHttpAdapter {
  constructor(private readonly baseUrl: string) {}

  public async listClusters(token: string): Promise<Result<readonly GKEClusterRecordModel[], Error>> {
    const res = await this.call<GKEClusterRecordModel[]>(token, "GET", CLUSTERS_PATH);
    return res.success ? ok(res.data ?? []) : res;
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

  private async call<T>(token: string, method: string, path: string, body?: unknown): Promise<Result<T, Error>> {
    try {
      const isMutation = method === "POST";
      const response = await fetch(`${this.baseUrl}${path}`, {
        method,
        headers: {
          ...buildAuthHeaders(token),
          ...(isMutation ? { "Idempotency-Key": newIdempotencyKey() } : {}),
          ...(body !== undefined ? { "Content-Type": "application/json" } : {})
        },
        ...(body !== undefined ? { body: JSON.stringify(body) } : {})
      });
      const payload = (await response.json().catch(() => null)) as Envelope<T> | null;
      if (response.ok && payload && payload.data !== undefined) {
        return ok(payload.data);
      }
      const message = payload?.detail ?? `Request failed: HTTP ${response.status}`;
      return err(new Error(payload?.traceId ? `${message} (trace ${payload.traceId})` : message));
    } catch (e) {
      return err(e instanceof Error ? e : new Error(String(e)));
    }
  }
}
