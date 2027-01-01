import type { LiveSettings } from "../../../shared/types/flow.types";
import type { ServerDeploymentHttpAdapter } from "../adapter/server-deployment.adapter";
import {
  EMPTY_APP, PATHS,
  type App, type AppCardModel, type AppForm, type Certificate, type CloudConnection, type Commit, type DnsForm, type DnsState, type DomainModel,
  type Release, type Repository, type Server, type ServerForm, type SetupDraft, type SetupHistory, type SetupRun, type TestResult,
  EMPTY_LOG_VIEW, type LogPage, type LogView } from "../models/server-deployment.model";
import type { ServerDeploymentState } from "../state/server-deployment.state";

const enc = encodeURIComponent;

export class ServerDeploymentController {
  private commitTicket = 0;

  constructor(private readonly state: ServerDeploymentState, private readonly api: ServerDeploymentHttpAdapter, private readonly changed: () => void) {}

  /** Error boundary: every adapter failure becomes a message of its scope. */
  private async act(scope: string, work: () => Promise<unknown>): Promise<boolean> {
    this.state.busy = { ...this.state.busy, [scope]: true };
    this.dismiss(scope);
    try {
      await work();
      return true;
    } catch (e) {
      this.state.errors = { ...this.state.errors, [scope]: (e as Error).message };
      this.state.hasError = true;
      return false;
    } finally {
      this.state.busy = { ...this.state.busy, [scope]: false };
      this.changed();
    }
  }

  public dismiss(scope: string): void {
    const { [scope]: _gone, ...rest } = this.state.errors;
    this.state.errors = rest;
    this.state.hasError = Object.keys(rest).length > 0;
    this.changed();
  }

  // Servers

  private async readServers() {
    const page = await this.api.page<Server>(PATHS.servers);
    this.state.servers = [...page.items].sort((a, b) => a.name.localeCompare(b.name));
    this.state.serversTruncated = page.truncated;
  }

  public loadServers() {
    return this.act("servers", () => this.readServers());
  }

  public editServer(form: ServerForm | null) {
    this.state.serverForm = form;
    this.dismiss("add");
  }

  public async addServer(): Promise<boolean> {
    const form = this.state.serverForm;
    if (!form) return false;
    return this.act("add", async () => {
      await this.api.post<Server>(PATHS.servers, { ...form, port: Number(form.port) });
      this.state.serverForm = null;
      await this.readServers();
    });
  }

  private serverAct(id: string, work: () => Promise<unknown>) {
    return this.act(id, async () => {
      await work();
      await this.readServers();
    });
  }

  private readonly serverPath = (id: string) => `${PATHS.servers}/${enc(id)}`;

  public setCollectLogs(id: string, collectLogs: boolean) {
    return this.serverAct(id, () => this.api.patch(this.serverPath(id), { collectLogs }));
  }

  public toggleLogs(id: string) {
    const view = this.state.logs[id] ?? EMPTY_LOG_VIEW;
    this.editLogs(id, { open: !view.open });
    return view.open ? Promise.resolve(true) : this.readLogs(id);
  }

  public editLogs(id: string, change: Partial<LogView>) {
    this.state.logs = { ...this.state.logs, [id]: { ...(this.state.logs[id] ?? EMPTY_LOG_VIEW), ...change } };
    this.changed();
  }

  public readLogs(id: string, cursor = "") {
    return this.act(`logs:${id}`, async () => {
      const view = this.state.logs[id] ?? EMPTY_LOG_VIEW;
      const query = new URLSearchParams({ source: view.source, q: view.text, cursor });
      const page = await this.api.read<LogPage>(`${this.serverPath(id)}/logs?${query}`);
      this.editLogs(id, { page: cursor && view.page ? { ...page, items: [...view.page.items, ...page.items] } : page });
    });
  }

  public async checkServer(id: string, action: "test" | "trust", body?: object) {
    // The server starts what was ticked when it was added; its setup run is shown here.
    const setUp = action === "trust" && this.state.servers.find((s) => s.id === id)?.setUpOnTrust;
    return this.serverAct(id, async () => {
      const result = await this.api.post<TestResult>(`${this.serverPath(id)}/${action}`, body);
      this.state.results = { ...this.state.results, [id]: result };
      if (setUp) {
        this.history(id, { open: true });
        await this.readHistory(id);
      }
    });
  }

