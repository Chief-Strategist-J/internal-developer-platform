import { httpError } from "../../../shared/errors/problem";
import { Result, ok, err } from "../../../shared/client-kernel/index";
import { newIdempotencyKey } from "../../../shared/utils.keys";
import { fetchAllPages } from "../../../shared/utils.pages";

const PLANS_PATH = "/api/v1/dr/plans";
const INCIDENTS_DECLARE_PATH = "/api/v1/dr/incidents:declare";
const INCIDENTS_PREFIX = "/api/v1/dr/incidents/";
const FAILOVERS_PATH = "/api/v1/dr/failovers";
const FAILBACKS_PATH = "/api/v1/dr/failbacks";
const DATASETS_PREFIX = "/api/v1/dr/datasets/";
const DRILLS_PATH = "/api/v1/dr/drills";
const RESTORES_PATH = "/api/v1/dr/restores";
const BREAKGLASS_PATH = "/api/v1/dr/breakglass:activate";

export type DRTopology = "ACTIVE_ACTIVE" | "WARM_STANDBY" | "PILOT_LIGHT" | "RESTORE_TO_NEW";
export type DRDataStoreType = "CLOUD_SQL" | "ALLOYDB" | "SPANNER" | "SELF_MANAGED";
export type DRSecretSyncSource = "GOOGLE_SECRET_MANAGER" | "VAULT_REPLICATED";
export type DisasterScope = "ZONE" | "REGION" | "PROVIDER_GLOBAL" | "DATA_CORRUPTION" | "SECURITY_COMPROMISE";
export type FailoverMode = "SWITCHOVER" | "FAILOVER";

export interface DRPlanModel {
  id: string;
  publicId: string;
  tenantId: string;
  planName: string;
  incidentTier: string;
  primaryRegion: string;
  drRegion: string;
  topology: DRTopology;
  targetRtoSeconds: number;
  targetRpoSeconds: number;
  status: string;
  dataStoreType: DRDataStoreType;
  secretSyncSource: DRSecretSyncSource;
  primaryClusterId: string;
  drClusterId: string;
  lastDrillResult?: string;
  version: number;
  createdAt: string;
  updatedAt: string;
}

export interface CreateDRPlanInput {
  tenantId?: string;
  source?: string;
  externalId?: string;
  correlationId?: string;
  planName: string;
  incidentTier: "TIER_0" | "TIER_1" | "TIER_2";
  primaryRegion: string;
  drRegion: string;
  topology: DRTopology;
  targetRtoSeconds: number;
  targetRpoSeconds: number;
  dataStoreType: DRDataStoreType;
  secretSyncSource: DRSecretSyncSource;
  primaryClusterId: string;
  drClusterId: string;
  idempotencyKey?: string;
}

export interface ReadinessCheckResultModel {
  planId: string;
  overallStatus: string;
  probeTimestamp: string;
  dependencyProbes: readonly { dependencyName: string; status: string; message: string; latencyMs: number }[];
}

export interface LiveRPOResultModel {
  planId: string;
  planName: string;
  dataStoreType: string;
  primaryRegion: string;
  drRegion: string;
  currentLagSecs: number;
  targetRpoSecs: number;
  withinSla: boolean;
  checkedAt: string;
}

export interface DRIncidentModel {
  id: string;
  publicId: string;
  tenantId: string;
  planId: string;
  scope: DisasterScope;
  declaredBy: string;
  secondApprover?: string;
  state: string;
  createdAt: string;
}

export interface DRFailoverOperationModel {
  id: string;
  publicId: string;
  planId: string;
  incidentId: string;
  mode: FailoverMode;
  initiator: string;
  approver?: string;
  state: string;
  projectedRpo: number;
  measuredRto: number;
}

export interface DrillRunModel {
  id: string;
  publicId: string;
  planId: string;
  scope: string;
  measuredRtoSecs: number;
  measuredRpoSecs: number;
  passed: boolean;
  evidenceBundleId: string;
  executedAt: string;
}

export interface FencingEpochModel {
  datasetId: string;
  authority: string;
  epoch: number;
  fencedAt: string;
}

