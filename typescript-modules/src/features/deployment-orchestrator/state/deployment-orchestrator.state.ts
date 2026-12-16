import { BaseState } from "../../../shared/client-kernel/index";
import { DeploymentRunModel } from "../models/deployment-orchestrator.model";

export class DeploymentOrchestratorState extends BaseState {
  public runs: DeploymentRunModel[] = [];
  public activeRun: DeploymentRunModel | null = null;
  public errorCode = "";

  public reset(): void {
    this.runs = [];
    this.activeRun = null;
    this.errorCode = "";
    this.isLoading = false;
    this.hasError = false;
    this.errorMessage = null;
    this.lastTraceId = null;
  }
}
