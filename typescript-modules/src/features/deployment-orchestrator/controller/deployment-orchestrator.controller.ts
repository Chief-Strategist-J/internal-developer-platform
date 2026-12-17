import type { Result } from "../../../shared/client-kernel/index";
import { DeploymentOrchestratorApiPort } from "../adapter/deployment-orchestrator.adapter";
import { BuildOptionsWire, BuildSettingsWire, DeployRunRequestModel, DeploymentRunModel } from "../models/deployment-orchestrator.model";
import { DeploymentOrchestratorState } from "../state/deployment-orchestrator.state";

export class DeploymentOrchestratorController {
  constructor(
    private readonly state: DeploymentOrchestratorState,
    private readonly api: DeploymentOrchestratorApiPort
  ) {}

  public async triggerDeployment(input: DeployRunRequestModel, token: string, idempotencyKey?: string): Promise<DeploymentRunModel | null> {
    this.state.isLoading = true;
    this.state.hasError = false;
    this.state.errorMessage = null;
    this.state.errorCode = "";
    const res = await this.api.triggerDeployment(input, token, undefined, idempotencyKey);
    this.state.isLoading = false;
    if (!res.success) {
      this.state.hasError = true;
      this.state.errorMessage = res.error.message;
      this.state.errorCode = (res.error as Error & { code?: string }).code ?? "";
      return null;
    }
    this.state.activeRun = res.data;
    this.state.runs = [res.data, ...this.state.runs.filter(r => r.id !== res.data.id)];
    return res.data;
  }

  public getRun(id: string, tenantId: string, token: string): Promise<Result<DeploymentRunModel, Error>> {
    return this.api.getDeploymentById(id, tenantId, token);
  }

  public rollbackRun(id: string, reason: string, token: string, idempotencyKey?: string): Promise<Result<DeploymentRunModel, Error>> {
    return this.api.rollbackDeployment(id, reason, token, idempotencyKey);
  }

  public async fetchBuildOptions(token: string): Promise<BuildOptionsWire | null> {
    const res = await this.api.getBuildOptions(token);
    return res.success ? res.data : null;
  }

  public async fetchSettings(token: string): Promise<BuildSettingsWire | null> {
    const res = await this.api.getBuildSettings(token);
    return res.success ? res.data : null;
  }

  public async saveSettings(prefix: string, version: number, token: string): Promise<{ settings: BuildSettingsWire | null; error: string }> {
    const res = await this.api.saveBuildSettings(prefix, version, token);
    return res.success ? { settings: res.data, error: "" } : { settings: null, error: res.error.message };
  }

  public async fetchRuns(tenantId: string, token: string): Promise<DeploymentRunModel[]> {
    this.state.isLoading = true;
    this.state.hasError = false;
    this.state.errorMessage = null;
    const res = await this.api.listDeployments(tenantId, token);
    this.state.isLoading = false;
    if (!res.success) {
      this.state.hasError = true;
      this.state.errorMessage = res.error.message;
      return [];
    }
    this.state.runs = res.data;
    return res.data;
  }
}
