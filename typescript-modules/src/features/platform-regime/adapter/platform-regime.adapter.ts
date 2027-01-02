import { httpError } from "../../../shared/errors/problem";
import { Result, ok, err } from "../../../shared/client-kernel/index";
import { newIdempotencyKey } from "../../../shared/utils.keys";

const BASE = "/api/v1/regimes";

export type RegimePolicyStatus = "DRAFT" | "ACTIVE" | "SUPERSEDED";
export type KMSCustodyMode = "CMEK" | "EKM" | "DOD_KMS";
export type ClusterMode = "GKE_STANDARD" | "GKE_AUTOPILOT";
export type TenancyMode = "INTERNAL_ONLY" | "SHARED_EXTERNAL";

export interface PlatformRegimePolicyRecord {
  id: string;
  publicId: string;
  tenantId: string;
  source: string;
  externalId: string;
  correlationId: string;
  jurisdiction: string;
  auditRetentionDays: number;
  dataResidencyRegions: readonly string[];
  kmsKeyCustodyMode: KMSCustodyMode;
  rtoMinutesTier0: number;
  rpoMinutesTier0: number;
  rtoMinutesTier1: number;
  rpoMinutesTier1: number;
  clusterMode: ClusterMode;
  primaryRegionCount: number;
  standbyRegionCount: number;
  tenantIsolationMode: TenancyMode;
  status: RegimePolicyStatus;
  version: number;
  createdAt: string;
  updatedAt: string;
}

export interface CreateRegimePolicyCommand {
  tenantId?: string;
  source?: string;
  externalId?: string;
  correlationId?: string;
  jurisdiction: string;
  auditRetentionDays: number;
  dataResidencyRegions: readonly string[];
  kmsKeyCustodyMode: KMSCustodyMode;
  rtoMinutesTier0: number;
  rpoMinutesTier0: number;
  rtoMinutesTier1: number;
  rpoMinutesTier1: number;
  clusterMode: ClusterMode;
  primaryRegionCount: number;
  standbyRegionCount: number;
  tenantIsolationMode: TenancyMode;
}

interface Envelope<T> {
  data?: T;
  code?: string;
  detail?: string;
  traceId?: string;
  errors?: ReadonlyArray<{ pointer?: string; detail?: string }>;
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

export class PlatformRegimeHttpAdapter {
  constructor(private readonly baseUrl: string) {}

  public async getActiveRegime(token: string, tenantId = ""): Promise<Result<PlatformRegimePolicyRecord, Error>> {
    const effectiveTenant = tenantId || decodeTenantFromJwt(token);
    const query = effectiveTenant ? `?tenantId=${encodeURIComponent(effectiveTenant)}` : "";
    const res = await this.call<PlatformRegimePolicyRecord>("GET", `${BASE}/active${query}`, token, effectiveTenant);
    if (!res.success) return res;
    return res.data.data ? ok(res.data.data) : err(new Error("Missing active regime policy in response"));
  }

  public async registerRegime(token: string, command: CreateRegimePolicyCommand): Promise<Result<PlatformRegimePolicyRecord, Error>> {
    const tenantId = command.tenantId || decodeTenantFromJwt(token);
    const body = {
      ...command,
      tenantId,
      source: command.source || "API",
      externalId: command.externalId || `rgm-${newIdempotencyKey().slice(0, 8)}`,
      correlationId: command.correlationId || newIdempotencyKey()
    };
    const res = await this.call<PlatformRegimePolicyRecord>("POST", BASE, token, tenantId, body);
    if (!res.success) return res;
    return res.data.data ? ok(res.data.data) : err(new Error("Missing created regime policy in response"));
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
      return err(Object.assign(httpError(response.status, payload, payload?.traceId ? `${baseMsg} (trace ${payload.traceId})` : baseMsg), { status: response.status }));
    } catch (e) {
      return err(e instanceof Error ? e : new Error(String(e)));
    }
  }
}
