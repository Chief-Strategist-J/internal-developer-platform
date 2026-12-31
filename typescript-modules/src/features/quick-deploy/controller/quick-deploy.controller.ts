import { keyForAttempt } from "../../../shared/utils.keys";
import { authHeaders } from "../../../shared/utils.live";
import type { QuickDeployHttpAdapter } from "../adapter/quick-deploy.adapter";
import {
  EMPTY_FORM, NO_STEPS, PATHS, buildMode, deployable, runBody, runProblem, runningStage, serviceId,
  type App, type BuildOptions, type Environment, type Form, type Named, type Repository, type Run, type Service, type Setting, type StepId, type StepStatus, type Trust
} from "../models/quick-deploy.model";
import type { QuickDeployState } from "../state/quick-deploy.state";

const enc = encodeURIComponent;

export class QuickDeployController {
  private readonly keys = new Map<string, string>();
  private ticket = 0;

  constructor(private readonly state: QuickDeployState, private readonly api: QuickDeployHttpAdapter, private readonly changed: () => void) {}

  private fail(message: string) {
    this.state.hasError = true;
    this.state.errorMessage = message;
    this.changed();
  }

  private step(id: StepId, status: StepStatus, note = "") {
    const before = this.state.steps[id];
    const now = Date.now();
    const startedAt = status === "pending" ? undefined : before.startedAt ?? now;
    const finishedAt = status === "done" || status === "blocked" ? before.finishedAt ?? now : undefined;
    this.state.steps = { ...this.state.steps, [id]: { status, note, startedAt, finishedAt } };
    this.changed();
  }

  public dismiss() {
    this.state.hasError = false;
    this.state.errorMessage = null;
    this.changed();
  }

  /** A changed selection makes the previous checklist meaningless. */
  public edit(patch: Partial<Form>) {
    this.state.form = { ...this.state.form, ...patch };
    this.state.steps = NO_STEPS;
    this.state.run = null;
    this.changed();
  }

  public async load(token: string) {
    const [repositories, apps, plans, trusts, settings, build] = await Promise.all([
      this.api.list<Repository>(token, PATHS.repositories),
      this.api.list<App>(token, PATHS.apps),
      this.api.list<Named>(token, PATHS.plans),
      this.api.list<Trust>(token, PATHS.ciTrust),
      this.api.read<{ items?: Setting[] }>(token, PATHS.buildSettings),
      this.api.read<BuildOptions>(token, PATHS.buildOptions)
    ]);
    this.state.lookups = {
      repositories: repositories.data ?? [], apps: apps.data ?? [], plans: plans.data ?? [],
      trusts: trusts.data ?? [], settings: settings.data?.items ?? [], build: build.data ?? null
    };
    const failed = [repositories, apps, plans, trusts, settings, build].flatMap((r) => (r.success ? [] : [r.error.message]));
    if (failed.length) this.fail(failed.join("\n"));
    this.changed();
  }

  public async chooseApplication(token: string, appId: string) {
    const app = this.state.lookups.apps.find((a) => a.id === appId);
    if (!app) return;
    if (!app.source?.repositoryId) return this.fail("This application has no repository. Pick one below.");
    await this.chooseRepository(token, app.source.repositoryId, app.source.branch, app.name);
  }

  public async chooseRepository(token: string, repositoryId: string, branch?: string, serviceName?: string) {
    const repository = this.state.lookups.repositories.find((r) => r.repositoryId === repositoryId);
    const { environment, namespace, clusterId, planId } = this.state.form;
    this.edit({ ...EMPTY_FORM, environment, namespace, clusterId, planId, repositoryId, branch: branch || repository?.defaultBranch || "" });
    await this.loadSource(token, serviceName);
  }

