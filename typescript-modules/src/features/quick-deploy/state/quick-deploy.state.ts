import { BaseState } from "../../../shared/client-kernel/index";
import { EMPTY_FORM, NO_LOOKUPS, NO_STEPS, serviceId, type Form, type Lookups, type Run, type Service, type Steps } from "../models/quick-deploy.model";

export class QuickDeployState extends BaseState {
  public lookups: Lookups = NO_LOOKUPS;
  public form: Form = EMPTY_FORM;
  public services: readonly Service[] = [];
  public steps: Steps = NO_STEPS;
  public run: Run | null = null;
  public appId = "";
  public pollErrors = 0;

  public get service(): Service | undefined {
    return this.services.find((s) => serviceId(s) === this.form.serviceId);
  }

  public reset(): void {
    this.lookups = NO_LOOKUPS;
    this.form = EMPTY_FORM;
    this.services = [];
    this.steps = NO_STEPS;
    this.run = null;
    this.appId = "";
    this.pollErrors = 0;
    this.errorMessage = null;
    this.hasError = false;
    this.isLoading = false;
  }
}
