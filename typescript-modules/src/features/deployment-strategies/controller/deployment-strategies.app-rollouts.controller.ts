/**
 * App rollouts controller: handles actions and mutates state.
 */
import { BaseController, type Result } from "../../../shared/client-kernel/index";
import type { AppRollout, AppRolloutsHttpAdapter, CreateAppRolloutInput } from "../adapter/deployment-strategies.app-rollouts.adapter";
import type { Destination, RolloutAction } from "../models/deployment-strategies.app-rollout";
import type { DeploymentStrategiesState } from "../state/deployment-strategies.state";

export class AppRolloutsController extends BaseController<DeploymentStrategiesState> {
  constructor(state: DeploymentStrategiesState, private readonly api: AppRolloutsHttpAdapter, private readonly changed: () => void) {
    super(state);
  }

  public chooseApp(appId: string): void {
    this.state.reset();
    this.state.appId = appId;
    this.changed();
  }

  public dismiss(): void {
    this.state.notice = null;
    this.changed();
  }

  private fail(error: Error): void {
    this.setFailure(error);
    this.state.notice = { ok: false, text: error.message };
  }

  public async load(token: string): Promise<void> {
    const res = await this.api.list(token, this.state.appId.trim());
    if (res.success) this.state.items = res.data;
    else this.fail(res.error);
    this.changed();
  }

  public async open(token: string, id: string): Promise<void> {
    const res = await this.api.detail(token, this.state.appId.trim(), id);
    if (res.success) this.state.detail = res.data;
    else this.fail(res.error);
    this.changed();
  }

  private async run<T>(token: string, done: string, work: () => Promise<Result<T, Error>>): Promise<T | undefined> {
    this.setPending();
    this.state.notice = null;
    this.changed();
    const res = await work();
    if (res.success) {
      this.setSuccess();
      this.state.notice = { ok: true, text: done };
    } else this.fail(res.error);
    await this.load(token);
    return res.data;
  }

  public async create(token: string, input: CreateAppRolloutInput): Promise<void> {
    const created = await this.run(token, "Rollout started.", () => this.api.create(token, this.state.appId.trim(), input));
    const id = (created as { resource?: { id?: string } } | undefined)?.resource?.id;
    if (id) await this.open(token, id);
  }

  public async act(token: string, rollout: AppRollout, action: RolloutAction, reason: string): Promise<void> {
    await this.run(token, `Rollout ${action} accepted.`, () => this.api.act(token, rollout, action, reason));
    await this.open(token, rollout.id);
  }

  public async setTraffic(token: string, rollout: AppRollout, destinations: readonly Destination[]): Promise<void> {
    await this.run(token, "Traffic updated.", () => this.api.setTraffic(token, rollout, destinations));
    await this.open(token, rollout.id);
  }
}
