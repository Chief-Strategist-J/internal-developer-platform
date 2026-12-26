/**
 * Routing controller: handles actions and mutates state.
 */
import { BaseController } from "../../../shared/client-kernel/index";
import type { RoutingState } from "../state/routing.state";

export class RoutingController extends BaseController<RoutingState> {
  public reset(): void {
    this.state.reset();
  }
}
