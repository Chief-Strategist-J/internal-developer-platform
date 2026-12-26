/**
 * Mesh state: the single state container.
 */
import { BaseState } from "../../../shared/client-kernel/index";
import type { MeshTarget } from "../models/mesh.model";
import { LOCAL_CLUSTER, WINDOW_MINUTES } from "../models/mesh.model";

export class MeshState extends BaseState {
  public target: MeshTarget = { clusterId: LOCAL_CLUSTER, minutes: WINDOW_MINUTES[0]! };

  public reset(): void {
    this.isLoading = false;
    this.hasError = false;
    this.errorMessage = null;
    this.lastTraceId = null;
  }
}
