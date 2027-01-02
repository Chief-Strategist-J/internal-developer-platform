import { httpError } from "../../../shared/errors/problem";
import { Result, ok, err } from "../../../shared/client-kernel/index";
import { newIdempotencyKey } from "../../../shared/utils.keys";
import { fetchAllPages } from "../../../shared/utils.pages";

const RECON_PATH = "/api/v1/reconciliations";
const SECRETS_CONFIG_PATH = "/api/v1/gitops/secrets/config";
const SECRETS_VALIDATE_PATH = "/api/v1/gitops/secrets/validate";
const FLEET_ROLLOUT_PATH = "/api/v1/gitops/fleet/rollout";
const WEBHOOK_SECRET_PATH = "/api/v1/gitops/webhook-secret";

export interface WebhookSecretModel {
  configured: boolean;
  updatedAt?: string;
  version: number;
}

export type SyncPhase =
  | "PENDING"
  | "SYNCING"
  | "SYNCED"
  | "FAILED"
  | "DRIFT_DETECTED"
  | "ROLLING_BACK";

export type HealthStatus =
  | "HEALTHY"
  | "PROGRESSING"
  | "DEGRADED"
  | "MISSING"
  | "UNKNOWN";

export type SecretMechanismType =
  | "SEALED_SECRETS"
  | "EXTERNAL_SECRETS_OPERATOR"
  | "SECRETS_STORE_CSI_DRIVER";

export type ClusterRing = "CANARY" | "STAGING" | "PROD_WAVE_1" | "PROD_WAVE_2";

export interface RollbackResultModel {
  previousRevision: string;
  restoredRevision: string;
  reason: string;
  success: boolean;
}

export interface ReconciliationRecordModel {
  id: string;
  tenantId: string;
  serviceId: string;
  appName: string;
  targetRevision: string;
  currentRevision: string;
  lastKnownGoodRevision?: string;
  lastFailedSha?: string;
  syncPhase: SyncPhase;
  healthStatus: HealthStatus;
  rollbackTriggered: boolean;
  rollbackDetails?: RollbackResultModel;
  idempotencyKey: string;
  version: number;
  createdAt: string;
  updatedAt: string;
}

export interface ReconciliationPage {
  items: readonly ReconciliationRecordModel[];
  nextCursor: string;
}

export interface TriggerSyncInput {
  id?: string;
  tenantId?: string;
  serviceId: string;
  appName: string;
  targetRevision: string;
  prune: boolean;
  dryRun: boolean;
  isManualSync?: boolean;
  idempotencyKey?: string;
}

export interface SyncResultModel {
  reconciliation: ReconciliationRecordModel;
  appliedHooks: number;
  message: string;
}

export interface ClassifiedDriftItem {
  resourceKind: string;
  resourceName: string;
  namespace: string;
  classification: string;
  liveValue?: string;
  desiredValue?: string;
  fieldPath?: string;
  isRuntimeIgnored: boolean;
}

export interface DetailedDriftReportModel {
  appName: string;
  targetRevision: string;
  hasDrift: boolean;
  items: readonly ClassifiedDriftItem[];
  totalDriftCount: number;
  ignoredCount: number;
  canAutoSync: boolean;
}

export interface SecretBackendConfigModel {
  tenantId: string;
  mechanism: SecretMechanismType;
  vaultEndpoint?: string;
  clusterScope?: string;
  secretStoreRef?: string;
  csiDriverName?: string;
  encryptionKeyRef?: string;
  enabled: boolean;
}

export interface SecretSyncValidationResult {
  allowed: boolean;
  mechanism: SecretMechanismType;
  reason: string;
  violationCode?: string;
}

export interface FleetRolloutTarget {
  clusterName: string;
  ring: ClusterRing;
  namespace: string;
  projectName: string;
}

export interface FleetRolloutInput {
  tenantId?: string;
  appName: string;
  targetRevision: string;
  targets: readonly FleetRolloutTarget[];
}

export interface FleetTargetResult {
  clusterName: string;
  ring: ClusterRing;
  syncPhase: SyncPhase;
  healthStatus: HealthStatus;
  error?: string;
}

export interface FleetRolloutResultModel {
  appName: string;
  targetRevision: string;
  halted: boolean;
  haltedRing?: ClusterRing;
  results: readonly FleetTargetResult[];
}

interface Envelope<T> {
  data?: T;
  code?: string;
  detail?: string;
  traceId?: string;
  meta?: { page?: { nextCursor?: string } };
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

export class GitOpsReconciliationHttpAdapter {
  constructor(private readonly baseUrl: string) {}

  public async listReconciliations(
    token: string,
    opts?: { serviceId?: string; syncPhase?: string; cursor?: string }
  ): Promise<Result<ReconciliationPage, Error>> {
    const params = new URLSearchParams();
    if (opts?.serviceId) params.set("serviceId", opts.serviceId);
    if (opts?.syncPhase) params.set("syncPhase", opts.syncPhase);
    if (opts?.cursor) params.set("cursor", opts.cursor);
    const qs = params.toString();
    const res = await this.call<ReconciliationRecordModel[]>(token, "GET", qs ? `${RECON_PATH}?${qs}` : RECON_PATH);
    if (!res.success) return res;
    return ok({
      items: res.data.data ?? [],
      nextCursor: res.data.meta?.page?.nextCursor ?? ""
    });
  }

