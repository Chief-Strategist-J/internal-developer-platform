import { httpError } from "../../../shared/errors/problem";
import { ok, err, Result } from "../../../shared/client-kernel/index";
import { DecisionRecordApi } from "./deployment-orchestrator.decisions.adapter";
import { newIdempotencyKey } from "../../../shared/utils.keys";
import { DEPLOYMENT_RULE_MESSAGES } from "../models/deployment-orchestrator.descriptions";
import { BuildOptionsWire, BuildSettingsWire, DeployRunRequestModel, DeploymentRunModel } from "../models/deployment-orchestrator.model";
import { fetchAllPages } from "../../../shared/utils.pages";
import { AppDeploymentRow, AppDeploymentWire, AppEnvironmentRow, AppFootprintView, AppSummary, ClusterOption, CLUSTER_RUNTIME_PATHS } from "../models/deployment-orchestrator.app-deployment.model";

/** Go serialises a nil slice as "stages": null, so every decoded run passes through here. */
export function decodeRun(wire: DeploymentRunModel): DeploymentRunModel {
  return { ...wire, stages: wire.stages ?? [] };
}

export interface DeploymentOrchestratorApiPort {
  triggerDeployment(input: DeployRunRequestModel, token: string, idempotencyKey?: string): Promise<Result<DeploymentRunModel, Error>>;
  listDeployments(tenantId: string, token: string): Promise<Result<DeploymentRunModel[], Error>>;
  getDeploymentById(id: string, tenantId: string, token: string): Promise<Result<DeploymentRunModel, Error>>;
  rollbackDeployment(id: string, reason: string, token: string, idempotencyKey?: string): Promise<Result<DeploymentRunModel, Error>>;
  getBuildOptions(token: string): Promise<Result<BuildOptionsWire, Error>>;
  getBuildSettings(token: string): Promise<Result<BuildSettingsWire, Error>>;
  saveBuildSettings(key: string, value: string | boolean, version: number, token: string): Promise<Result<BuildSettingsWire, Error>>;
}

export interface AppDeploymentApiPort {
  readonly decisions: DecisionRecordApi;
  listAppDeployments(token: string): Promise<Result<AppDeploymentRow[], Error>>;
  listApplications(token: string): Promise<Result<AppSummary[], Error>>;
  listEnvironments(appId: string, token: string): Promise<Result<AppEnvironmentRow[], Error>>;
  createAppResource(path: string, body: Record<string, unknown> | undefined, token: string): Promise<Result<true, Error>>;
  listClusters(token: string): Promise<Result<ClusterOption[], Error>>;
  getFootprint(namespace: string, service: string, token: string): Promise<Result<AppFootprintView, Error>>;
  listApprovals(token: string): Promise<Result<AppDeploymentWire[], Error>>;
  decideApproval(dep: AppDeploymentWire, reason: string | null, token: string): Promise<Result<true, Error>>;
}

export class DeploymentOrchestratorHttpAdapter implements DeploymentOrchestratorApiPort, AppDeploymentApiPort {
  private readonly baseUrl: string;
  private readonly pending = new Map<string, Promise<unknown[]>>();
  public readonly decisions: DecisionRecordApi;

  constructor(baseUrl: string) {
    this.baseUrl = baseUrl;
    this.decisions = new DecisionRecordApi(baseUrl);
  }

  public async triggerDeployment(input: DeployRunRequestModel, token: string, idempotencyKey?: string): Promise<Result<DeploymentRunModel, Error>> {
    try {
      const response = await fetch(`${this.baseUrl}/api/v1/deployments`, {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          "Authorization": `Bearer ${token}`,
          "Idempotency-Key": idempotencyKey ?? newIdempotencyKey()
        },
        body: JSON.stringify(input)
      });
      const envelope = await response.json().catch(() => ({})) as { data?: DeploymentRunModel; error?: string; detail?: string; title?: string; code?: string; errors?: { rule?: string }[] };
      if (!response.ok || !envelope.data) {
        return err(Object.assign(httpError(response.status, envelope, DEPLOYMENT_RULE_MESSAGES[envelope.errors?.[0]?.rule ?? ""] ?? envelope.detail ?? envelope.error ?? envelope.title ?? `Failed to trigger deployment: HTTP ${response.status}`), { code: envelope.code ?? "" }));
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
        return err(httpError(response.status, envelope, DEPLOYMENT_RULE_MESSAGES[envelope.errors?.[0]?.rule ?? ""] ?? envelope.detail ?? envelope.title ?? `Rollback failed: HTTP ${response.status}`));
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
        return err(httpError(response.status, null, `Failed to read build options: HTTP ${response.status}`));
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

  public async saveBuildSettings(key: string, value: string | boolean, version: number, token: string): Promise<Result<BuildSettingsWire, Error>> {
    return this.settingsCall("PUT", token, { [key]: value, version });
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
        return err(httpError(response.status, envelope, envelope.detail ?? envelope.error ?? envelope.title ?? `Build settings request failed: HTTP ${response.status}`));
      }
      return ok(envelope.data);
    } catch (e) {
      return err(e instanceof Error ? e : new Error(String(e)));
    }
  }

  public async listDeployments(tenantId: string, token: string): Promise<Result<DeploymentRunModel[], Error>> {
    try {
      const { response, body } = await fetchAllPages(`${this.baseUrl}/api/v1/deployments?tenant_id=${encodeURIComponent(tenantId || "default")}`, {
        method: "GET",
        headers: {
          "Authorization": `Bearer ${token}`
        }
      });
      if (!response.ok) {
        return err(httpError(response.status, null, `Failed to list deployments: HTTP ${response.status}`));
      }
      const envelope = body as { data?: DeploymentRunModel[] };
      return ok((envelope.data ?? []).map(decodeRun));
    } catch (e) {
      return err(e instanceof Error ? e : new Error(String(e)));
    }
  }

