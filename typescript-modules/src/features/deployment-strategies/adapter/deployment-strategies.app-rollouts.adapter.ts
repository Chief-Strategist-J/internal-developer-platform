import { httpError } from "../../../shared/errors/problem";
import { type Result, ok, err } from "../../../shared/client-kernel/index";
import { NETWORK_ENDPOINTS } from "../../../shared/constants/network.constants";
import { newIdempotencyKey } from "../../../shared/utils.keys";
import { fetchAllPages } from "../../../shared/utils.pages";
import { rolloutErrorMessage } from "../models/deployment-strategies.messages";
import { buildAuthHeaders, type RolloutStatus } from "./deployment-strategies.adapter";
import type { Destination, RolloutAction } from "../models/deployment-strategies.app-rollout";

export interface AppRollout {
  id: string;
  appId: string;
  planId: string;
  environment: string;
  clusterId: string;
  namespace: string;
  workloadId: string;
  targetImage: string;
  status: RolloutStatus;
  currentStepIndex: number;
  currentWeightPct: number;
  errorMessage?: string;
  version: number;
  updatedAt: string;
}

export interface CreateAppRolloutInput {
  planId: string;
  environment: string;
  clusterId: string;
  namespace: string;
  workloadId?: string;
  targetImage?: string;
  deployRunId?: string;
}

export interface RolloutMetric { metricName: string; measuredValue: number; thresholdValue: number; verdict: string; createdAt: string }
export interface RolloutEvent { id: string; type: string; fromStatus?: string; toStatus: string; weightPct: number; detail?: string; actorId: string; occurredAt: string }

export interface AppRolloutDetail {
  rollout: AppRollout;
  destinations: readonly Destination[];
  destinationsError: string;
  metrics: readonly RolloutMetric[];
  events: readonly RolloutEvent[];
}

interface Envelope<T> { data?: T; traceId?: string }
interface Send { method: string; body?: unknown; headers?: Record<string, string> }

export class AppRolloutsHttpAdapter {
  constructor(private readonly baseUrl: string) {}

  private url(template: string, appId: string, id = ""): string {
    return this.baseUrl + template.replace("{appId}", encodeURIComponent(appId)).replace("{id}", encodeURIComponent(id));
  }

  private async call<T>(token: string, url: string, send: Send = { method: "GET" }): Promise<Result<T, Error>> {
    try {
      const { response, body } = await fetchAllPages(url, {
        method: send.method,
        headers: {
          ...buildAuthHeaders(token),
          ...(send.body === undefined ? {} : { "Content-Type": "application/json" }),
          ...(send.method === "POST" ? { "Idempotency-Key": newIdempotencyKey() } : {}),
          ...send.headers
        },
        ...(send.body === undefined ? {} : { body: JSON.stringify(send.body) })
      });
      const payload = body as Envelope<T> | null;
      if (response.ok && payload?.data !== undefined) return ok(payload.data);
      return err(httpError(response.status, payload, rolloutErrorMessage(response.status, payload?.traceId)));
    } catch (e) {
      return err(new Error(rolloutErrorMessage(0)));
    }
  }

  public list(token: string, appId: string): Promise<Result<AppRollout[], Error>> {
    return this.call(token, this.url(NETWORK_ENDPOINTS.appRollouts, appId));
  }

  public create(token: string, appId: string, input: CreateAppRolloutInput): Promise<Result<{ id: string }, Error>> {
    return this.call(token, this.url(NETWORK_ENDPOINTS.appRollouts, appId), { method: "POST", body: input });
  }

  public async detail(token: string, appId: string, id: string): Promise<Result<AppRolloutDetail, Error>> {
    const get = <T,>(template: string) => this.call<T>(token, this.url(template, appId, id));
    const [rollout, status, metrics, events] = await Promise.all([
      get<AppRollout>(NETWORK_ENDPOINTS.appRolloutByID),
      get<{ destinations?: Destination[] }>(NETWORK_ENDPOINTS.appRolloutStatus),
      get<RolloutMetric[]>(NETWORK_ENDPOINTS.appRolloutMetrics),
      get<RolloutEvent[]>(NETWORK_ENDPOINTS.appRolloutEvents)
    ]);
    if (!rollout.success) return rollout;
    if (!metrics.success) return metrics;
    if (!events.success) return events;
    return ok({
      rollout: rollout.data,
      destinations: status.success ? status.data.destinations ?? [] : [],
      destinationsError: status.success ? "" : status.error.message,
      metrics: metrics.data,
      events: events.data
    });
  }

  public setTraffic(token: string, rollout: AppRollout, destinations: readonly Destination[]): Promise<Result<unknown, Error>> {
    return this.call(token, this.url(NETWORK_ENDPOINTS.appRolloutTraffic, rollout.appId, rollout.id), {
      method: "PUT",
      body: { destinations },
      headers: { "If-Match": `"${rollout.version}"` }
    });
  }

  public act(token: string, rollout: AppRollout, action: RolloutAction, reason: string): Promise<Result<AppRollout, Error>> {
    const templates: Record<RolloutAction, string> = {
      pause: NETWORK_ENDPOINTS.appRolloutPause,
      resume: NETWORK_ENDPOINTS.appRolloutResume,
      promote: NETWORK_ENDPOINTS.appRolloutPromote,
      abort: NETWORK_ENDPOINTS.appRolloutAbort,
      rollback: NETWORK_ENDPOINTS.appRolloutRollback
    };
    return this.call(token, this.url(templates[action], rollout.appId, rollout.id), {
      method: "POST",
      ...(needsReason(action) ? { body: { reason } } : {})
    });
  }
}

const needsReason = (action: RolloutAction) => action === "abort" || action === "rollback";
