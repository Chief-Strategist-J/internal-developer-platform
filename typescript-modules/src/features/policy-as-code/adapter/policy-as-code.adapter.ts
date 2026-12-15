import { Result, ok, err } from "../../../shared/client-kernel/index";
import { newIdempotencyKey } from "../../../shared/utils.keys";

const BASE = "/api/v1/policies";

export type PolicySource = "GIT" | "API" | "SYSTEM";
export type EnforcementPoint = "CEL" | "PSA" | "PC" | "BA" | "ORG" | "CI" | "ACD";
export type PolicySeverity = "CRITICAL" | "HIGH" | "MEDIUM" | "ADVISORY";
export type PolicyLifecycleState = "DRAFT" | "CI_ONLY" | "AUDIT" | "WARN" | "DENY" | "ROLLED_BACK" | "RETIRED";
export type PolicyLifecycleEvent =
  | "PROMOTE_TO_CI_ONLY"
  | "PROMOTE_TO_AUDIT"
  | "PROMOTE_TO_WARN"
  | "PROMOTE_TO_DENY"
  | "ROLLBACK"
  | "RETIRE"
  | "REOPEN_DRAFT";

export interface PolicyRecord {
  ID: string;
  PublicID: string;
  TenantID: string;
  Source: PolicySource;
  ExternalID: string;
  CorrelationID: string;
  Name: string;
  Description: string;
  EnforcementPoint: EnforcementPoint;
  Severity: PolicySeverity;
  LifecycleState: PolicyLifecycleState;
  RuleExpression: string;
  Exceptable: boolean;
  DetectionPair: string;
  Version: number;
  CreatedAt: string;
  UpdatedAt: string;
}

export interface CreatePolicyInput {
  ID?: string;
  PublicID?: string;
  TenantID?: string;
  Source: PolicySource;
  ExternalID: string;
  CorrelationID?: string;
  Name: string;
  Description: string;
  EnforcementPoint: EnforcementPoint;
  Severity: PolicySeverity;
  LifecycleState: PolicyLifecycleState;
  RuleExpression: string;
  Exceptable: boolean;
  DetectionPair: string;
}

export interface PolicyExceptionInput {
  ID?: string;
  PublicID?: string;
  TenantID?: string;
  WorkloadID: string;
  Namespace: string;
  ApproverID: string;
  Justification: string;
  Status: "PENDING" | "ACTIVE" | "REVOKED" | "EXPIRED";
  ExpiresAt: string;
  CorrelationID?: string;
}

export interface PolicyExceptionRecord extends PolicyExceptionInput {
  PolicyID: string;
  Version: number;
  CreatedAt: string;
  UpdatedAt: string;
}

export interface PolicyViolationRecord {
  id: string;
  publicId: string;
  tenantId: string;
  policyId: string;
  source: string;
  externalId: string;
  correlationId: string;
  workloadId: string;
  namespace: string;
  severity: PolicySeverity;
  enforcementPoint: EnforcementPoint;
  status: "ACTIVE" | "RESOLVED" | "EXEMPTED";
  message: string;
  detectionPair: string;
  version: number;
  createdAt: string;
  updatedAt: string;
}

export interface AdmissionEvaluationInput {
  TenantID?: string;
  Namespace: string;
  WorkloadID: string;
  CallerRole: string;
  ResourceJSON: string;
  Policies: readonly PolicyRecord[];
  Exceptions?: readonly PolicyExceptionRecord[];
  Timestamp?: string;
}

export interface AdmissionPolicyViolation {
  policyId: string;
  externalId: string;
  severity: PolicySeverity;
  enforcement: EnforcementPoint;
  message: string;
  detectionPair: string;
}

export interface AdmissionVerdict {
  allowed: boolean;
  denialReason?: string;
  violations: readonly AdmissionPolicyViolation[];
  warnings: readonly string[];
  auditViolations: readonly AdmissionPolicyViolation[];
  appliedExceptions: readonly string[];
  evaluatedRuleCount: number;
}

export interface AuditScanInput {
  tenantId?: string;
  workloads: ReadonlyArray<{ namespace: string; workloadId: string; resourceJson: string }>;
  policies: readonly PolicyRecord[];
  exceptions?: readonly PolicyExceptionRecord[];
  timestamp?: string;
}

