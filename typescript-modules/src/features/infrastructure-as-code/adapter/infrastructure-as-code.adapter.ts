import { Result, ok, err } from "../../../shared/client-kernel/index";
import { newIdempotencyKey } from "../../../shared/utils.keys";
import { fetchAllPages } from "../../../shared/utils.pages";

const BASE = "/api/v1/iac";

export interface IaCInputSpec {
  Name: string;
  Type: string;
  Required: boolean;
  Enum?: readonly string[];
}

export interface IaCSizeClass {
  Name: string;
  Prices: Record<string, number>;
}

export interface IaCModuleModel {
  name: string;
  version: string;
  status: string;
  stackKind: string;
  dataBearing: boolean;
  spotTolerant: boolean;
  clouds: readonly string[];
  allowedTypes: readonly string[];
  inputs: readonly IaCInputSpec[];
  sizeClasses: readonly IaCSizeClass[];
}

export interface IaCPlanSummary {
  hash: string;
  add: number;
  change: number;
  destroy: number;
  replace: number;
}

export interface IaCPolicyResult {
  pass: boolean;
  violations: readonly { rule: string; address: string; detail: string }[];
  dataDestructive: boolean;
  iamChange: boolean;
}

export interface IaCCostResult {
  monthlyDelta: number;
  projected: number;
  budget: number;
  headroom: number;
  overThreshold: boolean;
  overBudget: boolean;
  egressFlagged: boolean;
  egressMonthly: number;
  suggestions: readonly string[];
  assumptions: readonly string[];
}

export interface IaCPlanPreviewModel {
  plan: IaCPlanSummary;
  policy: IaCPolicyResult;
  cost: IaCCostResult;
  changeClass: string;
  requiredApprovals: readonly string[];
}

export interface IaCRunModel {
  id: string;
  tenantId: string;
  requesterId: string;
  cloud: string;
  env: string;
  envClass: string;
  module: string;
  moduleVersion: string;
  stackKind: string;
  stackKey: string;
  operation: string;
  resourceId?: string;
  status: string;
  planHash?: string;
  plan: IaCPlanSummary;
  policy: IaCPolicyResult;
  cost: IaCCostResult;
  changeClass: string;
  requiredApprovals: readonly string[];
  version: number;
  createdAt: string;
  updatedAt: string;
}

export interface IaCResourceModel {
  id: string;
  tenantId: string;
  stackKey: string;
  cloud: string;
  env: string;
  module: string;
  moduleVersion: string;
  dataBearing: boolean;
  monthlyUsd: number;
  status: string;
  lastRunId: string;
  version: number;
  updatedAt: string;
}

export interface IaCCostSummaryModel {
  tenantId: string;
  budgetUsd: number;
  estimatedMonthlyUsd: number;
  headroomUsd: number;
  warnAtUsd: number;
  warning: boolean;
  perCloud: Record<string, number>;
  actualMonthlyUsd: number | null;
}

export interface IaCSavingsModel {
  id: string;
  resourceId: string;
  kind: string;
  estimatedMonthlySaving: number;
  status: string;
  runId?: string;
}

export interface IaCDriftFindingModel {
  id: string;
  stackKey: string;
  kind: string;
  address: string;
  writer: string;
  securityRelevant: boolean;
  treatment: string;
  status: string;
  resolution?: string;
}

export interface IaCSettingsModel {
  tenantId: string;
  budgetUsd: number;
  changeThresholdUsd: number;
  updatedBy: string;
  updatedAt: string;
  version: number;
}

export interface CreateIaCRequestInput {
  cloud: string;
  env: string;
  module: string;
  version: string;
  inputs: Record<string, string | number | boolean>;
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

export class InfrastructureAsCodeHttpAdapter {
  constructor(private readonly baseUrl: string) {}

  public async listModules(token: string): Promise<Result<readonly IaCModuleModel[], Error>> {
    const res = await this.call<IaCModuleModel[]>(token, "GET", "/modules");
    return res.success ? ok(res.data ?? []) : res;
  }

