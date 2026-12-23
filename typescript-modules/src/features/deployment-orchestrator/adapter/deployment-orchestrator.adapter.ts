import { ok, err, Result } from "../../../shared/client-kernel/index";
import { newIdempotencyKey } from "../../../shared/utils.keys";
import { DEPLOYMENT_RULE_MESSAGES } from "../models/deployment-orchestrator.descriptions";
import { BuildOptionsWire, BuildSettingsWire, DeployRunRequestModel, DeploymentRunModel } from "../models/deployment-orchestrator.model";
import { fetchAllPages } from "../../../shared/utils.pages";

/** Go serialises a nil slice as "stages": null, so every decoded run passes through here. */
export function decodeRun(wire: DeploymentRunModel): DeploymentRunModel {
  return { ...wire, stages: wire.stages ?? [] };
}

export interface DeploymentOrchestratorApiPort {
  triggerDeployment(input: DeployRunRequestModel, token: string, traceId?: string, idempotencyKey?: string): Promise<Result<DeploymentRunModel, Error>>;
  listDeployments(tenantId: string, token: string, traceId?: string): Promise<Result<DeploymentRunModel[], Error>>;
  getDeploymentById(id: string, tenantId: string, token: string, traceId?: string): Promise<Result<DeploymentRunModel, Error>>;
  rollbackDeployment(id: string, reason: string, token: string, idempotencyKey?: string): Promise<Result<DeploymentRunModel, Error>>;
  getBuildOptions(token: string): Promise<Result<BuildOptionsWire, Error>>;
  getBuildSettings(token: string): Promise<Result<BuildSettingsWire, Error>>;
  saveBuildSettings(imageRepositoryPrefix: string, version: number, token: string): Promise<Result<BuildSettingsWire, Error>>;
}

export class DeploymentOrchestratorHttpAdapter implements DeploymentOrchestratorApiPort {
  private readonly baseUrl: string;

  constructor(baseUrl: string) {
    this.baseUrl = baseUrl;
  }

