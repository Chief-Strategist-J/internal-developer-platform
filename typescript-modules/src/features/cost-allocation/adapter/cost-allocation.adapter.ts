import { httpError } from "../../../shared/errors/problem";
import { Result, ok, err } from "../../../shared/client-kernel/index";
import { newIdempotencyKey } from "../../../shared/utils.keys";
import { fetchAllPages } from "../../../shared/utils.pages";

const BASE = "/api/v1/cost-allocation/runs";

export type CostType =
  | "NODE_COMPUTE"
  | "NODE_DISK"
  | "DEDICATED"
  | "NETWORK"
  | "LOGGING"
  | "SYSTEM_OVERHEAD"
  | "IDLE"
  | "OTHER";

export type SourceKind = "EXPORT" | "ESTIMATE";
export type LineKind = "TENANT" | "PLATFORM" | "IDLE" | "UNLABELLED";
export type AllocationBasis = "REQUESTS";
export type IdleSpread = "BY_REQUEST_SHARE" | "PLATFORM";
export type StatementState = "DRAFT" | "RECONCILED" | "PROVISIONAL" | "BLOCKED" | "PUBLISHED";
export type ViolationSeverity = "BLOCK_PUBLICATION" | "PAGE" | "TICKET";

export interface BillingLine {
  id: string;
  usageMonth: string;
  invoiceMonth: string;
  projectId: string;
  costType: CostType;
  namespace: string;
  labels: Record<string, string>;
  costMinor: string;
  creditsMinor: string;
  currency: string;
}

export interface NamespaceRequests {
  namespace: string;
  tenantId: string;
  serviceId: string;
  costCenter: string;
  weight: string;
}

export interface ProjectOwner {
  projectId: string;
  tenantId: string;
  costCenter: string;
}

export interface RuleSet {
  version: string;
  effectiveFrom: string;
  basis: AllocationBasis;
  idleSpread: IdleSpread;
}

export interface InvoiceTotal {
  invoiceMonth: string;
  netMinor: string;
  currency: string;
}

export interface CatalogValues {
  owners: readonly string[];
  costCenters: readonly string[];
}

export interface AllocationInput {
  runId: string;
  invoiceMonth: string;
  source: SourceKind;
  lines: readonly BillingLine[];
  requests: readonly NamespaceRequests[];
  projects: readonly ProjectOwner[];
  ruleSets: readonly RuleSet[];
  invoice: InvoiceTotal;
  catalog: CatalogValues;
  platformCostCenter: string;
  exportGapDays: readonly string[];
}

export interface StatementLine {
  kind: LineKind;
  tenantId: string;
  serviceId: string;
  costCenter: string;
  invoiceMonth: string;
  usageMonth: string;
  costType: CostType;
  netMinor: string;
  currency: string;
  sourceLineIds: readonly string[];
}

export interface AllocationViolation {
  invariant: string;
  code: string;
  severity: ViolationSeverity;
  message: string;
}

export interface Allocation {
  runId: string;
  invoiceMonth: string;
  ruleVersion: string;
  state: StatementState;
  lines: readonly StatementLine[];
  allocatedMinor: string;
  invoiceMinor: string;
  differenceMinor: string;
  currency: string;
  violations: readonly AllocationViolation[];
  inputsHash: string;
  resultHash: string;
}

export interface AllocationRun {
  input: AllocationInput;
  result: Allocation;
}

export interface ReplayReport {
  runId: string;
  reproduced: boolean;
  storedHash: string;
  replayHash: string;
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

export class CostAllocationHttpAdapter {
  constructor(private readonly baseUrl: string) {}

  public async listPublishedLines(token: string): Promise<Result<readonly StatementLine[], Error>> {
    const res = await this.call<StatementLine[]>("GET", BASE, token);
    if (!res.success) return res;
    return ok(res.data.data ?? []);
  }

  public async createRun(token: string, input: AllocationInput): Promise<Result<Allocation, Error>> {
    const res = await this.call<Allocation>("POST", BASE, token, input);
    if (!res.success) return res;
    return res.data.data ? ok(res.data.data) : err(new Error("Missing allocation result in response"));
  }

  public async getRun(token: string, runId: string): Promise<Result<AllocationRun, Error>> {
    const res = await this.call<AllocationRun>("GET", `${BASE}/${encodeURIComponent(runId)}`, token);
    if (!res.success) return res;
    return res.data.data ? ok(res.data.data) : err(new Error("Missing allocation run in response"));
  }

  public async replayRun(token: string, runId: string): Promise<Result<ReplayReport, Error>> {
    const res = await this.call<ReplayReport>("POST", `${BASE}/${encodeURIComponent(runId)}:replay`, token, {});
    if (!res.success) return res;
    return res.data.data ? ok(res.data.data) : err(new Error("Missing replay report in response"));
  }

  public async publishRun(token: string, runId: string): Promise<Result<Allocation, Error>> {
    const res = await this.call<Allocation>("POST", `${BASE}/${encodeURIComponent(runId)}:publish`, token, {});
    if (!res.success) return res;
    return res.data.data ? ok(res.data.data) : err(new Error("Missing published statement in response"));
  }

  private async call<T>(
    method: string,
    path: string,
    token: string,
    body?: unknown
  ): Promise<Result<Envelope<T>, Error>> {
    try {
      const tenantId = decodeTenantFromJwt(token);
      const isMutation = method !== "GET";
      const { response, body: page } = await fetchAllPages(`${this.baseUrl}${path}`, {
        method,
        headers: {
          Authorization: `Bearer ${token}`,
          ...(tenantId ? { "X-Tenant-Id": tenantId } : {}),
          ...(isMutation ? { "Idempotency-Key": newIdempotencyKey() } : {}),
          ...(body !== undefined ? { "Content-Type": "application/json" } : {})
        },
        ...(body !== undefined ? { body: JSON.stringify(body) } : {})
      });
      const payload = page as Envelope<T> | null;
      if (response.ok && payload) return ok(payload);
      const fieldText = payload?.errors?.map((item) => item.detail ?? item.pointer ?? "").filter(Boolean).join("; ");
      const baseMsg = fieldText || payload?.detail || `Request failed: HTTP ${response.status}`;
      return err(httpError(response.status, payload, payload?.traceId ? `${baseMsg} (trace ${payload.traceId})` : baseMsg));
    } catch (e) {
      return err(e instanceof Error ? e : new Error(String(e)));
    }
  }
}