export interface AuditScanFinding {
  policyId: string;
  externalId: string;
  workloadId: string;
  namespace: string;
  severity: PolicySeverity;
  enforcement: EnforcementPoint;
  message: string;
  detectionPair: string;
}

export interface AuditScanReport {
  totalWorkloadsScanned: number;
  totalPoliciesEvaluated: number;
  findings: readonly AuditScanFinding[];
  durationMs: number;
}

export interface PolicyPage {
  items: readonly PolicyRecord[];
  nextCursor: string;
}

export interface ViolationPage {
  items: readonly PolicyViolationRecord[];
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

export class PolicyAsCodeHttpAdapter {
  constructor(private readonly baseUrl: string) {}

  public async listPolicies(token: string, tenantId = "", cursor = ""): Promise<Result<PolicyPage, Error>> {
    const effectiveTenant = tenantId || decodeTenantFromJwt(token);
    const params = new URLSearchParams();
    if (effectiveTenant) params.set("tenantId", effectiveTenant);
    if (cursor) params.set("cursor", cursor);
    const query = params.toString();
    const res = await this.call<PolicyRecord[]>("GET", query ? `${BASE}?${query}` : BASE, token, effectiveTenant);
    if (!res.success) return res;
    return ok({ items: res.data.data ?? [], nextCursor: res.data.meta?.page?.nextCursor ?? "" });
  }

  public async createPolicy(token: string, input: CreatePolicyInput): Promise<Result<PolicyRecord, Error>> {
    const tenantId = input.TenantID || decodeTenantFromJwt(token);
    const id = input.ID || `pol_${newIdempotencyKey()}`;
    const body = {
      ...input,
      ID: id,
      PublicID: input.PublicID || id,
      TenantID: tenantId,
      CorrelationID: input.CorrelationID || newIdempotencyKey()
    };
    const res = await this.call<PolicyRecord>("POST", BASE, token, tenantId, body);
    if (!res.success) return res;
    return res.data.data ? ok(res.data.data) : err(new Error("Missing policy record in response"));
  }

  public async getPolicy(token: string, policyId: string, tenantId = ""): Promise<Result<PolicyRecord, Error>> {
    const effectiveTenant = tenantId || decodeTenantFromJwt(token);
    const query = effectiveTenant ? `?tenantId=${encodeURIComponent(effectiveTenant)}` : "";
    const res = await this.call<PolicyRecord>("GET", `${BASE}/${encodeURIComponent(policyId)}${query}`, token, effectiveTenant);
    if (!res.success) return res;
    return res.data.data ? ok(res.data.data) : err(new Error("Missing policy record in response"));
  }

  public async transitionLifecycle(
    token: string,
    policyId: string,
    event: PolicyLifecycleEvent,
    activeViolations = 0,
    tenantId = ""
  ): Promise<Result<PolicyRecord, Error>> {
    const effectiveTenant = tenantId || decodeTenantFromJwt(token);
    const query = effectiveTenant ? `?tenantId=${encodeURIComponent(effectiveTenant)}` : "";
    const res = await this.call<PolicyRecord>(
      "POST",
      `${BASE}/${encodeURIComponent(policyId)}/lifecycle${query}`,
      token,
      effectiveTenant,
      { event, activeViolations }
    );
    if (!res.success) return res;
    return res.data.data ? ok(res.data.data) : err(new Error("Missing policy record in response"));
  }

  public async requestException(token: string, policyId: string, input: PolicyExceptionInput): Promise<Result<PolicyExceptionRecord, Error>> {
    const tenantId = input.TenantID || decodeTenantFromJwt(token);
    const id = input.ID || `exc_${newIdempotencyKey()}`;
    const nowIso = new Date().toISOString();
    const body = {
      ...input,
      ID: id,
      PublicID: input.PublicID || id,
      TenantID: tenantId,
      PolicyID: policyId,
      CorrelationID: input.CorrelationID || newIdempotencyKey(),
      CreatedAt: nowIso,
      UpdatedAt: nowIso
    };
    const res = await this.call<PolicyExceptionRecord>("POST", `${BASE}/${encodeURIComponent(policyId)}/exceptions`, token, tenantId, body);
    if (!res.success) return res;
    return res.data.data ? ok(res.data.data) : err(new Error("Missing exception record in response"));
  }