export interface BreakglassGrantModel {
  id: string;
  publicId: string;
  requester: string;
  approver: string;
  role: string;
  expiresAt: string;
  active: boolean;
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

export class DisasterRecoveryHttpAdapter {
  constructor(private readonly baseUrl: string) {}

  public async listPlans(token: string): Promise<Result<readonly DRPlanModel[], Error>> {
    const res = await this.call<DRPlanModel[]>(token, "GET", PLANS_PATH);
    return res.success ? ok(res.data ?? []) : res;
  }

  public createPlan(token: string, input: CreateDRPlanInput): Promise<Result<DRPlanModel, Error>> {
    const idempotencyKey = input.idempotencyKey || newIdempotencyKey();
    return this.call<DRPlanModel>(token, "POST", PLANS_PATH, { ...input, idempotencyKey }, idempotencyKey);
  }

  public checkReadiness(token: string, planId: string): Promise<Result<ReadinessCheckResultModel, Error>> {
    return this.call<ReadinessCheckResultModel>(token, "POST", `${PLANS_PATH}/${encodeURIComponent(planId)}:checkReadiness`);
  }

  public getLiveRpo(token: string, planId: string): Promise<Result<LiveRPOResultModel, Error>> {
    return this.call<LiveRPOResultModel>(token, "GET", `${PLANS_PATH}/${encodeURIComponent(planId)}/rpo`);
  }

  public declareIncident(
    token: string,
    input: { planId: string; scope: DisasterScope; declarer: string; evidenceLinks: readonly string[] }
  ): Promise<Result<DRIncidentModel, Error>> {
    return this.call<DRIncidentModel>(token, "POST", INCIDENTS_DECLARE_PATH, input);
  }

  public approveIncident(token: string, incidentId: string, approver: string): Promise<Result<DRIncidentModel, Error>> {
    return this.call<DRIncidentModel>(token, "POST", `${INCIDENTS_PREFIX}${encodeURIComponent(incidentId)}:approve`, { approver });
  }

  public initiateFailover(
    token: string,
    input: { planId: string; incidentId: string; mode: FailoverMode; initiator: string }
  ): Promise<Result<DRFailoverOperationModel, Error>> {
    return this.call<DRFailoverOperationModel>(token, "POST", FAILOVERS_PATH, input);
  }

  public approveFailover(token: string, operationId: string, approver: string): Promise<Result<DRFailoverOperationModel, Error>> {
    return this.call<DRFailoverOperationModel>(token, "POST", `${FAILOVERS_PATH}/${encodeURIComponent(operationId)}:approve`, { approver });
  }

  public executeFailback(
    token: string,
    input: { planId: string; initiator: string; approver: string; divergence: number; reverseLag: number }
  ): Promise<Result<unknown, Error>> {
    return this.call<unknown>(token, "POST", FAILBACKS_PATH, input);
  }

  public runDrill(
    token: string,
    input: { planId: string; scope: string; initiator: string; syntheticOnly: boolean }
  ): Promise<Result<DrillRunModel, Error>> {
    return this.call<DrillRunModel>(token, "POST", DRILLS_PATH, input);
  }

  public fenceDataset(token: string, datasetId: string, authority: string, actor: string): Promise<Result<FencingEpochModel, Error>> {
    return this.call<FencingEpochModel>(token, "POST", `${DATASETS_PREFIX}${encodeURIComponent(datasetId)}:fence`, { authority, actor });
  }

  public initiateRestore(
    token: string,
    input: { planId: string; backupId: string; targetCluster: string; namespace: string; conflictPolicy: string; initiator: string }
  ): Promise<Result<unknown, Error>> {
    return this.call<unknown>(token, "POST", RESTORES_PATH, input);
  }

  public activateBreakglass(
    token: string,
    input: { requester: string; approver: string; durationMins: number; justification: string }
  ): Promise<Result<BreakglassGrantModel, Error>> {
    return this.call<BreakglassGrantModel>(token, "POST", BREAKGLASS_PATH, input);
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
