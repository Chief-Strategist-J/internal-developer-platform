/**
 * Routing controller: handles actions and mutates state.
 */
import { BaseController, type Result } from "../../../shared/client-kernel/index";
import { ROUTING_ENDPOINTS as E } from "../../../shared/constants/routing.constants";
import type { RoutingApiPort } from "../adapter/routing.adapter";
import { routingUrl, type Ids } from "../models/routing.model";
import type { RoutingState } from "../state/routing.state";

type Outcome = Promise<Result<unknown, Error>>;

export type Versioned = Readonly<{ method: "POST" | "PUT" | "PATCH" | "DELETE"; path: string; ids: Ids; version: number; body?: unknown; query?: Record<string, string> }>;

export class RoutingController extends BaseController<RoutingState> {
  constructor(state: RoutingState, private readonly api: RoutingApiPort) {
    super(state);
  }

  public reset(): void {
    this.state.reset();
  }

  public chooseCluster(clusterId: string): void {
    this.state.clusterId = clusterId;
  }

  public read(template: string, ids: Ids, token: string, query?: Record<string, string>): Outcome {
    return this.api.call({ method: "GET", path: routingUrl(template, ids, query) }, token);
  }

  public create(template: string, ids: Ids, token: string, body?: unknown): Outcome {
    return this.api.call({ method: "POST", path: routingUrl(template, ids), body }, token);
  }

  public change({ method, path, ids, version, body, query }: Versioned, token: string): Outcome {
    return this.api.call({ method, path: routingUrl(path, ids, query), version, body }, token);
  }

  public removeGitHost(host: string, token: string): Outcome {
    return this.api.call({ method: "DELETE", path: routingUrl(E.gitHostByName, { host }) }, token);
  }

  public approve(id: string, planHash: string, version: number, token: string): Outcome {
    return this.api.call({ method: "POST", path: routingUrl(E.networkChangeApprove, { id }), body: { planHash }, version }, token);
  }

  public apply(id: string, planHash: string, token: string): Outcome {
    return this.create(E.networkChangeApply, { id }, token, { planHash });
  }

  public rollback(id: string, token: string): Outcome {
    return this.create(E.networkChangeRollback, { id }, token);
  }
}
