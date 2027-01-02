import { Result, ok, err } from "../../../shared/client-kernel/index";
import { newIdempotencyKey } from "../../../shared/utils.keys";
import { fetchAllPages } from "../../../shared/utils.pages";

const ENV_PATH = "/v1/environments";
const ENV_PLAN_PATH = "/v1/environments:plan";
const ENV_CLASSES_PATH = "/v1/env-classes";
const ENV_TYPES_PATH = "/v1/env-types";
const FLOWS_PATH = "/v1/flows";
const PREVIEWS_PATH = "/v1/previews";
const PROJECTS_PATH = "/api/v1/projects";
const PROJECTS_INIT_PATH = "/api/v1/projects:initialize";

export type EnvironmentMode = "create" | "adopt";

export type EnvironmentState =
  | "REQUESTED"
  | "PENDING_APPROVAL"
  | "ADOPTING"
  | "ADOPTION_BLOCKED"
  | "PROVISIONING"
  | "READY"
  | "FAILED_NEEDS_HUMAN"
  | "TEARING_DOWN"
  | "RETIRING"
  | "RETIRED";

export type FlowKind = "promotion" | "shared-service" | "replication" | "read-only-data";

export type FlowState =
  | "PENDING_APPROVAL"
  | "DRY_RUN_SOAK"
  | "ACTIVE"
  | "EXPIRING_WARNED"
  | "REVOKED"
  | "EXPIRED";

export type OnboardingMode = "CREATE_NEW" | "ATTACH_EXISTING";

export interface EnvironmentClassModel {
  id: string;
  name: string;
  folder_id: string;
  allowed_regions: readonly string[];
  perimeter_id: string;
  data_policy: string;
  version: number;
}

export interface EnvironmentTypeModel {
  id: string;
  name: string;
  class_ref: string;
  promotion_from: readonly string[];
  gates: readonly string[];
  allow_emergency?: boolean;
  version: number;
}

export interface EnvironmentModel {
  env_uid: string;
  tenant_ref: string;
  app_ref: string;
  type_ref: string;
  class_ref: string;
  mode: EnvironmentMode;
  regions: readonly string[];
  project_ids: Record<string, string>;
  state: EnvironmentState;
  identities?: Record<string, string>;
  audit_findings?: readonly string[];
  posture_status?: string;
  version: number;
  created_at: string;
  updated_at: string;
}

export interface EnvironmentPlanModel {
  tenant_ref: string;
  app_ref: string;
  type_ref: string;
  class_ref: string;
  regions: readonly string[];
  project_ids: Record<string, string>;
  cost_band: string;
}

export interface CreateEnvironmentInput {
  tenant_ref: string;
  app_ref: string;
  type_ref: string;
  mode: EnvironmentMode;
  regions: readonly string[];
  requester?: string;
  data_classes?: readonly string[];
}

export interface CreatePreviewInput {
  tenant_ref: string;
  app_ref: string;
  pr_ref: string;
  type_ref: string;
  ttl_seconds: number;
}

export interface PreviewModel {
  id: string;
  env_uid: string;
  namespace?: string;
  reap_at: string;
  state: EnvironmentState;
}

export interface PostureReportModel {
  env_uid: string;
  passed: boolean;
  violations?: readonly string[];
  verified_at: string;
}

export interface TerraformDriftResultModel {
  stack: string;
  exit_code: number;
  drift_detected: boolean;
  security_relevant: boolean;
  action_required: string;
  findings?: readonly string[];
}

export interface CrossEnvFlowModel {
  id: string;
  tenant_ref?: string;
  source_env: string;
  target_env: string;
  kind: FlowKind;
  services: readonly string[];
  methods: readonly string[];
  identities: readonly string[];
  direction: string;
  state: FlowState;
  expires_at: string;
}

export interface CreateFlowInput {
  source_env: string;
  target_env: string;
  kind: FlowKind;
  services: readonly string[];
  methods: readonly string[];
  identities: readonly string[];
  direction: string;
  ttl_seconds: number;
}

export interface TenantProjectModel {
  id: string;
  publicId: string;
  tenantId: string;
  gcpProjectId: string;
  mode: OnboardingMode;
  status: string;
  enabledApis: readonly string[];
  createdAt: string;
}

export interface InitializeProjectInput {
  tenantId: string;
  gcpProjectId: string;
  parentResource?: string;
  billingAccountId?: string;
  mode: OnboardingMode;
}

interface Envelope<T> {
  data?: T;
  title?: string;
  code?: string;
  detail?: string;
  traceId?: string;
  requestId?: string;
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

export function extractTenantFromToken(token: string): string {
  try {
    const part = token.split(".")[1] ?? "";
    const claims = JSON.parse(atob(part.replaceAll("-", "+").replaceAll("_", "/"))) as { tenantId?: string };
    return claims.tenantId ?? "";
  } catch {
    return "";
  }
}

export interface PreviewEdgeSettings {
  dnsProjectId: string;
  dnsZone: string;
  iapBackendService: string;
}

export class EnvironmentManagementHttpAdapter {
  constructor(private readonly baseUrl: string) {}

  public async listEnvironments(token: string): Promise<Result<readonly EnvironmentModel[], Error>> {
    const res = await this.call<EnvironmentModel[]>(token, "GET", ENV_PATH);
    return res.success ? ok(res.data ?? []) : res;
  }

  public async listEnvClasses(token: string): Promise<Result<readonly EnvironmentClassModel[], Error>> {
    const res = await this.call<EnvironmentClassModel[]>(token, "GET", ENV_CLASSES_PATH);
    return res.success ? ok((res.data ?? []).map((c) => ({ ...c, allowed_regions: c.allowed_regions ?? [] }))) : res;
  }

