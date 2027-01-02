import { httpError } from "../../../shared/errors/problem";
import { Result, ok, err } from "../../../shared/client-kernel/index";
import { newIdempotencyKey } from "../../../shared/utils.keys";
import { fetchAllPages } from "../../../shared/utils.pages";

const WORKLOADS_PATH = "/api/v1/workloads";
const TIMELINE_PATH = "/api/v1/workloads/timeline";

export type WorkloadStatus =
  | "SUBMITTED"
  | "VALIDATED"
  | "ADMITTED"
  | "PROVISIONING"
  | "ACTIVE"
  | "OBSERVED_READY"
  | "DEGRADED"
  | "REJECTED"
  | "DECOMMISSIONING"
  | "DECOMMISSIONED";

export type DeploymentStrategy = "RollingUpdate" | "Recreate" | "Canary";

export type IncidentTier = "TIER_0" | "TIER_1" | "TIER_2" | "TIER_3";

export interface WorkloadProvisionInput {
  id: string;
  tenantId: string;
  serviceId: string;
  namespace: string;
  workloadName: string;
  image: string;
  imagePullPolicy?: "IfNotPresent" | "Always" | "Never";
  cpuRequest: string;
  cpuLimit: string;
  memoryRequest: string;
  memoryLimit: string;
  replicas: number;
  strategy?: DeploymentStrategy;
  idempotencyKey: string;
  onCallPager?: string;
  runbookUrl?: string;
  incidentTier?: IncidentTier;
  costCenter?: string;
}

export interface WorkloadProvisionRecordModel {
  id: string;
  publicId: string;
  tenantId: string;
  serviceId: string;
  namespace: string;
  workloadName: string;
  cpuRequest: string;
  cpuLimit: string;
  memoryRequest: string;
  memoryLimit: string;
  replicas: number;
  strategy: DeploymentStrategy;
  status: WorkloadStatus;
  incidentTier: IncidentTier;
  version: number;
  createdAt: string;
  updatedAt: string;
}

export interface AdmissionReportModel {
  admitted: boolean;
  violations?: readonly { rule: string; message: string }[];
}

export interface ManifestBundleModel {
  namespaceYaml: string;
  resourceQuotaYaml: string;
  limitRangeYaml: string;
  networkPolicyYaml: string;
  deploymentYaml: string;
  pdbYaml?: string;
  rolloutYaml?: string;
}

export interface WorkloadProvisionResultModel {
  provision: WorkloadProvisionRecordModel;
  injectedSecurityContext: boolean;
  injectedProbes: boolean;
  pdbCreated: boolean;
  manifests: ManifestBundleModel;
  admission: AdmissionReportModel;
  message: string;
}

export interface IncidentTimelineEventModel {
  id: string;
  tenantId: string;
  workloadId: string;
  eventType: string;
  description: string;
  actor: string;
  metadata?: Record<string, string>;
  createdAt: string;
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

export function extractWorkloadDefaults(token: string): { tenantId: string; actor: string } {
  try {
    const part = token.split(".")[1] ?? "";
    const claims = JSON.parse(atob(part.replaceAll("-", "+").replaceAll("_", "/"))) as { tenantId?: string; sub?: string; subjectId?: string };
    return {
      tenantId: claims.tenantId ?? "",
      actor: claims.subjectId ?? claims.sub ?? ""
    };
  } catch {
    return { tenantId: "", actor: "" };
  }
}

export class KubernetesWorkloadProvisioningHttpAdapter {
  constructor(private readonly baseUrl: string) {}

  public provisionWorkload(token: string, input: WorkloadProvisionInput): Promise<Result<WorkloadProvisionResultModel, Error>> {
    return this.call<WorkloadProvisionResultModel>(token, "POST", WORKLOADS_PATH, input, input.idempotencyKey);
  }

  public getWorkload(token: string, workloadId: string): Promise<Result<WorkloadProvisionRecordModel, Error>> {
    return this.call<WorkloadProvisionRecordModel>(token, "GET", `${WORKLOADS_PATH}/${encodeURIComponent(workloadId)}`);
  }

  public async listWorkloads(token: string): Promise<Result<readonly WorkloadProvisionRecordModel[], Error>> {
    const res = await this.call<WorkloadProvisionRecordModel[]>(token, "GET", WORKLOADS_PATH);
    return res.success ? ok(res.data ?? []) : res;
  }

  public async listTimelineEvents(token: string, workloadId = ""): Promise<Result<readonly IncidentTimelineEventModel[], Error>> {
    const path = workloadId ? `${TIMELINE_PATH}?workloadId=${encodeURIComponent(workloadId)}` : TIMELINE_PATH;
    const res = await this.call<IncidentTimelineEventModel[]>(token, "GET", path);
    return res.success ? ok(res.data ?? []) : res;
  }

  public recordTimelineEvent(token: string, event: IncidentTimelineEventModel): Promise<Result<IncidentTimelineEventModel, Error>> {
    return this.call<IncidentTimelineEventModel>(token, "POST", TIMELINE_PATH, event);
  }

  private async call<T>(
    token: string,
    method: string,
    path: string,
    body?: unknown,
    idempotencyKey?: string
  ): Promise<Result<T, Error>> {
    try {
      const isMutation = method === "POST";
      const { response, body: page } = await fetchAllPages(`${this.baseUrl}${path}`, {
        method,
        headers: {
          ...buildAuthHeaders(token),
          ...(isMutation ? { "Idempotency-Key": idempotencyKey ?? newIdempotencyKey() } : {}),
          ...(body !== undefined ? { "Content-Type": "application/json" } : {})
        },
        ...(body !== undefined ? { body: JSON.stringify(body) } : {})
      });
      const payload = page as Envelope<T> | null;
      if (response.ok && payload && payload.data !== undefined) {
        return ok(payload.data);
      }
      const message = payload?.detail ?? `Request failed: HTTP ${response.status}`;
      return err(httpError(response.status, payload, payload?.traceId ? `${message} (trace ${payload.traceId})` : message));
    } catch (e) {
      return err(e instanceof Error ? e : new Error(String(e)));
    }
  }
}