  public async triggerDeployment(input: DeployRunRequestModel, token: string, traceId?: string, idempotencyKey?: string): Promise<Result<DeploymentRunModel, Error>> {
    try {
      const response = await fetch(`${this.baseUrl}/api/v1/deployments`, {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          "Authorization": `Bearer ${token}`,
          "Idempotency-Key": idempotencyKey ?? newIdempotencyKey(),
          "X-Trace-Id": traceId ?? "00-fe-orchestrator-deploy"
        },
        body: JSON.stringify(input)
      });
      const envelope = await response.json().catch(() => ({})) as { data?: DeploymentRunModel; error?: string; detail?: string; title?: string; code?: string; errors?: { rule?: string }[] };
      if (!response.ok || !envelope.data) {
        return err(Object.assign(new Error(DEPLOYMENT_RULE_MESSAGES[envelope.errors?.[0]?.rule ?? ""] ?? envelope.detail ?? envelope.error ?? envelope.title ?? `Failed to trigger deployment: HTTP ${response.status}`), { code: envelope.code ?? "" }));
      }
      return ok(decodeRun(envelope.data));
    } catch (e) {
      return err(e instanceof Error ? e : new Error(String(e)));
    }
  }

  /** 201 creates a rollback run, 200 returns the rollback that already exists for this run. */
  public async rollbackDeployment(id: string, reason: string, token: string, idempotencyKey?: string): Promise<Result<DeploymentRunModel, Error>> {
    try {
      const response = await fetch(`${this.baseUrl}/api/v1/deployments/${encodeURIComponent(id)}/rollback`, {
        method: "POST",
        headers: { "Content-Type": "application/json", "Authorization": `Bearer ${token}`, "Idempotency-Key": idempotencyKey ?? newIdempotencyKey() },
        body: JSON.stringify({ reason })
      });
      const envelope = await response.json().catch(() => ({})) as { data?: DeploymentRunModel; detail?: string; title?: string; errors?: { rule?: string }[] };
      if (!response.ok || !envelope.data) {
        return err(new Error(DEPLOYMENT_RULE_MESSAGES[envelope.errors?.[0]?.rule ?? ""] ?? envelope.detail ?? envelope.title ?? `Rollback failed: HTTP ${response.status}`));
      }
      return ok(decodeRun(envelope.data));
    } catch (e) {
      return err(e instanceof Error ? e : new Error(String(e)));
    }
  }

  public async getBuildOptions(token: string): Promise<Result<BuildOptionsWire, Error>> {
    try {
      const response = await fetch(`${this.baseUrl}/api/v1/deployments/build-options`, { method: "GET", headers: { "Authorization": `Bearer ${token}` } });
      if (!response.ok) {
        return err(new Error(`Failed to read build options: HTTP ${response.status}`));
      }
      const envelope = await response.json() as { data?: BuildOptionsWire };
      return envelope.data ? ok(envelope.data) : err(new Error("Build options response was empty"));
    } catch (e) {
      return err(e instanceof Error ? e : new Error(String(e)));
    }
  }

  public async getBuildSettings(token: string): Promise<Result<BuildSettingsWire, Error>> {
    return this.settingsCall("GET", token);
  }

  public async saveBuildSettings(imageRepositoryPrefix: string, version: number, token: string): Promise<Result<BuildSettingsWire, Error>> {
    return this.settingsCall("PUT", token, { image_repository_prefix: imageRepositoryPrefix, version });
  }

  private async settingsCall(method: "GET" | "PUT", token: string, body?: object): Promise<Result<BuildSettingsWire, Error>> {
    try {
      const response = await fetch(`${this.baseUrl}/api/v1/deployments/settings`, {
        method,
        headers: { "Authorization": `Bearer ${token}`, ...(body ? { "Content-Type": "application/json" } : {}) },
        body: body ? JSON.stringify(body) : undefined
      });
      const envelope = await response.json().catch(() => ({})) as { data?: BuildSettingsWire; detail?: string; error?: string; title?: string };
      if (!response.ok || !envelope.data) {
        return err(new Error(envelope.detail ?? envelope.error ?? envelope.title ?? `Build settings request failed: HTTP ${response.status}`));
      }
      return ok(envelope.data);
    } catch (e) {
      return err(e instanceof Error ? e : new Error(String(e)));
    }
  }

  public async listDeployments(tenantId: string, token: string, traceId?: string): Promise<Result<DeploymentRunModel[], Error>> {
    try {
      const { response, body } = await fetchAllPages(`${this.baseUrl}/api/v1/deployments?tenant_id=${encodeURIComponent(tenantId || "default")}`, {
        method: "GET",
        headers: {
          "Authorization": `Bearer ${token}`,
          "X-Trace-Id": traceId ?? "00-fe-orchestrator-list"
        }
      });
      if (!response.ok) {
        return err(new Error(`Failed to list deployments: HTTP ${response.status}`));
      }
      const envelope = body as { data?: DeploymentRunModel[] };
      return ok((envelope.data ?? []).map(decodeRun));
    } catch (e) {
      return err(e instanceof Error ? e : new Error(String(e)));
    }
  }

  public async getDeploymentById(id: string, tenantId: string, token: string, traceId?: string): Promise<Result<DeploymentRunModel, Error>> {
    try {
      const response = await fetch(`${this.baseUrl}/api/v1/deployments/${encodeURIComponent(id)}?tenant_id=${encodeURIComponent(tenantId || "default")}`, {
        method: "GET",
        headers: {
          "Authorization": `Bearer ${token}`,
          "X-Trace-Id": traceId ?? "00-fe-orchestrator-get"
        }
      });
      const envelope = await response.json() as { data?: DeploymentRunModel; error?: string };
      if (!response.ok || !envelope.data) {
        return err(new Error(envelope.error ?? `Deployment run not found: HTTP ${response.status}`));
      }
      return ok(decodeRun(envelope.data));
    } catch (e) {
      return err(e instanceof Error ? e : new Error(String(e)));
    }
  }
}