  public async listEnvTypes(token: string): Promise<Result<readonly EnvironmentTypeModel[], Error>> {
    const res = await this.call<EnvironmentTypeModel[]>(token, "GET", ENV_TYPES_PATH);
    return res.success ? ok(res.data ?? []) : res;
  }

  public planEnvironment(token: string, input: CreateEnvironmentInput): Promise<Result<EnvironmentPlanModel, Error>> {
    return this.call<EnvironmentPlanModel>(token, "POST", ENV_PLAN_PATH, input);
  }

  public createEnvironment(token: string, input: CreateEnvironmentInput): Promise<Result<EnvironmentModel, Error>> {
    return this.call<EnvironmentModel>(token, "POST", ENV_PATH, input);
  }

  public createPreview(token: string, input: CreatePreviewInput): Promise<Result<PreviewModel, Error>> {
    return this.call<PreviewModel>(token, "POST", PREVIEWS_PATH, input);
  }

  public verifyPosture(token: string, envUid: string): Promise<Result<PostureReportModel, Error>> {
    return this.call<PostureReportModel>(token, "POST", `${ENV_PATH}/${encodeURIComponent(envUid)}:verify`);
  }

  public scanDrift(token: string, envUid: string): Promise<Result<TerraformDriftResultModel, Error>> {
    return this.call<TerraformDriftResultModel>(token, "POST", `${ENV_PATH}/${encodeURIComponent(envUid)}:drift`);
  }

  public retireEnvironment(token: string, envUid: string, retentionDecision: string, reason?: string): Promise<Result<EnvironmentModel, Error>> {
    return this.call<EnvironmentModel>(token, "POST", `${ENV_PATH}/${encodeURIComponent(envUid)}:retire`, {
      retention_decision: retentionDecision,
      ...(reason ? { reason } : {})
    });
  }

  public async listFlows(token: string, env = ""): Promise<Result<readonly CrossEnvFlowModel[], Error>> {
    const path = env ? `${FLOWS_PATH}?env=${encodeURIComponent(env)}` : FLOWS_PATH;
    const res = await this.call<CrossEnvFlowModel[]>(token, "GET", path);
    return res.success ? ok(res.data ?? []) : res;
  }

  public createFlow(token: string, input: CreateFlowInput): Promise<Result<CrossEnvFlowModel, Error>> {
    return this.call<CrossEnvFlowModel>(token, "POST", FLOWS_PATH, input);
  }

  public approveFlow(token: string, flowId: string, approver: string): Promise<Result<CrossEnvFlowModel, Error>> {
    return this.call<CrossEnvFlowModel>(token, "POST", `${FLOWS_PATH}/${encodeURIComponent(flowId)}:approve`, { approver });
  }

  public revokeFlow(token: string, flowId: string): Promise<Result<CrossEnvFlowModel, Error>> {
    return this.call<CrossEnvFlowModel>(token, "POST", `${FLOWS_PATH}/${encodeURIComponent(flowId)}:revoke`);
  }

  public async listProjects(token: string, tenantId = ""): Promise<Result<readonly TenantProjectModel[], Error>> {
    const resolvedTenant = tenantId || extractTenantFromToken(token);
    const path = resolvedTenant ? `${PROJECTS_PATH}?tenantId=${encodeURIComponent(resolvedTenant)}` : PROJECTS_PATH;
    const res = await this.call<{ items?: TenantProjectModel[] } | TenantProjectModel[]>(token, "GET", path);
    if (!res.success) return res;
    if (Array.isArray(res.data)) return ok(res.data);
    return ok(res.data.items ?? []);
  }

  public initializeProject(token: string, input: InitializeProjectInput): Promise<Result<TenantProjectModel, Error>> {
    return this.call<TenantProjectModel>(token, "POST", PROJECTS_INIT_PATH, input);
  }

  public getPreviewEdgeSettings(token: string): Promise<Result<PreviewEdgeSettings, Error>> {
    return this.call<PreviewEdgeSettings>(token, "GET", "/v1/preview-edge-settings");
  }

  public savePreviewEdgeSettings(token: string, settings: PreviewEdgeSettings): Promise<Result<PreviewEdgeSettings, Error>> {
    return this.call<PreviewEdgeSettings>(token, "PUT", "/v1/preview-edge-settings", settings);
  }

  private async call<T>(token: string, method: string, path: string, body?: unknown): Promise<Result<T, Error>> {
    try {
      const isMutation = method === "POST" || method === "PATCH" || method === "PUT";
      const { response, body: page } = await fetchAllPages(`${this.baseUrl}${path}`, {
        method,
        headers: {
          ...buildAuthHeaders(token),
          ...(isMutation ? { "Idempotency-Key": newIdempotencyKey() } : {}),
          ...(body !== undefined ? { "Content-Type": "application/json" } : {})
        },
        ...(body !== undefined ? { body: JSON.stringify(body) } : {})
      });
      const payload = page as Envelope<T> | null;
      if (response.ok && payload && payload.data !== undefined) {
        return ok(payload.data);
      }
      const baseDetail = payload?.detail ?? `Request failed: HTTP ${response.status}`;
      const titled = payload?.title && payload.detail ? `${payload.title}: ${baseDetail}` : baseDetail;
      const tags = [
        `HTTP ${response.status}`,
        payload?.code ? `Code: ${payload.code}` : "",
        payload?.traceId ? `Trace: ${payload.traceId}` : "",
        payload?.requestId ? `Request: ${payload.requestId}` : ""
      ].filter(Boolean).join(" · ");
      return err(new Error(tags ? `${titled} (${tags})` : titled));
    } catch (e) {
      return err(e instanceof Error ? e : new Error(String(e)));
    }
  }
}
