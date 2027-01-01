import { BaseController, type Result } from "../../../shared/client-kernel/index";
import type { CloudConnectionHttpAdapter } from "../adapter/infrastructure-as-code.adapter";
import {
  type CloudConnectionModel, type CloudProvider, type ConnectionDraft, emptyDraft, providerModel
} from "../models/infrastructure-as-code.model";
import type { CloudConnectionsState } from "../state/infrastructure-as-code.state";

const splitRegions = (raw: string): string[] => raw.split(",").map((r) => r.trim()).filter(Boolean);

/** Fills what the typed identifiers already say; a value the user entered is never replaced. */
function withDerived(draft: ConnectionDraft): ConnectionDraft {
  const fields = { ...draft.fields };
  const accountId = /^arn:aws[\w-]*:iam::(\d{12}):role\//.exec(fields.roleArn ?? "")?.[1];
  const projectId = /@([a-z0-9-]+)\.iam\.gserviceaccount\.com$/.exec(fields.serviceAccount ?? "")?.[1];
  if (draft.provider === "AWS" && accountId && !fields.accountId) fields.accountId = accountId;
  if (draft.provider === "GCP" && projectId && !fields.projectId) fields.projectId = projectId;
  return { ...draft, fields };
}

export function draftOf(c: CloudConnectionModel): ConnectionDraft {
  const fields = Object.fromEntries(providerModel(c.provider).fields.map((f) => [f.key, String(c[f.key] ?? "")]));
  if (c.provider === "HTTP") fields.allowedPrivateCidr = c.allowedPrivateCidr ?? "";
  return { provider: c.provider, name: c.name, defaultRegion: c.defaultRegion, allowedRegions: (c.allowedRegions ?? []).join(", "), token: "", keyAddress: "", fields };
}

export function connectionBody(draft: ConnectionDraft): Record<string, unknown> {
  const model = providerModel(draft.provider);
  const fields = Object.fromEntries(model.fields.map((f) => [f.key, (draft.fields[f.key] ?? "").trim()]));
  const regions = model.usesRegions ? { defaultRegion: draft.defaultRegion.trim(), allowedRegions: splitRegions(draft.allowedRegions) } : {};
  const cidr = (draft.fields.allowedPrivateCidr ?? "").trim();
  const range = model.usesToken && cidr ? { allowedPrivateCidr: cidr } : {};
  return { name: draft.name.trim(), ...regions, ...fields, ...range };
}

export function patchBody(current: CloudConnectionModel, draft: ConnectionDraft): Record<string, unknown> {
  const before = connectionBody(draftOf(current));
  const cleared = before.allowedPrivateCidr ? { allowedPrivateCidr: "" } : {};
  const changed = Object.entries({ ...cleared, ...connectionBody(draft) }).filter(([k, v]) => JSON.stringify(before[k]) !== JSON.stringify(v));
  return Object.fromEntries(changed.filter(([k]) => !["accountId", "projectId"].includes(k)));
}

export class CloudConnectionsController extends BaseController<CloudConnectionsState> {
  constructor(state: CloudConnectionsState, private readonly api: CloudConnectionHttpAdapter, private readonly changed: () => void) {
    super(state);
  }

  public async load(token: string): Promise<void> {
    await this.run(async () => {
      const [list, trust] = await Promise.all([this.api.list(token), this.api.trustSetup(token)]);
      if (trust.success) {
        this.state.trust = trust.data.providers;
        this.state.privateRanges = trust.data.httpAllowedPrivateCidrs;
        this.state.secretPrefix = trust.data.secretPathPrefix;
      }
      if (list.success) this.state.connections = list.data.items;
      const [hosts, approvals] = await Promise.all([this.api.hosts(token), this.api.approvals(token)]);
      if (hosts.success) this.state.hosts = hosts.data.items;
      this.state.isAdmin = approvals.success;
      this.state.approvals = approvals.success ? approvals.data.items : [];
      this.state.loaded = true;
      return list;
    });
  }

