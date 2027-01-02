import { Result, ok, err } from "../../../shared/client-kernel/index";
import { parseProblemPayload } from "../../../shared/errors/problem";
import { newIdempotencyKey } from "../../../shared/utils.keys";
import {
  APP_INCIDENTS_BASE,
  HANDOFFS_BASE,
  HANDOFF_SETTINGS,
  INCIDENTS_BASE,
  formatIfMatch,
  type AppIncidentListQuery,
  type AppIncidentPage,
  type AppIncidentPageWire,
  type CreateHandoffRequest,
  type CreateIncidentRequest,
  type HandoffDTO,
  type HandoffPage,
  type HandoffSettingsDTO,
  type IncidentDTO,
  type IncidentListQuery,
  type IncidentPage,
  type IncidentTimelineEntryDTO,
  type IncidentTimelinePage,
  type PatchIncidentRequest,
  type VersionedIncident
} from "../models/incident-management.model";

interface Envelope<T> {
  success?: boolean;
  statusCode?: number;
  data?: T;
  meta?: {
    traceId?: string;
    requestId?: string;
    correlationId?: string;
    page?: { nextCursor?: string; hasMore?: boolean };
  };
}

interface HttpSuccess<T> {
  payload: Envelope<T>;
  etag: string;
}

export class IncidentApiError extends Error {
  public readonly status?: number;
  public readonly code?: string;
  public readonly traceId?: string;
  public readonly requestId?: string;

  constructor(detail: string, meta?: { status?: number; code?: string; traceId?: string; requestId?: string }) {
    super(meta?.traceId ? `${detail} (trace ${meta.traceId})` : detail);
    this.name = "IncidentApiError";
    this.status = meta?.status;
    this.code = meta?.code;
    this.traceId = meta?.traceId;
    this.requestId = meta?.requestId;
  }
}

function buildQuery(params: Record<string, string | number | undefined>): string {
  const sp = new URLSearchParams();
  for (const [k, v] of Object.entries(params)) {
    if (v !== undefined && v !== "") sp.set(k, String(v));
  }
  const qs = sp.toString();
  return qs ? `?${qs}` : "";
}

function pageMetaOf(payload: Envelope<unknown>): { nextCursor: string; hasMore: boolean } {
  const hasMore = Boolean(payload.meta?.page?.hasMore);
  const nextCursor = hasMore === false ? "" : payload.meta?.page?.nextCursor ?? "";
  return { nextCursor, hasMore };
}

/**
 * Typed HTTP adapter for operator incident-management REST routes.
 * Skips POST /webhooks/alertmanager/v1 (machine-to-machine Alertmanager webhook).
 */
export class IncidentManagementHttpAdapter {
  constructor(private readonly baseUrl: string) {}

  public async listIncidents(token: string, query: IncidentListQuery = {}): Promise<Result<IncidentPage, Error>> {
    const qs = buildQuery({ limit: query.limit, cursor: query.cursor });
    const res = await this.call<IncidentDTO[]>("GET", `${INCIDENTS_BASE}${qs}`, token);
    if (!res.success) return res;
    const { nextCursor, hasMore } = pageMetaOf(res.data.payload);
    return ok({ items: res.data.payload.data ?? [], nextCursor, hasMore });
  }

  public async createIncident(
    token: string,
    req: CreateIncidentRequest,
    idempotencyKey?: string
  ): Promise<Result<VersionedIncident, Error>> {
    const body: CreateIncidentRequest = {
      title: req.title,
      severity: req.severity,
      service: req.service,
      ...(req.cluster !== undefined ? { cluster: req.cluster } : {}),
      ...(req.environment !== undefined ? { environment: req.environment } : {}),
      ...(req.note !== undefined ? { note: req.note } : {})
    };
    const res = await this.call<IncidentDTO>("POST", INCIDENTS_BASE, token, {
      body,
      idempotencyKey: idempotencyKey ?? newIdempotencyKey()
    });
    if (!res.success) return res;
    const incident = res.data.payload.data;
    if (!incident) return err(new IncidentApiError("Missing incident in create response"));
    return ok({ incident, etag: res.data.etag || formatIfMatch(incident.version) });
  }