  public async loadSource(token: string, serviceName?: string) {
    const { repositoryId, branch } = this.state.form;
    const ticket = ++this.ticket;
    this.state.services = [];
    this.edit({ commitSha: "", serviceId: "" });
    if (!repositoryId || !branch) return;
    this.dismiss();
    const root = `${PATHS.repositories}/${enc(repositoryId)}`;
    const commits = await this.api.list<{ sha: string }>(token, `${root}/commits?branch=${enc(branch)}`, false);
    if (ticket !== this.ticket) return;
    const commitSha = commits.data?.[0]?.sha ?? "";
    if (!commitSha) return this.fail(commits.success ? "That branch has no commit." : commits.error.message);
    const services = await this.api.list<Service>(token, `${root}/services?ref=${enc(commitSha)}`);
    if (ticket !== this.ticket) return;
    if (!services.success) return this.fail(services.error.message);
    this.state.services = deployable(services.data);
    this.edit({ commitSha });
    const only = this.state.services.length === 1 ? this.state.services[0] : this.state.services.find((s) => s.name === serviceName);
    if (only) this.chooseService(serviceId(only), serviceName);
  }

  public chooseService(id: string, serviceName?: string) {
    const service = this.state.services.find((s) => serviceId(s) === id);
    this.edit({ serviceId: id, serviceName: serviceName || service?.name || "", port: String(service?.ports?.[0] ?? "") });
  }

  /** The key is kept only while the outcome is unknown, so pressing again after an answer is a new attempt. */
  private async post<T>(token: string, path: string, body: object | undefined, headers: Record<string, string> = {}) {
    const attempt = `${path} ${JSON.stringify(body ?? null)}`;
    const res = await this.api.post<T>(token, path, body, { ...headers, "Idempotency-Key": keyForAttempt(this.keys, attempt) });
    if (res.success || res.error.status !== 0) this.keys.delete(attempt);
    return res;
  }

  public async approve(token: string, trust: Trust) {
    const res = await this.post(token, `${PATHS.ciTrust}/${enc(trust.id)}:approve`, undefined, { "If-Match": `"${trust.version}"` });
    if (!res.success) return this.fail(res.error.message);
    const trusts = await this.api.list<Trust>(token, PATHS.ciTrust);
    if (trusts.success) this.state.lookups = { ...this.state.lookups, trusts: trusts.data };
    this.changed();
  }

  private async register(token: string): Promise<App | undefined> {
    const { form, lookups } = this.state;
    const service = this.state.service!;
    const existing = lookups.apps.find((a) => a.name === form.serviceName);
    if (existing) {
      this.step("register", "done", "Already registered.");
      return existing;
    }
    this.step("register", "running");
    const res = await this.post<App>(token, PATHS.apps, {
      name: form.serviceName,
      source: { repositoryId: form.repositoryId, branch: form.branch, dockerfilePath: service.dockerfilePath, contextDir: service.contextDir }
    });
    if (!res.success) {
      this.step("register", "blocked", `${res.error.message} The deployment continues without it.`);
      return undefined;
    }
    this.state.lookups = { ...this.state.lookups, apps: [...this.state.lookups.apps, res.data] };
    this.step("register", "done", "Registered.");
    return res.data;
  }

  /** Returns false when deploying would skip an approval, or when that cannot be ruled out. */
  private async ensureEnvironment(token: string, app: App): Promise<boolean> {
    const form = this.state.form;
    const path = `${PATHS.apps}/${enc(app.id)}/environments`;
    this.step("environment", "running");
    const listed = await this.api.list<Environment>(token, path);
    if (!listed.success) {
      this.step("environment", "blocked", `${listed.error.message} Not deploying: the approval setting could not be read.`);
      return false;
    }
    const existing = listed.data.find((e) => e.name === form.environment);
    if (existing?.requiresApproval) {
      this.step("environment", "blocked", "This environment requires approval and this screen would skip it. Deploy it from Application deployments.");
      return false;
    }
    if (existing) {
      this.step("environment", "done", "Already exists.");
    } else if (!form.clusterId) {
      this.step("environment", "blocked", "Pick a cluster to record this environment. The deployment continues without it.");
    } else {
      const res = await this.post(token, path, { name: form.environment, target: { type: "KUBERNETES", clusterId: form.clusterId, namespace: form.namespace } });
      this.step("environment", res.success ? "done" : "blocked", res.success ? "Added." : `${res.error.message} The deployment continues without it.`);
    }
    return true;
  }

