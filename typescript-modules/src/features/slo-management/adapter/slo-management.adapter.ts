import { httpError } from "../../../shared/errors/problem";
import { Result, ok, err } from "../../../shared/client-kernel/index";
import { newIdempotencyKey } from "../../../shared/utils.keys";

const BASE = "/api/v1/slo-management";

export type SLIKind = "AVAILABILITY" | "LATENCY";
export type SLOStatus = "DRAFT" | "ACTIVE" | "FROZEN" | "RETIRED";
export type FreezeMode = "ENFORCE" | "AUDIT_ONLY";
export type CRDFamily = "SLOTH" | "PYRRA";
export type DeploymentType = "FEATURE" | "RELIABILITY" | "HOTFIX" | "BUGFIX" | "ROLLBACK";

export interface CreateSLORequestDTO {
  tenantId?: string;
  serviceName: string;
  namespace: string;
  ownerGroup: string;
  name: string;
  sliKind: SLIKind;
  targetPpm: number;
  windowDays: number;
  goodEventsQuery: string;
  totalEventsQuery: string;
  latencyThresholdMs: number;
  minTrafficFloor: number;
  minAbsoluteErrorCount: number;
  freezeMode: FreezeMode;
  crdFamily: CRDFamily;
}

export interface SLODefinitionResponseDTO {
  id: string;
  publicId: string;
  tenantId: string;
  serviceName: string;
  namespace: string;
  ownerGroup: string;
  name: string;
  sliKind: SLIKind;
  targetPpm: number;
  windowDays: number;
  goodEventsQuery: string;
  totalEventsQuery: string;
  latencyThresholdMs: number;
  minTrafficFloor: number;
  minAbsoluteErrorCount: number;
  freezeMode: FreezeMode;
  crdFamily: CRDFamily;
  status: SLOStatus;
  version: number;
  createdAt: string;
  updatedAt: string;
  description?: string;
}

export interface SLOSpecPatchDTO {
  targetPpm?: number;
  windowDays?: number;
  description?: string;
}

export interface SLOEvaluationHistoryItemDTO {
  evaluationId: string;
  serviceName: string;
  totalRequests: string;
  consumedErrors: string;
  allowableErrors: string;
  sliPpm: number;
  remainingBudgetPpm: number;
  lowVolumeDeferred: boolean;
  budgetState: string;
  burnClassification: string;
  evaluatedAt: string;
}

export interface SLOEvaluationHistoryPage {
  items: readonly SLOEvaluationHistoryItemDTO[];
  nextCursor: string;
  hasMore: boolean;
}

export interface SLOEvaluationResponseDTO {
  id: string;
  publicId: string;
  tenantId: string;
  sloId: string;
  serviceName: string;
  totalRequests: number;
  consumedErrors: number;
  allowableErrors: number;
  sliPpm: number;
  remainingBudgetPpm: number;
  lowVolumeDeferred: boolean;
  budgetState: string;
  burnClassification: string;
  evaluatedAt: string;
}

export interface CRDExportResponseDTO {
  sloId: string;
  crdFamily: CRDFamily;
  manifest: string;
}

export interface EnforceBudgetGateRequestDTO {
  tenantId?: string;
  serviceName: string;
  deploymentType: DeploymentType;
  deploymentId: string;
  overrideToken?: string;
}

export interface BudgetGateDecisionDTO {
  allowed: boolean;
  freezeActive: boolean;
  freezeMode: FreezeMode;
  reasonCode: string;
  reason: string;
  remainingBudgetPpm: number;
  sloId: string;
  overrideConsumed: boolean;
}

export interface CreateOverrideRequestDTO {
  tenantId?: string;
  sloId: string;
  justification: string;
  ttlSeconds: number;
}

export interface OverrideResponseDTO {
  id: string;
  publicId: string;
  tenantId: string;
  sloId: string;
  serviceName: string;
  approverRole: string;
  expiresAt: string;
  consumedAt?: string;
  status: string;
  rawToken?: string;
  version: number;
  createdAt: string;
}

