import { httpError } from "../../../shared/errors/problem";
import type { AllowedHostModel, CloudConnectionModel, CloudIdentityModel, ConnectionDetailsModel, StoredTokenModel, TrustSetupModel } from "../models/infrastructure-as-code.model";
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
  setup?: readonly string[];
}

export interface CreateIaCRequestInput {
  cloud: string;
  env: string;
  module: string;
  version: string;
  inputs: Record<string, string | number | boolean>;
}

export interface IaCFieldError {
  pointer: string;
  detail: string;
  rule?: string;
}

export class IaCProblemError extends Error {
  constructor(message: string, readonly fields: readonly IaCFieldError[]) {
    super(message);
  }
}

interface Envelope<T> {
  errors?: readonly IaCFieldError[];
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
      return err(new IaCProblemError(payload?.traceId ? `${message} (trace ${payload.traceId})` : message, payload?.errors ?? []));
    } catch (e) {
      return err(e instanceof Error ? e : new Error(String(e)));
    }
  }
}

const CONNECTIONS = "/api/v1/cloud-connections";
const SECRETS = "/api/v1/secrets";
const APPROVALS = "/api/v1/cloud-connection-approvals";
const HOSTS = "/api/v1/cloud-connector-hosts";

export class CloudConnectionHttpAdapter {
  constructor(private readonly baseUrl: string) {}

  public list(token: string): Promise<Result<{ items: readonly CloudConnectionModel[] }, Error>> {
    return this.call(token, "GET", CONNECTIONS);
  }

  public trustSetup(token: string): Promise<Result<{ providers: readonly TrustSetupModel[]; httpAllowedPrivateCidrs: readonly string[]; secretPathPrefix: string }, Error>> {
    return this.call(token, "GET", `${CONNECTIONS}/trust-setup`);
  }

  public create(token: string, body: Record<string, unknown>): Promise<Result<CloudConnectionModel, Error>> {
    return this.call(token, "POST", CONNECTIONS, body);
  }

  public update(token: string, c: CloudConnectionModel, body: Record<string, unknown>): Promise<Result<CloudConnectionModel, Error>> {
    return this.call(token, "PATCH", `${CONNECTIONS}/${encodeURIComponent(c.connectionId)}`, body, c.version);
  }

  public validate(token: string, connectionId: string): Promise<Result<CloudConnectionModel, Error>> {
    return this.call(token, "POST", `${CONNECTIONS}/${encodeURIComponent(connectionId)}/validate`);
  }

  public disconnect(token: string, c: CloudConnectionModel): Promise<Result<CloudConnectionModel, Error>> {
    return this.call(token, "DELETE", `${CONNECTIONS}/${encodeURIComponent(c.connectionId)}`, undefined, c.version);
  }

  public registerKey(token: string, keyUri: string): Promise<Result<unknown, Error>> {
    return this.call(token, "POST", `${SECRETS}/tenant-key`, { keyUri });
  }

  public async storeToken(token: string, prefix: string, value: string): Promise<Result<StoredTokenModel, Error>> {
    const path = `${prefix}${newIdempotencyKey().toLowerCase().replace(/[^a-z0-9-]/g, "-")}`;
    const res = await this.call<{ publicId: string }>(token, "POST", SECRETS, { path, value });
    return res.success ? ok({ path, publicId: res.data.publicId }) : res;
  }

  public revokeToken(token: string, publicId: string): Promise<Result<unknown, Error>> {
    return this.call(token, "POST", `${SECRETS}:revoke`, { publicId }, 1);
  }

  public async details(token: string, connectionId: string, region: string): Promise<Result<ConnectionDetailsModel, Error>> {
    const base = `${CONNECTIONS}/${encodeURIComponent(connectionId)}`;
    const [identity, regions, quotas, services] = await Promise.all([
      this.call<CloudIdentityModel & { readonly verified: boolean }>(token, "GET", `${base}/identity`),
      this.call<{ items: ConnectionDetailsModel["regions"] }>(token, "GET", `${base}/regions`),
      this.call<{ items: ConnectionDetailsModel["quotas"] }>(token, "GET", `${base}/quotas?region=${encodeURIComponent(region)}`),
      this.call<{ items: ConnectionDetailsModel["services"] }>(token, "GET", `${base}/services`)
    ]);
    const errors = [identity, regions, quotas, services].flatMap((r) => (r.success ? [] : [r.error.message]));
    return ok({
      connectionId,
      identity: identity.success && identity.data.verified ? identity.data : undefined,
      regions: regions.success ? regions.data.items : [],
      quotas: quotas.success ? quotas.data.items : [],
      services: services.success ? services.data.items : [],
      errors: [...new Set(errors)]
    });
  }

  public approvals(token: string): Promise<Result<{ items: readonly CloudConnectionModel[] }, Error>> {
    return this.call(token, "GET", APPROVALS);
  }

  public approve(token: string, c: CloudConnectionModel): Promise<Result<unknown, Error>> {
    return this.call(token, "POST", `${CONNECTIONS}/${encodeURIComponent(c.connectionId)}/approve`, { tenantId: c.tenantId }, c.version);
  }

  public hosts(token: string): Promise<Result<{ items: readonly AllowedHostModel[] }, Error>> {
    return this.call(token, "GET", HOSTS);
  }

  public addHost(token: string, host: string): Promise<Result<unknown, Error>> {
    return this.call(token, "POST", HOSTS, { host });
  }

  public removeHost(token: string, host: string): Promise<Result<unknown, Error>> {
    return this.call(token, "DELETE", `${HOSTS}/${encodeURIComponent(host)}`);
  }

  private async call<T>(token: string, method: string, path: string, body?: unknown, version?: number): Promise<Result<T, Error>> {
    try {
      const { response, body: page } = await fetchAllPages(`${this.baseUrl}${path}`, {
        method,
        headers: {
          ...buildAuthHeaders(token),
          ...(method !== "GET" ? { "Idempotency-Key": newIdempotencyKey() } : {}),
          ...(body !== undefined ? { "Content-Type": "application/json" } : {}),
          ...(version !== undefined ? { "If-Match": `"${version}"` } : {})
        },
        ...(body !== undefined ? { body: JSON.stringify(body) } : {})
      });
      const payload = page as Envelope<T> | null;
      if (response.ok && payload) return ok(payload.data as T);
      const message = payload?.detail ?? `Request failed: HTTP ${response.status}`;
      return err(httpError(response.status, payload, payload?.traceId ? `${message} (trace ${payload.traceId})` : message));
    } catch (e) {
      return err(e instanceof Error ? e : new Error(String(e)));
    }
  }
}
