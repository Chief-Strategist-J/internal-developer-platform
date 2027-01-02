import { httpError } from "../../../shared/errors/problem";
import { Result, ok, err } from "../../../shared/client-kernel/index";
import { newIdempotencyKey } from "../../../shared/utils.keys";

const BASE = "/api/v1/image-security";

export type VulnerabilitySeverity = "CRITICAL" | "HIGH" | "MEDIUM" | "LOW";
export type ScanStatus = "PENDING" | "SCANNING" | "PASSED" | "BLOCKED" | "EXCEPTION_ACTIVE";
export type PriorityClass = "PRIO_0" | "PRIO_1" | "PRIO_2" | "PRIO_3" | "PRIO_U";
export type WorkloadExposure = "INTERNET_FACING" | "INTERNAL_ONLY" | "PRIVILEGED";
export type PodContainerSlot = "CONTAINER" | "INIT_CONTAINER" | "NATIVE_SIDECAR" | "IMAGE_VOLUME" | "EPHEMERAL_DEBUG";
export type ScanAssessMode = "default" | "self-hosted" | "cloud-gcp";

export interface BackendStatusReport {
  activeMode: string;
  selfHostedConfigured: boolean;
  cloudGcpConfigured: boolean;
}

export interface RuntimeDigestInventoryEntry {
  id: string;
  tenantId: string;
  clusterId: string;
  namespace: string;
  workloadName: string;
  slot: PodContainerSlot;
  imageDigest: string;
  lastScannedAt: string;
}

export interface VulnerabilityItem {
  cveId: string;
  packageName: string;
  installedVersion: string;
  fixedVersion?: string;
  severity: VulnerabilitySeverity;
  cvssScore: number;
  publishedDate: string;
  hasFix: boolean;
}

export interface SecurityExceptionWaiver {
  exceptionId: string;
  cveId: string;
  approvedBy: string;
  reason: string;
  compensatingControls: string;
  expiresAt: string;
}

export interface VEXStatement {
  vexId: string;
  cveId: string;
  targetDigest: string;
  status: string;
  justification: string;
  approvedBy: string;
  expiresAt: string;
}

export interface ImageScanCommand {
  imageDigest: string;
  imageRepository: string;
  tenantId?: string;
  namespace: string;
  vulnerabilities: readonly VulnerabilityItem[];
  exposure?: WorkloadExposure;
}

export interface ImageAdmissionVerdict {
  admitted: boolean;
  scanStatus: ScanStatus;
  blockReason?: string;
  criticalCveCount: number;
  highCveCount: number;
  secretsCount: number;
  hasValidSbom: boolean;
  waiverApplied: boolean;
  highestPriority?: PriorityClass;
  slotViolations?: readonly string[];
  prio0Count: number;
  prio1Count: number;
  prio2Count: number;
  prioUCount: number;
}

export interface QuarantineRequest {
  tenantId?: string;
  imageDigest: string;
  reason: string;
  playbookRef: string;
  revokedBy: string;
}

export interface QuarantineResponse {
  status: string;
  affectedWorkloads: readonly RuntimeDigestInventoryEntry[];
}

export interface InventoryPage {
  items: readonly RuntimeDigestInventoryEntry[];
  nextCursor: string;
}

interface Envelope<T> {
  data?: T;
  code?: string;
  detail?: string;
  traceId?: string;
  errors?: ReadonlyArray<{ pointer?: string; detail?: string }>;
  meta?: { page?: { nextCursor?: string } };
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

export class ImageSecurityHttpAdapter {
  constructor(private readonly baseUrl: string) {}

  public async getBackends(token: string): Promise<Result<BackendStatusReport, Error>> {
    const tenantId = decodeTenantFromJwt(token);
    const res = await this.call<BackendStatusReport>("GET", `${BASE}/backends`, token, tenantId);
    if (!res.success) return res;
    return res.data.data ? ok(res.data.data) : err(new Error("Missing backend status in response"));
  }

  public async listInventory(token: string, tenantId = "", cursor = ""): Promise<Result<InventoryPage, Error>> {
    const effectiveTenant = tenantId || decodeTenantFromJwt(token);
    const params = new URLSearchParams();
    params.set("tenantId", effectiveTenant);
    if (cursor) params.set("cursor", cursor);
    const res = await this.call<{ items?: RuntimeDigestInventoryEntry[] }>("GET", `${BASE}/inventory?${params.toString()}`, token, effectiveTenant);
    if (!res.success) return res;
    return ok({ items: res.data.data?.items ?? [], nextCursor: res.data.meta?.page?.nextCursor ?? "" });
  }

