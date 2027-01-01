import { err, type Result } from "../../../shared/client-kernel/index";
import { AppDeploymentApiPort, DeploymentOrchestratorApiPort } from "../adapter/deployment-orchestrator.adapter";
import { BuildOptionsWire, BuildSettingsWire, DeployRunRequestModel, DeploymentRunModel, SETTING_KEEP_IMAGES, SETTING_ON } from "../models/deployment-orchestrator.model";
import { DeploymentOrchestratorState } from "../state/deployment-orchestrator.state";
import { AppDeploymentRow, AppDeploymentWire, AppEnvironmentRow, AppFootprintView, AppSummary, ClusterOption } from "../models/deployment-orchestrator.app-deployment.model";

export class DeploymentOrchestratorController {
  constructor(
    private readonly state: DeploymentOrchestratorState,
    private readonly api: DeploymentOrchestratorApiPort & Partial<AppDeploymentApiPort>
  ) {}

  public async triggerDeployment(input: DeployRunRequestModel, token: string, idempotencyKey?: string): Promise<DeploymentRunModel | null> {
    this.state.isLoading = true;
    this.state.hasError = false;
    this.state.errorMessage = null;
    this.state.errorCode = "";
    const res = await this.api.triggerDeployment(input, token, idempotencyKey);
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

  public listAppDeployments(token: string): Promise<Result<AppDeploymentRow[], Error>> {
    return this.api.listAppDeployments?.(token) ?? this.unavailable();
  }

  public listApplications(token: string): Promise<Result<AppSummary[], Error>> {
    return this.api.listApplications?.(token) ?? this.unavailable();
  }

  public listEnvironments(appId: string, token: string): Promise<Result<AppEnvironmentRow[], Error>> {
    return this.api.listEnvironments?.(appId, token) ?? this.unavailable();
  }

  public listClusters(token: string): Promise<Result<ClusterOption[], Error>> {
    return this.api.listClusters?.(token) ?? this.unavailable();
  }

  public getFootprint(namespace: string, service: string, token: string): Promise<Result<AppFootprintView, Error>> {
    return this.api.getFootprint?.(namespace, service, token) ?? this.unavailable();
  }

  public createAppResource(path: string, body: Record<string, unknown> | undefined, token: string): Promise<Result<true, Error>> {
    return this.api.createAppResource?.(path, body, token) ?? this.unavailable();
  }

  public listApprovals(token: string): Promise<Result<AppDeploymentWire[], Error>> {
    return this.api.listApprovals?.(token) ?? this.unavailable();
  }

  public decideApproval(dep: AppDeploymentWire, reason: string | null, token: string): Promise<Result<true, Error>> {
    return this.api.decideApproval?.(dep, reason, token) ?? this.unavailable();
  }

  public get decisions() {
    return this.api.decisions;
  }

  private unavailable(): Promise<Result<never, Error>> {
    return Promise.resolve(err(new Error("Application deployments are not available")));
  }

  public async fetchBuildOptions(token: string): Promise<BuildOptionsWire | null> {
    const res = await this.api.getBuildOptions(token);
    return res.success ? res.data : null;
  }

  public async fetchSettings(token: string): Promise<BuildSettingsWire | null> {
    const res = await this.api.getBuildSettings(token);
    return res.success ? res.data : null;
  }

  public async saveSettings(key: string, value: string, version: number, token: string): Promise<{ settings: BuildSettingsWire | null; error: string }> {
    const res = await this.api.saveBuildSettings(key, key === SETTING_KEEP_IMAGES ? value === SETTING_ON : value, version, token);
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