  public readStatus(id: string) {
    return this.serverAct(id, async () => {
      const result = await this.api.read<TestResult>(`${this.serverPath(id)}/status`);
      this.state.results = { ...this.state.results, [id]: result };
    });
  }

  public renameServer(id: string, name: string) {
    return this.serverAct(id, () => this.api.patch(this.serverPath(id), { name }));
  }

  public removeServer(id: string) {
    return this.serverAct(id, () => this.api.remove(this.serverPath(id)));
  }

  public editSetup(id: string, patch: Partial<SetupDraft>) {
    this.state.setupDrafts = { ...this.state.setupDrafts, [id]: { ...this.state.setupDrafts[id], ...patch } };
    this.changed();
  }

  public setup(server: Server) {
    const { webServer, installKubernetes } = this.state.setupDraft(server);
    return this.serverAct(server.id, async () => {
      if (webServer && webServer !== server.webServer) await this.api.patch(this.serverPath(server.id), { webServer });
      const run = await this.api.post<SetupRun>(`${this.serverPath(server.id)}/setup`, { installKubernetes });
      this.history(server.id, { open: true });
      await this.readHistory(server.id, run.id);
    });
  }

  // Setup history

  private history(id: string, patch: Partial<SetupHistory>) {
    this.state.histories = { ...this.state.histories, [id]: { ...this.state.history(id), ...patch } };
  }

  private async readHistory(serverId: string, runId?: string) {
    const root = `${this.serverPath(serverId)}/setup-runs`;
    const page = await this.api.page<SetupRun>(root);
    const id = runId ?? page.items[0]?.id;
    const run = id ? await this.api.read<SetupRun>(`${root}/${enc(id)}`) : null;
    this.history(serverId, { runs: page.items, truncated: page.truncated, run });
  }

  public loadHistory(serverId: string, runId?: string) {
    return this.act(`setup:${serverId}`, () => this.readHistory(serverId, runId));
  }

  public toggleHistory(serverId: string) {
    const open = !this.state.history(serverId).open;
    this.history(serverId, { open });
    this.changed();
    if (open) void this.loadHistory(serverId);
  }

  /** Polls the running setup; a finished run changes what the server serves, so the list is read again. */
  public async pollSetup(serverId: string, runId: string) {
    await this.loadHistory(serverId, runId);
    if (this.state.history(serverId).run?.status !== "RUNNING") await this.loadServers();
  }

  // Settings

  private async readSettings() {
    this.state.settings = await this.api.read<LiveSettings>(PATHS.settings);
  }

  public loadSettings() {
    return this.act("settings", () => this.readSettings());
  }

  public async saveSettings(changes: Record<string, unknown>): Promise<boolean> {
    const version = this.state.settings?.version;
    const saved = await this.act("settings", async () => {
      this.state.settings = await this.api.put<LiveSettings>(PATHS.settings, { ...changes, version });
    });
    // A refused save (for example changed elsewhere) reloads, so the next save carries the current version.
    if (!saved) {
      try { await this.readSettings(); this.changed(); } catch { /* the save error stays on screen */ }
    }
    return saved;
  }

  public async resetSettings() {
    if (await this.saveSettings({ reset: true })) {
      this.state.settingsResets += 1;
      this.changed();
    }
  }

  // Applications

  public async loadApps() {
    await this.act("apps", async () => {
      const page = await this.api.page<App>(PATHS.apps);
      this.state.apps = page.items;
      this.state.appsTruncated = page.truncated;
    });
  }

  public loadChoices() {
    void this.loadServers();
    void this.act("apps", async () => { this.state.repositories = await this.api.list<Repository>(PATHS.repositories); });
  }

  public editApp(patch: Partial<AppForm>) {
    this.state.appForm = { ...this.state.appForm, ...patch };
    this.changed();
  }

  public async loadFormCommits() {
    const { repositoryId, branch } = this.state.appForm;
    const ticket = ++this.commitTicket;
    this.state.formCommits = [];
    this.changed();
    if (!repositoryId) return;
    await this.act("apps", async () => {
      const rows = await this.api.list<Commit>(`${PATHS.repositories}/${enc(repositoryId)}/commits${branch ? `?branch=${enc(branch)}` : ""}`);
      if (ticket !== this.commitTicket) return;
      this.state.formCommits = rows;
      this.state.appForm = { ...this.state.appForm, commitSha: rows[0]?.sha ?? "" };
    });
  }