  public async listViolations(token: string, policyId: string, tenantId = "", cursor = ""): Promise<Result<ViolationPage, Error>> {
    const effectiveTenant = tenantId || decodeTenantFromJwt(token);
    const params = new URLSearchParams();
    if (effectiveTenant) params.set("tenantId", effectiveTenant);
    if (cursor) params.set("cursor", cursor);
    const query = params.toString();
    const path = `${BASE}/${encodeURIComponent(policyId)}/violations${query ? `?${query}` : ""}`;
    const res = await this.call<PolicyViolationRecord[]>("GET", path, token, effectiveTenant);
    if (!res.success) return res;
    return ok({ items: res.data.data ?? [], nextCursor: res.data.meta?.page?.nextCursor ?? "" });
  }

  public async resolveViolation(
    token: string,
    policyId: string,
    violationId: string,
    version: number,
    tenantId = ""
  ): Promise<Result<{ policyId: string; violationId: string; status: string }, Error>> {
    const effectiveTenant = tenantId || decodeTenantFromJwt(token);
    const query = effectiveTenant ? `?tenantId=${encodeURIComponent(effectiveTenant)}` : "";
    const path = `${BASE}/${encodeURIComponent(policyId)}/violations/${encodeURIComponent(violationId)}/resolve${query}`;
    const res = await this.call<{ policyId: string; violationId: string; status: string }>("POST", path, token, effectiveTenant, { version });
    if (!res.success) return res;
    return res.data.data ? ok(res.data.data) : err(new Error("Missing resolve status in response"));
  }

  public async evaluateAdmission(token: string, input: AdmissionEvaluationInput): Promise<Result<AdmissionVerdict, Error>> {
    const tenantId = input.TenantID || decodeTenantFromJwt(token);
    const body = { ...input, TenantID: tenantId, Timestamp: input.Timestamp || new Date().toISOString() };
    const res = await this.call<AdmissionVerdict>("POST", `${BASE}/admission/evaluate`, token, tenantId, body);
    if (!res.success) return res;
    return res.data.data ? ok(res.data.data) : err(new Error("Missing admission verdict in response"));
  }

  public async executeAuditScan(token: string, input: AuditScanInput): Promise<Result<AuditScanReport, Error>> {
    const tenantId = input.tenantId || decodeTenantFromJwt(token);
    const body = { ...input, tenantId, timestamp: input.timestamp || new Date().toISOString() };
    const res = await this.call<AuditScanReport>("POST", `${BASE}/audit-scan`, token, tenantId, body);
    if (!res.success) return res;
    return res.data.data ? ok(res.data.data) : err(new Error("Missing audit scan report in response"));
  }

  public async reconcileExceptions(token: string, tenantId = ""): Promise<Result<{ reconciledCount: number }, Error>> {
    const effectiveTenant = tenantId || decodeTenantFromJwt(token);
    const query = effectiveTenant ? `?tenantId=${encodeURIComponent(effectiveTenant)}` : "";
    const res = await this.call<{ reconciledCount: number }>("POST", `${BASE}/exceptions/reconcile${query}`, token, effectiveTenant, {});
    if (!res.success) return res;
    return res.data.data ? ok(res.data.data) : err(new Error("Missing reconcile count in response"));
  }

  private async call<T>(
    method: string,
    path: string,
    token: string,
    tenantId: string,
    body?: unknown
  ): Promise<Result<Envelope<T>, Error>> {
    try {
      const isMutation = method !== "GET";
      const response = await fetch(`${this.baseUrl}${path}`, {
        method,
        headers: {
          Authorization: `Bearer ${token}`,
          ...(tenantId ? { "X-Tenant-Id": tenantId } : {}),
          ...(isMutation ? { "Idempotency-Key": newIdempotencyKey() } : {}),
          ...(body !== undefined ? { "Content-Type": "application/json" } : {})
        },
        ...(body !== undefined ? { body: JSON.stringify(body) } : {})
      });
      const payload = (await response.json().catch(() => null)) as Envelope<T> | null;
      if (response.ok && payload) return ok(payload);
      const fieldText = payload?.errors?.map((item) => item.detail ?? item.pointer ?? "").filter(Boolean).join("; ");
      const baseMsg = fieldText || payload?.detail || `Request failed: HTTP ${response.status}`;
      return err(new Error(payload?.traceId ? `${baseMsg} (trace ${payload.traceId})` : baseMsg));
    } catch (e) {
      return err(e instanceof Error ? e : new Error(String(e)));
    }
  }
}