  public async getIncident(token: string, incidentId: string): Promise<Result<VersionedIncident, Error>> {
    const res = await this.call<IncidentDTO>("GET", `${INCIDENTS_BASE}/${encodeURIComponent(incidentId)}`, token);
    if (!res.success) return res;
    const incident = res.data.payload.data;
    if (!incident) return err(new IncidentApiError("Missing incident in response"));
    return ok({ incident, etag: res.data.etag || formatIfMatch(incident.version) });
  }

  public async patchIncident(
    token: string,
    incidentId: string,
    patch: PatchIncidentRequest,
    ifMatch: number | string,
    idempotencyKey?: string
  ): Promise<Result<VersionedIncident, Error>> {
    const body: PatchIncidentRequest = {
      ...(patch.title !== undefined ? { title: patch.title } : {}),
      ...(patch.severity !== undefined ? { severity: patch.severity } : {}),
      ...(patch.status !== undefined ? { status: patch.status } : {}),
      ...(patch.note !== undefined ? { note: patch.note } : {}),
      ...(patch.commanderUserId !== undefined ? { commanderUserId: patch.commanderUserId } : {})
    };
    const res = await this.call<IncidentDTO>("PATCH", `${INCIDENTS_BASE}/${encodeURIComponent(incidentId)}`, token, {
      body,
      ifMatch: formatIfMatch(ifMatch),
      idempotencyKey: idempotencyKey ?? newIdempotencyKey()
    });
    if (!res.success) return res;
    const incident = res.data.payload.data;
    if (!incident) return err(new IncidentApiError("Missing updated incident in response"));
    return ok({ incident, etag: res.data.etag || formatIfMatch(incident.version) });
  }

  public async getTimeline(
    token: string,
    incidentId: string,
    query: IncidentListQuery = {}
  ): Promise<Result<IncidentTimelinePage, Error>> {
    const qs = buildQuery({ limit: query.limit, cursor: query.cursor });
    const res = await this.call<IncidentTimelineEntryDTO[]>(
      "GET",
      `${INCIDENTS_BASE}/${encodeURIComponent(incidentId)}/timeline${qs}`,
      token
    );
    if (!res.success) return res;
    const { nextCursor, hasMore } = pageMetaOf(res.data.payload);
    return ok({ items: res.data.payload.data ?? [], nextCursor, hasMore });
  }

  public async acknowledgeIncident(
    token: string,
    incidentId: string,
    ifMatch: number | string,
    idempotencyKey?: string
  ): Promise<Result<VersionedIncident, Error>> {
    return this.command("acknowledge", token, incidentId, ifMatch, idempotencyKey);
  }

  public async resolveIncident(
    token: string,
    incidentId: string,
    ifMatch: number | string,
    idempotencyKey?: string
  ): Promise<Result<VersionedIncident, Error>> {
    return this.command("resolve", token, incidentId, ifMatch, idempotencyKey);
  }

  public async listAppIncidents(
    token: string,
    appId: string,
    query: AppIncidentListQuery = {}
  ): Promise<Result<AppIncidentPage, Error>> {
    const qs = buildQuery({ status: query.status, limit: query.limit, cursor: query.cursor });
    const res = await this.call<AppIncidentPageWire>(
      "GET",
      `${APP_INCIDENTS_BASE}/${encodeURIComponent(appId)}/incidents${qs}`,
      token
    );
    if (!res.success) return res;
    const { nextCursor, hasMore } = pageMetaOf(res.data.payload);
    const data = res.data.payload.data;
    return ok({
      items: data?.items ?? [],
      truncated: Boolean(data?.truncated),
      partial: Boolean(data?.partial),
      nextCursor,
      hasMore
    });
  }

  public async listHandoffs(token: string, query: IncidentListQuery = {}): Promise<Result<HandoffPage, Error>> {
    const qs = buildQuery({ limit: query.limit, cursor: query.cursor });
    const res = await this.call<HandoffDTO[]>("GET", `${HANDOFFS_BASE}${qs}`, token);
    if (!res.success) return res;
    return ok({ items: res.data.payload.data ?? [], ...pageMetaOf(res.data.payload) });
  }

  public async getHandoff(token: string, handoffId: string): Promise<Result<HandoffDTO, Error>> {
    return this.handoff("GET", `${HANDOFFS_BASE}/${encodeURIComponent(handoffId)}`, token);
  }