  public async deploy(token: string) {
    const service = this.state.service;
    const { mode } = buildMode(this.state.lookups.build);
    if (!service || !mode || this.state.isLoading) return;
    this.state.isLoading = true;
    this.state.steps = NO_STEPS;
    this.state.run = null;
    this.state.appId = "";
    this.dismiss();
    try {
      const app = await this.register(token);
      this.state.appId = app?.id ?? "";
      if (app && !(await this.ensureEnvironment(token, app))) return;
      if (!app) this.step("environment", "blocked", "Needs a registered application.");
      await this.startRun(token, service, mode);
    } finally {
      this.state.isLoading = false;
      this.changed();
    }
  }

  private async startRun(token: string, service: Service, mode: string) {
    const form = this.state.form;
    const tenant = authHeaders(token)["X-Tenant-ID"] ?? "";
    this.step("deploy", "running", "Starting.");
    // shortcut: only the first page of runs is checked for one already in progress; filter server-side if the API gains it.
    const listed = await this.api.list<Run>(token, `${PATHS.deployments}?tenant_id=${enc(tenant)}`, false);
    const active = listed.data?.find((r) => r.service_name === form.serviceName && r.environment === form.environment && !["READY", "BLOCKED", "FAILED"].includes(r.status));
    if (active) return this.observe(token, active);
    const replicas = this.state.lookups.plans.find((p) => p.id === form.planId)?.replicas;
    const res = await this.post<Run>(token, PATHS.deployments, runBody(tenant, form, service, mode, replicas));
    if (!res.success) return this.step("deploy", "blocked", res.error.message);
    await this.observe(token, res.data);
  }

  public async poll(token: string) {
    if (!this.state.run) return;
    const tenant = authHeaders(token)["X-Tenant-ID"] ?? "";
    const id = this.state.run.id;
    const res = await this.api.read<Run>(token, `${PATHS.deployments}/${enc(id)}?tenant_id=${enc(tenant)}`);
    if (this.state.run?.id !== id) return;
    if (res.success) {
      this.state.pollErrors = 0;
      await this.observe(token, res.data);
    } else {
      this.state.pollErrors += 1;
      this.changed();
    }
  }

  private async observe(token: string, run: Run) {
    this.state.run = run;
    if (run.status === "BLOCKED" || run.status === "FAILED") return this.step("deploy", "blocked", runProblem(run));
    if (run.status !== "READY") return this.step("deploy", "running", runningStage(run));
    this.step("deploy", "done", "Ready.");
    const plan = this.state.lookups.plans.find((p) => p.id === this.state.form.planId);
    this.step("rollout", "done", plan ? `Plan ${plan.name}.` : "Platform default.");
    await Promise.all([this.checkAutoscaling(token, run), this.checkExposure(token, run)]);
  }

  private async checkAutoscaling(token: string, run: Run) {
    this.step("autoscaling", "running");
    const res = await this.api.list<{ targetName: string; minReplicas: number; maxReplicas: number }>(token, `${PATHS.autoscalers}?namespace=${enc(run.namespace)}`);
    const found = res.data?.find((a) => a.targetName === run.service_name);
    if (found) return this.step("autoscaling", "done", `${found.minReplicas} to ${found.maxReplicas} replicas.`);
    this.step("autoscaling", "blocked", res.success
      ? "No autoscaler exists for this service and the platform has no API that creates one. Add it in your manifests."
      : res.error.message);
  }

  private async checkExposure(token: string, run: Run) {
    if (run.endpoint_url) return this.step("exposure", "done", run.endpoint_url);
    this.step("exposure", "running");
    const res = this.state.appId ? await this.api.list<{ hostname: string }>(token, `${PATHS.apps}/${enc(this.state.appId)}/domains`) : null;
    const hosts = res?.data?.map((d) => d.hostname).filter(Boolean) ?? [];
    if (hosts.length) return this.step("exposure", "done", hosts.join(", "));
    this.step("exposure", "blocked", res && !res.success ? res.error.message : "No address yet. Add a hostname you own under Domains and DNS.");
  }

  public resume() {
    this.state.pollErrors = 0;
    this.changed();
  }
}