  public async recordInventory(token: string, entry: Omit<RuntimeDigestInventoryEntry, "id" | "lastScannedAt"> & { id?: string; lastScannedAt?: string }): Promise<Result<{ status: string }, Error>> {
    const tenantId = entry.tenantId || decodeTenantFromJwt(token);
    const body: RuntimeDigestInventoryEntry = {
      ...entry,
      id: entry.id || `inv_${newIdempotencyKey()}`,
      tenantId,
      lastScannedAt: entry.lastScannedAt || new Date().toISOString()
    };
    const res = await this.call<{ status: string }>("POST", `${BASE}/inventory`, token, tenantId, body);
    if (!res.success) return res;
    return res.data.data ? ok(res.data.data) : err(new Error("Missing inventory status in response"));
  }

  public async findWorkloadsByDigest(token: string, digest: string, tenantId = ""): Promise<Result<{ digest: string; workloads: readonly RuntimeDigestInventoryEntry[] }, Error>> {
    const effectiveTenant = tenantId || decodeTenantFromJwt(token);
    const params = new URLSearchParams({ tenantId: effectiveTenant, digest });
    const res = await this.call<{ digest: string; workloads: RuntimeDigestInventoryEntry[] }>("GET", `${BASE}/inventory:by-digest?${params.toString()}`, token, effectiveTenant);
    if (!res.success) return res;
    return res.data.data ? ok(res.data.data) : err(new Error("Missing digest workloads in response"));
  }

  public async assessScan(token: string, command: ImageScanCommand, mode: ScanAssessMode = "default"): Promise<Result<ImageAdmissionVerdict, Error>> {
    const tenantId = command.tenantId || decodeTenantFromJwt(token);
    const suffix = mode === "self-hosted" ? "scans:self-hosted" : mode === "cloud-gcp" ? "scans:cloud-gcp" : "scans:assess";
    const res = await this.call<ImageAdmissionVerdict>("POST", `${BASE}/${suffix}`, token, tenantId, { ...command, tenantId });
    if (!res.success) return res;
    return res.data.data ? ok(res.data.data) : err(new Error("Missing scan verdict in response"));
  }

  public async createWaiver(token: string, imageDigest: string, waiver: SecurityExceptionWaiver, tenantId = ""): Promise<Result<{ status: string }, Error>> {
    const effectiveTenant = tenantId || decodeTenantFromJwt(token);
    const res = await this.call<{ status: string }>("POST", `${BASE}/waivers`, token, effectiveTenant, { tenantId: effectiveTenant, imageDigest, waiver });
    if (!res.success) return res;
    return res.data.data ? ok(res.data.data) : err(new Error("Missing waiver status in response"));
  }

  public async listVexByDigest(token: string, digest: string, tenantId = ""): Promise<Result<{ digest: string; vexStatements: readonly VEXStatement[] }, Error>> {
    const effectiveTenant = tenantId || decodeTenantFromJwt(token);
    const params = new URLSearchParams({ tenantId: effectiveTenant, digest });
    const res = await this.call<{ digest: string; vexStatements: VEXStatement[] }>("GET", `${BASE}/vex?${params.toString()}`, token, effectiveTenant);
    if (!res.success) return res;
    return res.data.data ? ok(res.data.data) : err(new Error("Missing VEX statements in response"));
  }

  public async saveVexStatement(token: string, vex: VEXStatement, tenantId = ""): Promise<Result<{ status: string }, Error>> {
    const effectiveTenant = tenantId || decodeTenantFromJwt(token);
    const res = await this.call<{ status: string }>("POST", `${BASE}/vex`, token, effectiveTenant, { tenantId: effectiveTenant, vex });
    if (!res.success) return res;
    return res.data.data ? ok(res.data.data) : err(new Error("Missing VEX status in response"));
  }

  public async quarantineDigest(token: string, req: QuarantineRequest): Promise<Result<QuarantineResponse, Error>> {
    const tenantId = req.tenantId || decodeTenantFromJwt(token);
    const res = await this.call<QuarantineResponse>("POST", `${BASE}/quarantine`, token, tenantId, { ...req, tenantId });
    if (!res.success) return res;
    return res.data.data ? ok(res.data.data) : err(new Error("Missing quarantine response in response"));
  }

  public async triggerRescan(token: string, tenantId = ""): Promise<Result<{ status: string; rescannedCount: number }, Error>> {
    const effectiveTenant = tenantId || decodeTenantFromJwt(token);
    const query = effectiveTenant ? `?tenantId=${encodeURIComponent(effectiveTenant)}` : "";
    const res = await this.call<{ status: string; rescannedCount: number }>("POST", `${BASE}/rescans:trigger${query}`, token, effectiveTenant, {});
    if (!res.success) return res;
    return res.data.data ? ok(res.data.data) : err(new Error("Missing rescan response in response"));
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
      return err(httpError(response.status, payload, payload?.traceId ? `${baseMsg} (trace ${payload.traceId})` : baseMsg));
    } catch (e) {
      return err(e instanceof Error ? e : new Error(String(e)));
    }
  }
}
