import { ok, err, Result } from "../../../shared/client-kernel/index";
import { DeployRunRequestModel, DeploymentRunModel } from "../models/deployment-orchestrator.model";

export interface DeploymentOrchestratorApiPort {
  triggerDeployment(input: DeployRunRequestModel, token: string, traceId?: string): Promise<Result<DeploymentRunModel, Error>>;
  listDeployments(tenantId: string, token: string, traceId?: string): Promise<Result<DeploymentRunModel[], Error>>;
  getDeploymentById(id: string, tenantId: string, token: string, traceId?: string): Promise<Result<DeploymentRunModel, Error>>;
}

export class DeploymentOrchestratorHttpAdapter implements DeploymentOrchestratorApiPort {
  private readonly baseUrl: string;

  constructor(baseUrl: string) {
    this.baseUrl = baseUrl;
  }

  public async triggerDeployment(input: DeployRunRequestModel, token: string, traceId?: string): Promise<Result<DeploymentRunModel, Error>> {
    try {
      const response = await fetch(`${this.baseUrl}/api/v1/deployments`, {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          "Authorization": `Bearer ${token}`,
          "Idempotency-Key": `fe-${input.service_name}-${Date.now()}`,
          "X-Trace-Id": traceId ?? "00-fe-orchestrator-deploy"
        },
        body: JSON.stringify(input)
      });
      const envelope = await response.json() as { data?: DeploymentRunModel; error?: string };
      if (!response.ok || !envelope.data) {
        return err(new Error(envelope.error ?? `Failed to trigger deployment: HTTP ${response.status}`));
      }
      return ok(envelope.data);
    } catch (e) {
      return err(e instanceof Error ? e : new Error(String(e)));
    }
  }

  public async listDeployments(tenantId: string, token: string, traceId?: string): Promise<Result<DeploymentRunModel[], Error>> {
    try {
      const response = await fetch(`${this.baseUrl}/api/v1/deployments?tenant_id=${encodeURIComponent(tenantId || "default")}`, {
        method: "GET",
        headers: {
          "Authorization": `Bearer ${token}`,
          "X-Trace-Id": traceId ?? "00-fe-orchestrator-list"
        }
      });
      if (!response.ok) {
        return err(new Error(`Failed to list deployments: HTTP ${response.status}`));
      }
      const envelope = await response.json() as { data?: DeploymentRunModel[] };
      return ok(envelope.data ?? []);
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
      return ok(envelope.data);
    } catch (e) {
      return err(e instanceof Error ? e : new Error(String(e)));
    }
  }
}
