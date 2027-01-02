import { httpError } from "../../../shared/errors/problem";
import { Result, ok, err } from "../../../shared/client-kernel/index";
import { newIdempotencyKey } from "../../../shared/utils.keys";

const EVALUATE_PATH = "/api/v1/autoscaling/plans:evaluate";

export type ReplicaWriter = "HPA" | "KEDA" | "NONE";
export type ScalingEnvironment = "PRODUCTION" | "NON_PRODUCTION";
export type VPAMode = "OFF" | "RECOMMEND_ONLY" | "IN_PLACE_OR_RECREATE";
export type SignalState = "AVAILABLE" | "UNAVAILABLE";
export type ViolationSeverity = "PAGE" | "TICKET";

export interface EvaluatePlanInput {
  plan: {
    workload: { namespace: string; name: string; kind: string };
    environment: ScalingEnvironment;
    tier: string;
    replicaWriters: readonly ReplicaWriter[];
    replicasPinnedInGit: boolean;
    minReplicas: number;
    maxReplicas: number;
    zones: number;
    topologySpreadDeclared: boolean;
    scaleToZero: boolean;
    synchronousApi: boolean;
    horizontalMetrics: readonly string[];
    requests: { cpuMilli: string; memoryBytes: string };
    vertical: { mode: VPAMode; metrics: readonly string[] };
    rolloutSurgePods: number;
    canaryPods: number;
  };
  policy: {
    tier: string;
    minReplicasFloor: number;
    minZones: number;
    scaleToZero: boolean;
    topologySpread: boolean;
    tierCritical: boolean;
  };
  ceilings: {
    quotaCpuMilli: string;
    quotaPods: string;
    nodePoolMaxPods: string;
    ipHeadroomPods: string;
    budgetMaxPods: string;
  };
  signal: {
    state: SignalState;
    currentReplicas: number;
    proposedReplicas: number;
  };
  cluster: {
    spot: {
      onSpot: boolean;
      classAllowedOnSpot: boolean;
      stateful: boolean;
      shutdownSeconds: number;
      effectiveGraceSeconds: number;
      statefulBudgetSeconds: number;
      standardNonGpuPoolPresent: boolean;
    };
    reservation: {
      reserved: boolean;
      fallbackClassesListed: boolean;
    };
    ip: {
      nodePoolMaxNodes: string;
      podsPerNodeRange: string;
      podRangeSize: string;
    };
    disruption: {
      allowedDisruptions: number;
      unhealthyPodEviction: string;
      barePods: number;
    };
    canary: {
      enabled: boolean;
      analysisPerRevision: boolean;
      dynamicStableScale: boolean;
      trafficRouting: boolean;
    };
    budget: {
      currency: string;
      projectedMaxSpendMinor: string;
      tenantBudgetMinor: string;
      overrunApproved: boolean;
    };
    migAutoscalerEnabled: boolean;
    scalingEventsRetained: boolean;
    database: {
      talksToDatabase: boolean;
      perPodPoolSize: number;
      dbConnectionBudget: number;
      automatedVerticalScaleRequested: boolean;
      inScheduledMaintenanceWindow: boolean;
      operatorApprovalRecorded: boolean;
      storageAutoIncreaseLimit: string;
      usesTransactionPooler: boolean;
      requiresSessionState: boolean;
    };
    ingestion: {
      backbone: "" | "KAFKA" | "PUBSUB";
      topicPartitions: number;
      consumerMaxReplicas: number;
      consumerMinReplicas: number;
      dualMetricConfigured: boolean;
      signal: "" | "BACKLOG" | "OLDEST_AGE" | "LAG" | "ACK_RATE" | "CPU_ONLY";
      deadLetterConfigured: boolean;
      limitToPartitionsWithLag: boolean;
      invalidOffsetDecided: boolean;
    };
    serverless: {
      httpScaleToZero: boolean;
      behindInterceptor: boolean;
      coldStartSeconds: number;
      coldStartBudgetSeconds: number;
      toleratesReconnectStorm: boolean;
    };
  };
}

export interface ScalingViolationModel {
  invariant: string;
  code: string;
  severity: ViolationSeverity;
  message: string;
}

export interface ScalingEvaluationModel {
  allowed: boolean;
  violations: readonly ScalingViolationModel[];
}

interface Envelope<T> {
  data?: T;
  code?: string;
  detail?: string;
  traceId?: string;
}

function buildAuthHeaders(token: string): Record<string, string> {
  try {
    const part = token.split(".")[1] ?? "";
    const claims = JSON.parse(atob(part.replaceAll("-", "+").replaceAll("_", "/"))) as { tenantId?: string };
    return {
      Authorization: `Bearer ${token}`,
      ...(claims.tenantId ? { "X-Tenant-Id": claims.tenantId } : {})
    };
  } catch {
    return { Authorization: `Bearer ${token}` };
  }
}

export class AutoscalingHttpAdapter {
  constructor(private readonly baseUrl: string) {}

  public async evaluatePlan(token: string, input: EvaluatePlanInput): Promise<Result<ScalingEvaluationModel, Error>> {
    try {
      const response = await fetch(`${this.baseUrl}${EVALUATE_PATH}`, {
        method: "POST",
        headers: {
          ...buildAuthHeaders(token),
          "Content-Type": "application/json",
          "Idempotency-Key": newIdempotencyKey()
        },
        body: JSON.stringify(input)
      });
      const payload = (await response.json().catch(() => null)) as Envelope<ScalingEvaluationModel> | null;
      if (response.ok && payload && payload.data !== undefined) {
        return ok(payload.data);
      }
      const message = payload?.detail ?? `Request failed: HTTP ${response.status}`;
      return err(httpError(response.status, payload, payload?.traceId ? `${message} (trace ${payload.traceId})` : message));
    } catch (e) {
      return err(e instanceof Error ? e : new Error(String(e)));
    }
  }
}