  public planPreview(token: string, input: CreateIaCRequestInput): Promise<Result<IaCPlanPreviewModel, Error>> {
    return this.call<IaCPlanPreviewModel>(token, "POST", "/requests:plan", input);
  }

  public createRun(token: string, input: CreateIaCRequestInput): Promise<Result<IaCRunModel, Error>> {
    return this.call<IaCRunModel>(token, "POST", "/requests", input);
  }

  public async listRuns(token: string, status = ""): Promise<Result<readonly IaCRunModel[], Error>> {
    const path = status ? `/runs?status=${encodeURIComponent(status)}` : "/runs";
    const res = await this.call<IaCRunModel[]>(token, "GET", path);
    return res.success ? ok(res.data ?? []) : res;
  }

  public approveRun(token: string, runId: string, planHash: string): Promise<Result<IaCRunModel, Error>> {
    return this.call<IaCRunModel>(token, "POST", `/runs/${encodeURIComponent(runId)}:approve`, { planHash });
  }

  public cancelRun(token: string, runId: string, reason: string): Promise<Result<IaCRunModel, Error>> {
    return this.call<IaCRunModel>(token, "POST", `/runs/${encodeURIComponent(runId)}:cancel`, { reason });
  }

  public async listResources(token: string): Promise<Result<readonly IaCResourceModel[], Error>> {
    const res = await this.call<IaCResourceModel[]>(token, "GET", "/resources");
    return res.success ? ok(res.data ?? []) : res;
  }

  public deleteResource(token: string, resourceId: string, version: number, retentionDecision: "retain-snapshot" | "delete-confirmed"): Promise<Result<IaCRunModel, Error>> {
    return this.call<IaCRunModel>(token, "DELETE", `/resources/${encodeURIComponent(resourceId)}`, { retentionDecision }, version);
  }

  public getCostSummary(token: string): Promise<Result<IaCCostSummaryModel, Error>> {
    return this.call<IaCCostSummaryModel>(token, "GET", "/cost");
  }

  public async listSavings(token: string): Promise<Result<readonly IaCSavingsModel[], Error>> {
    const res = await this.call<IaCSavingsModel[]>(token, "GET", "/savings");
    return res.success ? ok(res.data ?? []) : res;
  }

  public acceptSavings(token: string, savingsId: string): Promise<Result<IaCRunModel, Error>> {
    return this.call<IaCRunModel>(token, "POST", `/savings/${encodeURIComponent(savingsId)}:accept`);
  }

  public async listDrift(token: string): Promise<Result<readonly IaCDriftFindingModel[], Error>> {
    const res = await this.call<IaCDriftFindingModel[]>(token, "GET", "/drift");
    return res.success ? ok(res.data ?? []) : res;
  }

  public resolveDrift(token: string, driftId: string, action: "codify" | "revert" | "import"): Promise<Result<IaCDriftFindingModel, Error>> {
    return this.call<IaCDriftFindingModel>(token, "POST", `/drift/${encodeURIComponent(driftId)}:resolve`, { action });
  }

  public getSettings(token: string): Promise<Result<IaCSettingsModel, Error>> {
    return this.call<IaCSettingsModel>(token, "GET", "/settings");
  }

  public putSettings(token: string, version: number, budgetUsd: number, changeThresholdUsd: number): Promise<Result<IaCSettingsModel, Error>> {
    return this.call<IaCSettingsModel>(token, "PUT", "/settings", { budgetUsd, changeThresholdUsd }, version);
  }

  private async call<T>(
    token: string,
    method: string,
    path: string,
    body?: unknown,
    version?: number
  ): Promise<Result<T, Error>> {
    try {
      const isMutation = method !== "GET";
      const { response, body: page } = await fetchAllPages(`${this.baseUrl}${BASE}${path}`, {
        method,
        headers: {
          ...buildAuthHeaders(token),
          ...(isMutation ? { "Idempotency-Key": newIdempotencyKey() } : {}),
          ...(body !== undefined ? { "Content-Type": "application/json" } : {}),
          ...(version !== undefined ? { "If-Match": `"${version}"` } : {})
        },
        ...(body !== undefined ? { body: JSON.stringify(body) } : {})
      });
      const payload = page as Envelope<T> | null;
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