  public async listAppDeployments(token: string): Promise<Result<AppDeploymentRow[], Error>> {
    try {
      const apps = await this.listRows<{ id: string; name: string }>("/api/v1/apps", token);
      const rows = await Promise.all(apps.map(async (app) => {
        const found = await this.listRows<AppDeploymentWire>(`/api/v1/apps/${encodeURIComponent(app.id)}/deployments`, token);
        return found.map((dep) => ({ ...dep, appName: app.name }));
      }));
      return ok(rows.flat().sort((a, b) => b.createdAt.localeCompare(a.createdAt)));
    } catch (e) {
      return err(e instanceof Error ? e : new Error(String(e)));
    }
  }

  public async listApplications(token: string): Promise<Result<AppSummary[], Error>> {
    return this.listResult<AppSummary>("/api/v1/apps", token);
  }

  public async listEnvironments(appId: string, token: string): Promise<Result<AppEnvironmentRow[], Error>> {
    return this.listResult<AppEnvironmentRow>(`/api/v1/apps/${encodeURIComponent(appId)}/environments`, token);
  }

  public async listClusters(token: string): Promise<Result<ClusterOption[], Error>> {
    return this.listResult<ClusterOption>(CLUSTER_RUNTIME_PATHS.clusters, token);
  }

  public async getFootprint(namespace: string, service: string, token: string): Promise<Result<AppFootprintView, Error>> {
    try {
      const query = new URLSearchParams({ namespace, service });
      const response = await fetch(`${this.baseUrl}${CLUSTER_RUNTIME_PATHS.footprint}?${query}`, { headers: { "Authorization": `Bearer ${token}` } });
      const envelope = await response.json().catch(() => ({})) as { data?: AppFootprintView; detail?: string; title?: string };
      if (!response.ok || !envelope.data) return err(httpError(response.status, envelope, envelope.detail ?? envelope.title ?? `Request failed: HTTP ${response.status}`));
      return ok(envelope.data);
    } catch (e) {
      return err(e instanceof Error ? e : new Error(String(e)));
    }
  }

  public async listApprovals(token: string): Promise<Result<AppDeploymentWire[], Error>> {
    return this.listResult<AppDeploymentWire>("/api/v1/deployment-approvals", token);
  }

  /** A null reason approves; a reason rejects. If-Match carries the version the approver saw. */
  public async decideApproval(dep: AppDeploymentWire, reason: string | null, token: string): Promise<Result<true, Error>> {
    const action = reason === null ? "approve" : "reject";
    return this.createAppResource(`/api/v1/deployments/${encodeURIComponent(dep.id)}/${action}`, reason === null ? undefined : { reason }, token, { "If-Match": `"${dep.version}"` });
  }

  public async createAppResource(path: string, body: Record<string, unknown> | undefined, token: string, headers: Record<string, string> = {}): Promise<Result<true, Error>> {
    try {
      const response = await fetch(`${this.baseUrl}${path}`, {
        method: "POST",
        headers: { "Content-Type": "application/json", "Authorization": `Bearer ${token}`, "Idempotency-Key": newIdempotencyKey(), ...headers },
        body: body === undefined ? undefined : JSON.stringify(body)
      });
      if (response.ok) return ok(true as const);
      const problem = await response.json().catch(() => ({})) as { detail?: string; title?: string };
      return err(httpError(response.status, problem, problem.detail ?? problem.title ?? `Request failed: HTTP ${response.status}`));
    } catch (e) {
      return err(e instanceof Error ? e : new Error(String(e)));
    }
  }

  private async listResult<T>(path: string, token: string): Promise<Result<T[], Error>> {
    try {
      return ok(await this.listRows<T>(path, token));
    } catch (e) {
      return err(e instanceof Error ? e : new Error(String(e)));
    }
  }

  /** Callers asking for the same list at the same time share one request. */
  private listRows<T>(path: string, token: string): Promise<T[]> {
    const key = `${token} ${path}`;
    const running = this.pending.get(key) ?? this.fetchRows<T>(path, token).finally(() => this.pending.delete(key));
    this.pending.set(key, running);
    return running as Promise<T[]>;
  }

  private async fetchRows<T>(path: string, token: string): Promise<T[]> {
    const { response, body } = await fetchAllPages(`${this.baseUrl}${path}`, { method: "GET", headers: { "Authorization": `Bearer ${token}` } });
    if (!response.ok) {
      throw httpError(response.status, null, `Failed to list application deployments: HTTP ${response.status}`);
    }
    const data = (body as { data?: T[] | { items?: T[] } }).data;
    return Array.isArray(data) ? data : data?.items ?? [];
  }

  public async getDeploymentById(id: string, tenantId: string, token: string): Promise<Result<DeploymentRunModel, Error>> {
    try {
      const response = await fetch(`${this.baseUrl}/api/v1/deployments/${encodeURIComponent(id)}?tenant_id=${encodeURIComponent(tenantId || "default")}`, {
        method: "GET",
        headers: {
          "Authorization": `Bearer ${token}`
        }
      });
      const envelope = await response.json() as { data?: DeploymentRunModel; error?: string };
      if (!response.ok || !envelope.data) {
        return err(httpError(response.status, envelope, envelope.error ?? `Deployment run not found: HTTP ${response.status}`));
      }
      return ok(decodeRun(envelope.data));
    } catch (e) {
      return err(e instanceof Error ? e : new Error(String(e)));
    }
  }
}
