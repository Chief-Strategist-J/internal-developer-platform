import { Result, ok, err } from "../../../shared/client-kernel/index";
import { newIdempotencyKey } from "../../../shared/utils.keys";
import { fetchAllPages } from "../../../shared/utils.pages";

const PLANS_PATH = "/api/v1/deployment-strategies/plans";
const ROLLOUTS_PATH = "/api/v1/deployment-strategies/rollouts";

export type StrategyType = "CANARY" | "BLUE_GREEN" | "PROGRESSIVE_MESH";

export type RolloutStatus =
  | "INITIALIZING"
  | "ROUTING_STEP"
  | "ANALYZING"
  | "PAUSED"
  | "PROMOTING"
  | "COMPLETED"
  | "ABORTING"
  | "ABORTED";

export interface CanaryStep {
  stepIndex: number;
  weightPct: number;
  pauseDuration: number;
  metrics: readonly string[];
}

export interface RolloutPlanModel {
  id: string;
  publicId: string;
  tenantId: string;
  name: string;
  strategyType: StrategyType;
  steps: readonly CanaryStep[];
  failureThreshold: number;
  minSamples?: number;
  replicas?: number;
  correlationId: string;
  version: number;
  createdAt: string;
  updatedAt: string;
}

export interface CreateRolloutPlanInput {
  tenantId?: string;
  name: string;
  strategyType: StrategyType;
  steps: readonly CanaryStep[];
  failureThreshold: number;
  minSamples?: number;
  replicas?: number;
}

export interface RolloutExecutionModel {
  id: string;
  publicId: string;
  tenantId: string;
  planId: string;
  workloadId: string;
  targetImage: string;
  status: RolloutStatus;
  currentStepIndex: number;
  currentWeightPct: number;
  errorMessage: string;
  correlationId: string;
  version: number;
  createdAt: string;
  updatedAt: string;
}

export interface StartRolloutInput {
  tenantId?: string;
  planId: string;
  deployRunId?: string;
  workloadId?: string;
  targetImage?: string;
  migrationMetadata?: string;
}

interface Envelope<T> {
  data?: T;
  code?: string;
  detail?: string;
  traceId?: string;
}

// W3C trace context: a new trace per request, sampled.
function traceparent(): string {
  const hex = () => newIdempotencyKey().replaceAll("-", "");
  return `00-${hex()}-${hex().slice(16)}-01`;
}

export function buildAuthHeaders(token: string): Record<string, string> {
  const trace = { traceparent: traceparent() };
  try {
    const part = token.split(".")[1] ?? "";
    const claims = JSON.parse(atob(part.replaceAll("-", "+").replaceAll("_", "/"))) as { tenantId?: string };
    return {
      ...trace,
      Authorization: `Bearer ${token}`,
      ...(claims.tenantId ? { "X-Tenant-Id": claims.tenantId } : {})
    };
  } catch {
    return { ...trace, Authorization: `Bearer ${token}` };
  }
}

export class DeploymentStrategiesHttpAdapter {
  constructor(private readonly baseUrl: string) {}

  public async listRollouts(token: string): Promise<Result<readonly RolloutExecutionModel[], Error>> {
    const res = await this.call<RolloutExecutionModel[]>(token, ROLLOUTS_PATH);
    if (!res.success) return res;
    return ok(res.data ?? []);
  }

  public getRollout(token: string, executionId: string): Promise<Result<RolloutExecutionModel, Error>> {
    return this.call<RolloutExecutionModel>(token, `${ROLLOUTS_PATH}/${encodeURIComponent(executionId)}`);
  }

  public listPlans(token: string): Promise<Result<readonly RolloutPlanModel[], Error>> {
    return this.call<RolloutPlanModel[]>(token, PLANS_PATH);
  }

  public createPlan(token: string, input: CreateRolloutPlanInput): Promise<Result<RolloutPlanModel, Error>> {
    return this.call<RolloutPlanModel>(token, PLANS_PATH, input);
  }

  public startRollout(token: string, input: StartRolloutInput): Promise<Result<RolloutExecutionModel, Error>> {
    return this.call<RolloutExecutionModel>(token, ROLLOUTS_PATH, input);
  }

  private async call<T>(token: string, path: string, body?: unknown): Promise<Result<T, Error>> {
    try {
      const { response, body: page } = await fetchAllPages(`${this.baseUrl}${path}`, {
        method: body ? "POST" : "GET",
        headers: {
          ...buildAuthHeaders(token),
          ...(body ? { "Content-Type": "application/json", "Idempotency-Key": newIdempotencyKey() } : {})
        },
        ...(body ? { body: JSON.stringify(body) } : {})
      });
      const payload = page as Envelope<T> | null;
      if (response.ok && payload && payload.data !== undefined) {
        return ok(payload.data);
      }
      const message = payload?.detail ?? `Request failed: HTTP ${response.status}`;
      return err(new Error(payload?.traceId ? `${message} (trace ${payload.traceId})` : message));
    } catch (e) {
      return err(e instanceof Error ? e : new Error(String(e)));
    }
  }
}