export interface ScorecardEntryDTO {
  sloId: string;
  serviceName: string;
  sloName: string;
  targetPpm: number;
  achievedSliPpm: number;
  remainingBudgetPpm: number;
  rating: string;
  reliabilitySprintRequired: boolean;
}

export interface MonthlyScorecardResponseDTO {
  id: string;
  publicId: string;
  tenantId: string;
  periodMonth: string;
  serviceCount: number;
  metCount: number;
  breachedCount: number;
  entries: readonly ScorecardEntryDTO[];
  generatedAt: string;
}

export interface SLOPage {
  items: readonly SLODefinitionResponseDTO[];
  nextCursor: string;
}

export interface ScorecardPage {
  items: readonly MonthlyScorecardResponseDTO[];
  nextCursor: string;
}

interface Envelope<T> {
  data?: T;
  code?: string;
  detail?: string;
  traceId?: string;
  errors?: ReadonlyArray<{ pointer?: string; detail?: string }>;
  meta?: { page?: { nextCursor?: string; hasMore?: boolean } };
}

function decodeTenantFromJwt(token: string): string {
  try {
    const part = token.split(".")[1];
    if (!part) return "";
    const claims = JSON.parse(atob(part.replaceAll("-", "+").replaceAll("_", "/"))) as { tenantId?: string };
    return claims.tenantId ?? "";
  } catch {
    return "";
  }
}

export class SloManagementHttpAdapter {
  constructor(private readonly baseUrl: string) {}

  public async listSLOs(
    token: string,
    filter: { serviceName?: string; status?: string; cursor?: string; tenantId?: string } = {}
  ): Promise<Result<SLOPage, Error>> {
    const tenantId = filter.tenantId || decodeTenantFromJwt(token);
    const params = new URLSearchParams();
    if (tenantId) params.set("tenantId", tenantId);
    if (filter.serviceName) params.set("serviceName", filter.serviceName);
    if (filter.status) params.set("status", filter.status);
    if (filter.cursor) params.set("cursor", filter.cursor);
    const query = params.toString();
    const res = await this.call<SLODefinitionResponseDTO[]>("GET", `${BASE}/slos${query ? `?${query}` : ""}`, token, tenantId);
    if (!res.success) return res;
    return ok({ items: res.data.data ?? [], nextCursor: res.data.meta?.page?.nextCursor ?? "" });
  }

  public async createSLO(token: string, dto: CreateSLORequestDTO): Promise<Result<SLODefinitionResponseDTO, Error>> {
    const tenantId = dto.tenantId || decodeTenantFromJwt(token);
    const res = await this.call<SLODefinitionResponseDTO>("POST", `${BASE}/slos`, token, tenantId, { ...dto, tenantId });
    if (!res.success) return res;
    return res.data.data ? ok(res.data.data) : err(new Error("Missing SLO definition in response"));
  }

  public async patchSLO(
    token: string,
    sloId: string,
    patch: SLOSpecPatchDTO,
    version: number
  ): Promise<Result<SLODefinitionResponseDTO, Error>> {
    const body: SLOSpecPatchDTO = {
      ...(patch.targetPpm !== undefined ? { targetPpm: patch.targetPpm } : {}),
      ...(patch.windowDays !== undefined ? { windowDays: patch.windowDays } : {}),
      ...(patch.description !== undefined ? { description: patch.description } : {})
    };
    const res = await this.call<SLODefinitionResponseDTO>(
      "PATCH",
      `${BASE}/slos/${encodeURIComponent(sloId)}`,
      token,
      "",
      body,
      version
    );
    if (!res.success) return res;
    return res.data.data ? ok(res.data.data) : err(new Error("Missing updated SLO in response"));
  }

  public async getSLOHistory(
    token: string,
    sloId: string,
    query: { limit?: number; cursor?: string } = {}
  ): Promise<Result<SLOEvaluationHistoryPage, Error>> {
    const params = new URLSearchParams();
    if (query.limit !== undefined) params.set("limit", String(query.limit));
    if (query.cursor) params.set("cursor", query.cursor);
    const qs = params.toString();
    const res = await this.call<SLOEvaluationHistoryItemDTO[]>(
      "GET",
      `${BASE}/slos/${encodeURIComponent(sloId)}/history${qs ? `?${qs}` : ""}`,
      token,
      ""
    );
    if (!res.success) return res;
    const hasMore = Boolean(res.data.meta?.page?.hasMore);
    return ok({
      items: res.data.data ?? [],
      nextCursor: hasMore ? res.data.meta?.page?.nextCursor ?? "" : "",
      hasMore
    });
  }