  public createApp() {
    const { source, image, runId, serverId, name, repositoryId, commitSha, containerPort, hostname, dockerfile } = this.state.appForm;
    const common = { serverId, name, containerPort: Number(containerPort), hostname };
    const body = source === "image"
      ? { ...common, source, ...(image.trim() ? { image: image.trim() } : { runId: runId.trim() }) }
      : { ...common, repositoryId, commitSha, dockerfile };
    return this.act("create", async () => {
      await this.api.post(PATHS.apps, body);
      this.state.appForm = EMPTY_APP;
      await this.loadApps();
    });
  }

  private readonly appPath = (id: string) => `${PATHS.apps}/${enc(id)}`;

  public editCard(appId: string, patch: Partial<AppCardModel>) {
    this.state.cards = { ...this.state.cards, [appId]: { ...this.state.card(appId), ...patch } };
    this.changed();
  }

  private async readReleases(appId: string, releaseId?: string) {
    const page = await this.api.page<Release>(`${this.appPath(appId)}/releases`);
    const id = releaseId ?? page.items[0]?.id;
    const release = id ? await this.api.read<Release>(`${PATHS.releases}/${enc(id)}`) : null;
    this.editCard(appId, { releases: page.items, truncated: page.truncated, release });
  }

  public loadRelease(appId: string, releaseId: string) {
    return this.act(appId, () => this.readReleases(appId, releaseId));
  }

  public openCard(app: App) {
    return this.act(app.id, async () => {
      await this.readReleases(app.id);
      if (app.repositoryId) this.editCard(app.id, { commits: await this.api.list<Commit>(`${PATHS.repositories}/${enc(app.repositoryId)}/commits`) });
    });
  }

  public start(appId: string, path: "deploy" | "rollback", body: object) {
    return this.act(appId, async () => {
      const next = await this.api.post<Release>(`${this.appPath(appId)}/${path}`, body);
      this.editCard(appId, { runtime: null });
      await this.readReleases(appId, next.id);
      await this.loadApps();
    });
  }

  public readRuntimeLog(appId: string) {
    return this.act(appId, async () => {
      this.editCard(appId, { runtime: (await this.api.read<{ log: string }>(`${this.appPath(appId)}/logs`)).log });
    });
  }

  public removeApp(appId: string) {
    return this.act(appId, async () => {
      await this.api.remove(this.appPath(appId));
      await this.loadApps();
    });
  }

  // Certificate and DNS

  private editDomain(appId: string, patch: Partial<DomainModel>) {
    this.state.domains = { ...this.state.domains, [appId]: { ...this.state.domain(appId), ...patch } };
  }

  public editDns(appId: string, patch: Partial<DnsForm>) {
    this.editDomain(appId, { form: { ...this.state.domain(appId).form, ...patch } });
    this.changed();
  }

  private showDns(appId: string, dns: DnsState) {
    const form = this.state.domain(appId).form;
    this.editDomain(appId, {
      dns,
      form: { ...form, provider: dns.provider ?? form.provider, zoneRef: dns.zoneRef ?? form.zoneRef, cloudConnectionId: dns.cloudConnectionId ?? form.cloudConnectionId }
    });
  }

  /** Each read fails on its own, so a missing setting of one does not hide the others. */
  public loadDomain(appId: string) {
    return this.act(`domain:${appId}`, async () => {
      const results = await Promise.allSettled([
        this.api.read<Certificate>(`${this.appPath(appId)}/certificate`).then((certificate) => this.editDomain(appId, { certificate })),
        this.api.read<DnsState>(`${this.appPath(appId)}/dns`).then((dns) => this.showDns(appId, dns)),
        this.api.list<CloudConnection>(PATHS.connections).then((connections) => this.editDomain(appId, { connections }))
      ]);
      const failed = results.find((r) => r.status === "rejected");
      if (failed) throw failed.reason;
    });
  }

  public issueCertificate(appId: string) {
    return this.act(`certificate:${appId}`, async () => {
      this.editDomain(appId, { certificate: await this.api.post<Certificate>(`${this.appPath(appId)}/certificate`) });
      await this.loadApps();
    });
  }

  public saveDns(appId: string) {
    const { form } = this.state.domain(appId);
    return this.act(`dns:${appId}`, async () => this.showDns(appId, await this.api.post<DnsState>(`${this.appPath(appId)}/dns`, { ...form, ttl: Number(form.ttl) })));
  }
}