  public async createHandoff(token: string, body: CreateHandoffRequest): Promise<Result<HandoffDTO, Error>> {
    return this.handoff("POST", HANDOFFS_BASE, token, { body, idempotencyKey: newIdempotencyKey() });
  }

  public async getHandoffSettings(token: string): Promise<Result<HandoffSettingsDTO, Error>> {
    return this.settings("GET", token);
  }

  public async saveHandoffSettings(token: string, graceMinutes: number, notifyTarget: string, version: number): Promise<Result<HandoffSettingsDTO, Error>> {
    return this.settings("PUT", token, { body: { graceMinutes, notifyTarget }, ifMatch: `"${version}"`, idempotencyKey: newIdempotencyKey() });
  }

  private async settings(
    method: string,
    token: string,
    options: { body?: unknown; ifMatch?: string; idempotencyKey?: string } = {}
  ): Promise<Result<HandoffSettingsDTO, Error>> {
    const res = await this.call<HandoffSettingsDTO>(method, HANDOFF_SETTINGS, token, options);
    if (!res.success) return res;
    const data = res.data.payload.data;
    return data ? ok(data) : err(new IncidentApiError("Missing handoff settings in response"));
  }

  public async changeHandoff(
    token: string,
    action: "read-back" | "confirm" | "accept",
    current: HandoffDTO,
    extra: { position?: number; ownerUserId?: string } = {}
  ): Promise<Result<HandoffDTO, Error>> {
    return this.handoff("POST", `${HANDOFFS_BASE}:${action}`, token, {
      body: { handoffId: current.handoffId, ...extra },
      ifMatch: formatIfMatch(current.version),
      idempotencyKey: newIdempotencyKey()
    });
  }

  private async handoff(
    method: string,
    path: string,
    token: string,
    options: { body?: unknown; ifMatch?: string; idempotencyKey?: string } = {}
  ): Promise<Result<HandoffDTO, Error>> {
    const res = await this.call<HandoffDTO>(method, path, token, options);
    if (!res.success) return res;
    const data = res.data.payload.data;
    return data ? ok(data) : err(new IncidentApiError("Missing handoff in response"));
  }

  private async command(
    action: "acknowledge" | "resolve",
    token: string,
    incidentId: string,
    ifMatch: number | string,
    idempotencyKey?: string
  ): Promise<Result<VersionedIncident, Error>> {
    const res = await this.call<IncidentDTO>("POST", `${INCIDENTS_BASE}:${action}`, token, {
      body: { incidentId },
      ifMatch: formatIfMatch(ifMatch),
      idempotencyKey: idempotencyKey ?? newIdempotencyKey()
    });
    if (!res.success) return res;
    const incident = res.data.payload.data;
    if (!incident) return err(new IncidentApiError(`Missing incident in ${action} response`));
    return ok({ incident, etag: res.data.etag || formatIfMatch(incident.version) });
  }

  private async call<T>(
    method: string,
    path: string,
    token: string,
    options: { body?: unknown; ifMatch?: string; idempotencyKey?: string } = {}
  ): Promise<Result<HttpSuccess<T>, Error>> {
    try {
      const headers: Record<string, string> = {
        Authorization: `Bearer ${token}`,
        ...(options.idempotencyKey ? { "Idempotency-Key": options.idempotencyKey } : {}),
        ...(options.ifMatch ? { "If-Match": options.ifMatch } : {}),
        ...(options.body !== undefined ? { "Content-Type": "application/json" } : {})
      };
      const response = await fetch(`${this.baseUrl}${path}`, {
        method,
        cache: "no-store",
        headers,
        ...(options.body !== undefined ? { body: JSON.stringify(options.body) } : {})
      });
      const payload = (await response.json().catch(() => null)) as Envelope<T> | Record<string, unknown> | null;
      if (response.ok && payload) {
        return ok({ payload: payload as Envelope<T>, etag: response.headers.get("ETag") ?? "" });
      }
      const problem = parseProblemPayload(
        response.status,
        payload,
        `Request failed: HTTP ${response.status}`
      );
      return err(new IncidentApiError(problem.detail, problem));
    } catch (e) {
      return err(e instanceof Error ? e : new Error(String(e)));
    }
  }
}
