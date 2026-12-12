import {
  ACTIONS_BY_STATE, BASE_URL_SCHEME, BindingDraft, CiRun, Connection, ConnectionAction, ConnectionDraft, Detection,
  Provider, RepositoryDraft, RunStep, TERMINAL_RUN_STATES, TriggerDraft
} from "../models/source-control-integration.model";

export type Problems<K extends string> = Partial<Record<K, string>>;

export const EMPTY_CONNECTION_DRAFT: ConnectionDraft = { name: "", providerType: "", authScheme: "", baseUrl: "", credentialRef: "" };

/** Segments allowed in an owner or repository name: no blanks, slashes or control characters. */
const SEGMENT = /^[^\s/\\]+$/;

export function providerOf(providers: readonly Provider[], type: string): Provider | undefined {
  return providers.find((p) => p.type === type);
}

/** Picking a provider resets what depends on it: the auth scheme falls to the only choice, and a templated host is filled in. */
export function selectProvider(draft: ConnectionDraft, providers: readonly Provider[], type: string): ConnectionDraft {
  const p = providerOf(providers, type);
  if (!p) return { ...draft, providerType: "", authScheme: "", baseUrl: "" };
  return {
    ...draft,
    providerType: p.type,
    authScheme: p.authSchemes.length === 1 ? (p.authSchemes[0] ?? "") : "",
    baseUrl: p.selfHosted ? "" : p.baseUrlTemplate
  };
}

/** Pre-fills provider and host from a detected repository URL; unknown providers leave the draft untouched. */
export function applyDetection(draft: ConnectionDraft, providers: readonly Provider[], found: Detection): ConnectionDraft {
  if (!providerOf(providers, found.providerType)) return draft;
  const next = selectProvider(draft, providers, found.providerType);
  return { ...next, baseUrl: found.baseUrl || next.baseUrl };
}

export function baseUrlProblem(value: string): string | undefined {
  let u: URL;
  try { u = new URL(value); } catch { return "Enter a full address such as https://git.example.com."; }
  if (u.protocol !== BASE_URL_SCHEME) return "The address must start with https://.";
  if (u.username || u.password) return "Remove the user name or password from the address.";
  if (u.search || u.hash) return "Remove the query or fragment from the address.";
  return undefined;
}

/**
 * The credential must be one of the secrets the user can pick (secrets-management paths),
 * so a pasted token is rejected here and the draft has no field to carry one.
 */
export function validateConnection(d: ConnectionDraft, providers: readonly Provider[], secretPaths: readonly string[]): Problems<keyof ConnectionDraft> {
  const out: Problems<keyof ConnectionDraft> = {};
  const p = providerOf(providers, d.providerType);
  if (!d.name.trim()) out.name = "Give the connection a name.";
  if (!p) out.providerType = "Choose a provider from the list.";
  if (p && !p.authSchemes.includes(d.authScheme)) out.authScheme = "Choose a sign-in method this provider supports.";
  const urlProblem = baseUrlProblem(d.baseUrl);
  if (urlProblem) out.baseUrl = urlProblem;
  if (!secretPaths.includes(d.credentialRef)) out.credentialRef = "Pick a stored secret. Tokens cannot be typed here.";
  return out;
}

export function validateRepository(d: RepositoryDraft, connection: Connection | undefined, provider: Provider | undefined): Problems<keyof RepositoryDraft> {
  const out: Problems<keyof RepositoryDraft> = {};
  if (!connection) out.connectionId = "Choose a connection.";
  else if (connection.state !== "ACTIVE") out.connectionId = "Only an active connection can register repositories.";
  if (!SEGMENT.test(d.owner)) out.owner = "Enter the owner or group without spaces or slashes.";
  if (!SEGMENT.test(d.name)) out.name = "Enter the repository name without spaces or slashes.";
  if (!d.purposes.length) out.purposes = "Choose at least one purpose.";
  else if (provider && d.purposes.some((x) => !provider.capabilities.includes(x))) out.purposes = "This provider does not offer one of the chosen purposes.";
  return out;
}

export function validateBinding(d: BindingDraft, ciSystems: readonly string[]): Problems<keyof BindingDraft> {
  const out: Problems<keyof BindingDraft> = {};
  if (!ciSystems.includes(d.ciSystem)) out.ciSystem = "Choose a CI system from the list.";
  if (!d.pipelineRef.trim()) out.pipelineRef = "Enter the pipeline or workflow to run.";
  return out;
}

export function validateTrigger(d: TriggerDraft): Problems<keyof TriggerDraft> {
  const out: Problems<keyof TriggerDraft> = {};
  if (!d.ref.trim()) out.ref = "Enter the branch or tag to build.";
  if (!d.commitSha.trim()) out.commitSha = "Enter the commit to build.";
  return out;
}

export const hasProblems = (p: object): boolean => Object.keys(p).length > 0;

export function actionsFor(c: Connection): readonly ConnectionAction[] {
  return ACTIONS_BY_STATE[c.state] ?? [];
}

export function isTerminal(run: Pick<CiRun, "state">): boolean {
  return TERMINAL_RUN_STATES.includes(run.state);
}

/** History oldest first, ending with the current state even if the server omitted that step. */
export function runTimeline(run: CiRun): RunStep[] {
  const steps = [...run.history].sort((a, b) => Date.parse(a.at) - Date.parse(b.at));
  const last = steps[steps.length - 1];
  if (!last || last.state !== run.state) steps.push({ state: run.state, at: run.updatedAt });
  return steps;
}

export function mergeById<T extends { publicId: string }>(current: readonly T[], changed: T): T[] {
  return current.some((x) => x.publicId === changed.publicId)
    ? current.map((x) => (x.publicId === changed.publicId ? changed : x))
    : [...current, changed];
}
