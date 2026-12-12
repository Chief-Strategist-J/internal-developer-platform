import { Result, ok, err } from "../../../shared/client-kernel/index";

const BASE = "/api/v1/audit/events";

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

  public async listEvents(token: string, cursor = ""): Promise<Result<AuditEventPage, Error>> {
    try {
      const tenantId = decodeTenantFromJwt(token);
      const url = cursor ? `${this.baseUrl}${BASE}?cursor=${encodeURIComponent(cursor)}` : `${this.baseUrl}${BASE}`;
      const response = await fetch(url, {
        method: "GET",
        headers: {
          Authorization: `Bearer ${token}`,
          ...(tenantId ? { "X-Tenant-Id": tenantId } : {})
        }
      });
      const payload = (await response.json().catch(() => null)) as Envelope<AuditEventView[]> | null;
      if (response.ok && payload) {
        return ok({
          items: payload.data ?? [],
          nextCursor: payload.meta?.page?.nextCursor ?? "",
          hasMore: Boolean(payload.meta?.page?.hasMore)
        });
      }
      const fieldText = payload?.errors?.map((item) => item.detail ?? item.pointer ?? "").filter(Boolean).join("; ");
      const baseMsg = fieldText || payload?.detail || `Request failed: HTTP ${response.status}`;
      return err(new Error(payload?.traceId ? `${baseMsg} (trace ${payload.traceId})` : baseMsg));
    } catch (e) {
      return err(e instanceof Error ? e : new Error(String(e)));
    }
  }
}
