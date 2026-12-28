/**
 * Deployment strategies state: the single state container.
 */
import { BaseState } from "../../../shared/client-kernel/index";
import type { AppRollout, AppRolloutDetail } from "../adapter/deployment-strategies.app-rollouts.adapter";

export type Notice = { ok: boolean; text: string } | null;

export class DeploymentStrategiesState extends BaseState {
  public appId = "";
  public items: readonly AppRollout[] | null = null;
  public detail: AppRolloutDetail | null = null;
  public notice: Notice = null;

  public reset(): void {
    this.isLoading = false;
    this.hasError = false;
    this.errorMessage = null;
    this.lastTraceId = null;
    this.items = null;
    this.detail = null;
    this.notice = null;
  }
}