  public choose(provider: CloudProvider): void {
    this.state.draft = emptyDraft(provider);
    this.state.editing = null;
    this.changed();
  }

  public change(patch: Partial<ConnectionDraft>): void {
    this.state.draft = withDerived({ ...this.state.draft, ...patch });
    this.changed();
  }

  public edit(connection: CloudConnectionModel | null): void {
    this.state.editing = connection;
    this.state.draft = connection ? draftOf(connection) : emptyDraft(this.state.draft.provider);
    this.changed();
  }

  public async save(token: string): Promise<boolean> {
    const { draft, editing } = this.state;
    const ok = await this.run(() => (editing ? this.update(token, editing, draft) : this.create(token, draft)));
    if (!ok) return false;
    this.edit(null);
    await this.load(token);
    return true;
  }

  public async validate(token: string, c: CloudConnectionModel): Promise<void> {
    await this.thenReload(token, () => this.api.validate(token, c.connectionId));
  }

  public async disconnect(token: string, c: CloudConnectionModel): Promise<void> {
    this.state.details = null;
    await this.thenReload(token, () => this.api.disconnect(token, c));
  }

  public async showDetails(token: string, c: CloudConnectionModel): Promise<void> {
    await this.run(async () => {
      const res = await this.api.details(token, c.connectionId, c.defaultRegion);
      this.state.details = res.success ? res.data : null;
      return res;
    });
  }

  public async approve(token: string, c: CloudConnectionModel): Promise<void> {
    await this.thenReload(token, () => this.api.approve(token, c));
  }

  public changeHost(hostDraft: string): void {
    this.state.hostDraft = hostDraft;
    this.changed();
  }

  public async addHost(token: string): Promise<void> {
    const host = this.state.hostDraft.trim();
    this.state.hostDraft = "";
    await this.thenReload(token, () => this.api.addHost(token, host));
  }

  public async removeHost(token: string, host: string): Promise<void> {
    await this.thenReload(token, () => this.api.removeHost(token, host));
  }

  private async create(token: string, draft: ConnectionDraft): Promise<Result<unknown, Error>> {
    const model = providerModel(draft.provider);
    const body = { ...connectionBody(draft), provider: draft.provider, authType: model.authType };
    if (!model.usesToken) return this.api.create(token, body);
    return this.withToken(token, draft, (credentialReference) => this.api.create(token, { ...body, credentialReference }));
  }

  private async update(token: string, current: CloudConnectionModel, draft: ConnectionDraft): Promise<Result<unknown, Error>> {
    const body = patchBody(current, draft);
    if (!providerModel(draft.provider).usesToken || !draft.token) return this.api.update(token, current, body);
    return this.withToken(token, draft, (credentialReference) => this.api.update(token, current, { ...body, credentialReference }));
  }

  private async withToken(token: string, draft: ConnectionDraft, use: (reference: string) => Promise<Result<unknown, Error>>): Promise<Result<unknown, Error>> {
    const keyAddress = draft.keyAddress.trim();
    if (keyAddress) {
      const registered = await this.api.registerKey(token, keyAddress);
      if (!registered.success) return registered;
    }
    const stored = await this.api.storeToken(token, this.state.secretPrefix, draft.token);
    if (!stored.success) return stored;
    const saved = await use(stored.data.path);
    if (!saved.success) await this.api.revokeToken(token, stored.data.publicId);
    return saved;
  }

  private async thenReload(token: string, action: () => Promise<Result<unknown, Error>>): Promise<void> {
    await this.run(action);
    const failure = this.state.errorMessage;
    await this.load(token);
    if (failure) this.setFailure(new Error(failure));
    this.changed();
  }

  private async run(action: () => Promise<Result<unknown, Error>>): Promise<boolean> {
    this.setPending();
    this.changed();
    const res = await action();
    if (res.success) this.setSuccess();
    else this.setFailure(res.error);
    this.changed();
    return res.success;
  }
}