  public async getSLOErrorBudget(
    token: string,
    sloId: string
  ): Promise<Result<SLOEvaluationHistoryItemDTO, Error>> {
    const res = await this.call<SLOEvaluationHistoryItemDTO>(
      "GET",
      `${BASE}/slos/${encodeURIComponent(sloId)}/error-budget`,
      token,
      ""
    );
    if (!res.success) return res;
    return res.data.data ? ok(res.data.data) : err(new Error("Missing error budget in response"));
  }

  public async transitionSLOLifecycle(
    token: string,
    sloId: string,
    targetStatus: string,
    version: number,
    tenantId = ""
  ): Promise<Result<SLODefinitionResponseDTO, Error>> {
    const effectiveTenant = tenantId || decodeTenantFromJwt(token);
    const query = effectiveTenant ? `?tenantId=${encodeURIComponent(effectiveTenant)}` : "";
    const res = await this.call<SLODefinitionResponseDTO>(
      "POST",
      `${BASE}/slos/${encodeURIComponent(sloId)}:lifecycle${query}`,
      token,
      effectiveTenant,
      { targetStatus, version },
      version
    );
    if (!res.success) return res;
    return res.data.data ? ok(res.data.data) : err(new Error("Missing updated SLO in response"));
  }

  public async evaluateSLO(token: string, sloId: string, windowBucket = "", tenantId = ""): Promise<Result<SLOEvaluationResponseDTO, Error>> {
    const effectiveTenant = tenantId || decodeTenantFromJwt(token);
    const query = effectiveTenant ? `?tenantId=${encodeURIComponent(effectiveTenant)}` : "";
    const res = await this.call<SLOEvaluationResponseDTO>(
      "POST",
      `${BASE}/slos/${encodeURIComponent(sloId)}:evaluate${query}`,
      token,
      effectiveTenant,
      { windowBucket }
    );
    if (!res.success) return res;
    return res.data.data ? ok(res.data.data) : err(new Error("Missing SLO evaluation in response"));
  }

  public async exportSLOCRD(token: string, sloId: string, tenantId = ""): Promise<Result<CRDExportResponseDTO, Error>> {
    const effectiveTenant = tenantId || decodeTenantFromJwt(token);
    const query = effectiveTenant ? `?tenantId=${encodeURIComponent(effectiveTenant)}` : "";
    const res = await this.call<CRDExportResponseDTO>("GET", `${BASE}/slos/${encodeURIComponent(sloId)}:crd${query}`, token, effectiveTenant);
    if (!res.success) return res;
    return res.data.data ? ok(res.data.data) : err(new Error("Missing CRD export in response"));
  }

  public async checkBudgetGate(
    token: string,
    serviceName: string,
    deploymentType: DeploymentType,
    tenantId = ""
  ): Promise<Result<BudgetGateDecisionDTO, Error>> {
    const effectiveTenant = tenantId || decodeTenantFromJwt(token);
    const params = new URLSearchParams({ serviceName, deploymentType });
    if (effectiveTenant) params.set("tenantId", effectiveTenant);
    const res = await this.call<BudgetGateDecisionDTO>("GET", `${BASE}/budget-gate?${params.toString()}`, token, effectiveTenant);
    if (!res.success) return res;
    return res.data.data ? ok(res.data.data) : err(new Error("Missing budget gate decision in response"));
  }

  public async enforceBudgetGate(token: string, dto: EnforceBudgetGateRequestDTO): Promise<Result<BudgetGateDecisionDTO, Error>> {
    const tenantId = dto.tenantId || decodeTenantFromJwt(token);
    const res = await this.call<BudgetGateDecisionDTO>("POST", `${BASE}/budget-gate:enforce`, token, tenantId, { ...dto, tenantId });
    if (!res.success) return res;
    return res.data.data ? ok(res.data.data) : err(new Error("Missing budget gate decision in response"));
  }