  public async getReconciliation(token: string, id: string): Promise<Result<ReconciliationRecordModel, Error>> {
    const res = await this.call<ReconciliationRecordModel>(token, "GET", `${RECON_PATH}/${encodeURIComponent(id)}`);
    if (!res.success) return res;
    return res.data.data ? ok(res.data.data) : err(new Error("Empty reconciliation response"));
  }

  public async getDriftDiff(token: string, id: string): Promise<Result<DetailedDriftReportModel, Error>> {
    const res = await this.call<DetailedDriftReportModel>(token, "GET", `${RECON_PATH}/${encodeURIComponent(id)}/diff`);
    if (!res.success) return res;
    return res.data.data ? ok(res.data.data) : err(new Error("Empty drift report"));
  }

  public async triggerSync(token: string, input: TriggerSyncInput): Promise<Result<SyncResultModel, Error>> {
    const idempotencyKey = input.idempotencyKey || newIdempotencyKey();
    const res = await this.call<SyncResultModel>(token, "POST", RECON_PATH, { ...input, idempotencyKey }, idempotencyKey);
    if (!res.success) return res;
    return res.data.data ? ok(res.data.data) : err(new Error("Empty sync response"));
  }

  public async getSecretConfig(token: string): Promise<Result<SecretBackendConfigModel, Error>> {
    const res = await this.call<SecretBackendConfigModel>(token, "GET", SECRETS_CONFIG_PATH);
    if (!res.success) return res;
    return res.data.data ? ok(res.data.data) : err(new Error("Empty secret config"));
  }

  public async configureSecretMechanism(token: string, config: SecretBackendConfigModel): Promise<Result<SecretBackendConfigModel, Error>> {
    const res = await this.call<SecretBackendConfigModel>(token, "PUT", SECRETS_CONFIG_PATH, config);
    if (!res.success) return res;
    return res.data.data ? ok(res.data.data) : err(new Error("Empty secret config response"));
  }

  public async validateSecretManifest(
    token: string,
    input: { mechanism: SecretMechanismType; hasPlaintextData: boolean; pluginInjectsValues: boolean }
  ): Promise<Result<SecretSyncValidationResult, Error>> {
    const res = await this.call<SecretSyncValidationResult>(token, "POST", SECRETS_VALIDATE_PATH, input);
    if (!res.success) return res;
    return res.data.data ? ok(res.data.data) : err(new Error("Empty validation response"));
  }

  public async executeFleetRollout(token: string, input: FleetRolloutInput): Promise<Result<FleetRolloutResultModel, Error>> {
    const res = await this.call<FleetRolloutResultModel>(token, "POST", FLEET_ROLLOUT_PATH, input);
    if (!res.success) return res;
    return res.data.data ? ok(res.data.data) : err(new Error("Empty fleet rollout response"));
  }

  public async getWebhookSecret(token: string): Promise<Result<WebhookSecretModel, Error>> {
    return this.webhookSecret(token, "GET");
  }

  public async saveWebhookSecret(token: string, secret: string, current: WebhookSecretModel): Promise<Result<WebhookSecretModel, Error>> {
    return this.webhookSecret(token, "PUT", { secret }, current);
  }

  public async removeWebhookSecret(token: string, current: WebhookSecretModel): Promise<Result<WebhookSecretModel, Error>> {
    return this.webhookSecret(token, "DELETE", undefined, current);
  }

  private async webhookSecret(token: string, method: string, body?: unknown, current?: WebhookSecretModel): Promise<Result<WebhookSecretModel, Error>> {
    const ifMatch = current?.configured ? `"${current.version}"` : undefined;
    const res = await this.call<WebhookSecretModel>(token, method, WEBHOOK_SECRET_PATH, body, undefined, ifMatch);
    if (!res.success) return res;
    return res.data.data ? ok(res.data.data) : err(new Error("Empty webhook secret response"));
  }

  private async call<T>(
    token: string,
    method: string,
    path: string,
    body?: unknown,
    idempotencyKey?: string,
    ifMatch?: string
  ): Promise<Result<Envelope<T>, Error>> {
    try {
      const needsIdempotency = method === "POST" || method === "PUT" || method === "PATCH";
      const { response, body: pages } = await fetchAllPages(`${this.baseUrl}${path}`, {
        method,
        headers: {
          ...buildAuthHeaders(token),
          ...(needsIdempotency ? { "Idempotency-Key": idempotencyKey ?? newIdempotencyKey() } : {}),
          ...(body !== undefined ? { "Content-Type": "application/json" } : {}),
          ...(ifMatch ? { "If-Match": ifMatch } : {})
        },
        ...(body !== undefined ? { body: JSON.stringify(body) } : {})
      });
      const payload = pages as Envelope<T> | null;
      if (response.ok && payload) {
        return ok(payload);
      }
      const message = payload?.detail ?? `Request failed: HTTP ${response.status}`;
      return err(httpError(response.status, payload, payload?.traceId ? `${message} (trace ${payload.traceId})` : message));
    } catch (e) {
      return err(e instanceof Error ? e : new Error(String(e)));
    }
  }
}

export { GitOpsReconciliationHttpAdapter as GitopsReconciliationHttpAdapter };
