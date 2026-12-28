/**
 * Routing state: the single state container.
 */
import { BaseState } from "../../../shared/client-kernel/index";

export class RoutingState extends BaseState {
  public clusterId = "";

  public reset(): void {
    this.isLoading = false;
    this.hasError = false;
    this.errorMessage = null;
    this.lastTraceId = null;
  }
}