  public async createOverride(token: string, dto: CreateOverrideRequestDTO): Promise<Result<OverrideResponseDTO, Error>> {
    const tenantId = dto.tenantId || decodeTenantFromJwt(token);
    const res = await this.call<OverrideResponseDTO>("POST", `${BASE}/overrides`, token, tenantId, { ...dto, tenantId });
    if (!res.success) return res;
    return res.data.data ? ok(res.data.data) : err(new Error("Missing override response in response"));
  }

  public async revokeOverride(
    token: string,
    overrideId: string,
    reason: string,
    version: number,
    tenantId = ""
  ): Promise<Result<OverrideResponseDTO, Error>> {
    const effectiveTenant = tenantId || decodeTenantFromJwt(token);
    const query = effectiveTenant ? `?tenantId=${encodeURIComponent(effectiveTenant)}` : "";
    const res = await this.call<OverrideResponseDTO>(
      "POST",
      `${BASE}/overrides/${encodeURIComponent(overrideId)}:revoke${query}`,
      token,
      effectiveTenant,
      { reason, version },
      version
    );
    if (!res.success) return res;
    return res.data.data ? ok(res.data.data) : err(new Error("Missing revoked override in response"));
  }

  public async listScorecards(token: string, cursor = "", tenantId = ""): Promise<Result<ScorecardPage, Error>> {
    const effectiveTenant = tenantId || decodeTenantFromJwt(token);
    const params = new URLSearchParams();
    if (effectiveTenant) params.set("tenantId", effectiveTenant);
    if (cursor) params.set("cursor", cursor);
    const query = params.toString();
    const res = await this.call<MonthlyScorecardResponseDTO[]>("GET", `${BASE}/scorecards${query ? `?${query}` : ""}`, token, effectiveTenant);
    if (!res.success) return res;
    return ok({ items: res.data.data ?? [], nextCursor: res.data.meta?.page?.nextCursor ?? "" });
  }

  public async generateScorecard(token: string, periodMonth: string, tenantId = ""): Promise<Result<MonthlyScorecardResponseDTO, Error>> {
    const effectiveTenant = tenantId || decodeTenantFromJwt(token);
    const res = await this.call<MonthlyScorecardResponseDTO>("POST", `${BASE}/scorecards`, token, effectiveTenant, { tenantId: effectiveTenant, periodMonth });
    if (!res.success) return res;
    return res.data.data ? ok(res.data.data) : err(new Error("Missing scorecard in response"));
  }

  private async call<T>(
    method: string,
    path: string,
    token: string,
    tenantId: string,
    body?: unknown,
    version?: number
  ): Promise<Result<Envelope<T>, Error>> {
    try {
      const isMutation = method !== "GET";
      const response = await fetch(`${this.baseUrl}${path}`, {
        method,
        headers: {
          Authorization: `Bearer ${token}`,
          ...(tenantId ? { "X-Tenant-Id": tenantId } : {}),
          ...(isMutation ? { "Idempotency-Key": newIdempotencyKey() } : {}),
          ...(body !== undefined ? { "Content-Type": "application/json" } : {}),
          ...(version ? { "If-Match": `"${version}"` } : {})
        },
        ...(body !== undefined ? { body: JSON.stringify(body) } : {})
      });
      const payload = (await response.json().catch(() => null)) as Envelope<T> | null;
      if (response.ok && payload) return ok(payload);
      const fieldText = payload?.errors?.map((item) => item.detail ?? item.pointer ?? "").filter(Boolean).join("; ");
      const baseMsg = fieldText || payload?.detail || `Request failed: HTTP ${response.status}`;
      return err(httpError(response.status, payload, payload?.traceId ? `${baseMsg} (trace ${payload.traceId})` : baseMsg));
    } catch (e) {
      return err(e instanceof Error ? e : new Error(String(e)));
    }
  }
}

export { SloManagementHttpAdapter as SLOManagementHttpAdapter };
