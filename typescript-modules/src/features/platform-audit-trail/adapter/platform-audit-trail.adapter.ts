import { httpError } from "../../../shared/errors/problem";
import { Result, ok, err } from "../../../shared/client-kernel/index";
import { newIdempotencyKey } from "../../../shared/utils.keys";

const BASE = "/api/v1/audit/events";
const SUMMARY = "/api/v1/audit/summary";
const RETENTION = "/api/v1/audit/retention";
const EXPORT = "/api/v1/audit/export";

export type AuditTier = 0 | 1;
export type AuditOutcomeStatus = "success" | "failure" | "denied";

export interface AuditActor {
  subject_id: string;
  session_id?: string;
  user_agent?: string;
  ingress_ip?: string;
  tenant_id?: string;
}

export interface AuditAction {
  service?: string;
  method?: string;
  verb: string;
  api_version?: string;
}

export interface AuditTarget {
  type: string;
  resource_id: string;
  tenant_id?: string;
  environment?: string;
}

export interface AuditOutcome {
  status: AuditOutcomeStatus | string;
  http_code?: number;
  error_code?: string;
  latency_ms?: number;
}

export interface AuditEventData {
  actor: AuditActor;
  action: AuditAction;
  target: AuditTarget;
  outcome: AuditOutcome;
  category?: string;
  sensitive?: boolean;
  before?: Record<string, unknown>;
  after?: Record<string, unknown>;
}

export interface AuditEventView {
  id: string;
  type: string;
  source: string;
  subject?: string;
  time: string;
  tier: AuditTier;
  correlationId?: string;
  redacted: boolean;
  data: AuditEventData;
}

export interface AuditEventPage {
  items: readonly AuditEventView[];
  nextCursor: string;
  hasMore: boolean;
}

export interface AuditSummary {
  total: number;
  sensitive: number;
  categories: ReadonlyArray<{ category: string; count: number }>;
  retentionDays: number | null;
  retentionVersion: number;
}

export type AuditExportFormat = "csv" | "json";

export interface AuditExportFile {
  content: Blob;
  nextCursor: string;
}

export interface AuditListFilter {
  category?: string;
  sensitive?: boolean;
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

export class PlatformAuditTrailHttpAdapter {
  constructor(private readonly baseUrl: string) {}

  public async listEvents(token: string, cursor = "", filter: AuditListFilter = {}): Promise<Result<AuditEventPage, Error>> {
    const query = new URLSearchParams({ order: "desc" });
    if (cursor) query.set("cursor", cursor);
    if (filter.category) query.set("category", filter.category);
    if (filter.sensitive) query.set("sensitive", "true");
    const res = await this.call<AuditEventView[]>(token, `${BASE}?${query.toString()}`);
    if (!res.success) return res;
    return ok({
      items: res.data.data ?? [],
      nextCursor: res.data.meta?.page?.nextCursor ?? "",
      hasMore: Boolean(res.data.meta?.page?.hasMore)
    });
  }

  public async exportEvents(token: string, format: AuditExportFormat, filter: AuditListFilter = {}, cursor = ""): Promise<Result<AuditExportFile, Error>> {
    const query = new URLSearchParams({ format });
    if (cursor) query.set("cursor", cursor);
    if (filter.category) query.set("category", filter.category);
    if (filter.sensitive) query.set("sensitive", "true");
    try {
      const tenantId = decodeTenantFromJwt(token);
      const response = await fetch(`${this.baseUrl}${EXPORT}?${query.toString()}`, {
        headers: { Authorization: `Bearer ${token}`, ...(tenantId ? { "X-Tenant-Id": tenantId } : {}) }
      });
      if (!response.ok) {
        const payload = (await response.json().catch(() => null)) as Envelope<never> | null;
        return err(httpError(response.status, payload, payload?.detail ?? `Export failed: HTTP ${response.status}`));
      }
      return ok({ content: await response.blob(), nextCursor: response.headers.get("X-Next-Cursor") ?? "" });
    } catch (e) {
      return err(e instanceof Error ? e : new Error(String(e)));
    }
  }

  public async summary(token: string): Promise<Result<AuditSummary, Error>> {
    const res = await this.call<AuditSummary>(token, SUMMARY);
    if (!res.success) return res;
    return res.data.data ? ok(res.data.data) : err(new Error("Audit summary response had no data"));
  }

  public async setRetention(token: string, days: number, version: number): Promise<Result<null, Error>> {
    const res = await this.call<unknown>(token, RETENTION, {
      method: "PUT",
      headers: { "Content-Type": "application/json", "If-Match": `"${version}"`, "Idempotency-Key": newIdempotencyKey() },
      body: JSON.stringify({ retentionDays: days })
    });
    return res.success ? ok(null) : res;
  }

  private async call<T>(token: string, path: string, init: { method?: string; headers?: Record<string, string>; body?: string } = {}): Promise<Result<Envelope<T>, Error>> {
    try {
      const tenantId = decodeTenantFromJwt(token);
      const response = await fetch(`${this.baseUrl}${path}`, {
        method: init.method ?? "GET",
        body: init.body,
        headers: {
          ...init.headers,
          Authorization: `Bearer ${token}`,
          ...(tenantId ? { "X-Tenant-Id": tenantId } : {})
        }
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
