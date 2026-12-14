import {
  ACTIONS_BY_STATE, BASE_URL_SCHEME, BindingDraft, CiRun, Commit, Connection, ConnectionAction, ConnectionDraft,
  DeadLetterItem, Detection, LocalGitDraft, Provider, RepositoryDraft, RunStep, TERMINAL_RUN_STATES,
  TriggerDraft, Workflow, WorkflowDispatchDraft, WorkflowRunDetail
} from "../models/source-control-integration.model";

export type Problems<K extends string> = Partial<Record<K, string>>;

export const EMPTY_CONNECTION_DRAFT: ConnectionDraft = { name: "", providerType: "", authScheme: "", baseUrl: "", credentialRef: "" };
export const EMPTY_LOCAL_GIT_DRAFT: LocalGitDraft = {
  operation: "clone", branch: "", baseBranch: "", headBranch: "", createBranch: false, filePath: "", fileContent: "", message: ""
};

const SEGMENT = /^[^\s/\\]+$/;
const ACTIVE_WORKFLOW_STATUSES = new Set(["queued", "in_progress", "waiting", "requested", "pending"]);

export function providerOf(providers: readonly Provider[], type: string): Provider | undefined {
  return providers.find((p) => p.type === type);
}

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

export function validateCompare(base: string, head: string): Problems<"base" | "head"> {
  const out: Problems<"base" | "head"> = {};
  if (!base.trim()) out.base = "Choose a base ref.";
  if (!head.trim()) out.head = "Choose a head ref.";
  if (base.trim() && head.trim() && base.trim() === head.trim()) out.head = "Base and head refs must differ.";
  return out;
}

export function validateWorkflowDispatch(d: WorkflowDispatchDraft, workflows: readonly Workflow[]): Problems<keyof WorkflowDispatchDraft> {
  const out: Problems<keyof WorkflowDispatchDraft> = {};
  const wf = workflows.find((w) => w.workflowId === d.workflowId);
  if (!wf) out.workflowId = "Choose an active workflow.";
  else if (wf.state !== "active") out.workflowId = "Disabled workflows cannot be dispatched.";
  if (!d.ref.trim()) out.ref = "Enter the branch or tag ref to dispatch.";
  return out;
}

export function parseWorkflowInputsText(raw: string): Record<string, string> {
  const out: Record<string, string> = {};
  for (const line of raw.split(/\r?\n/)) {
    const trimmed = line.trim();
    if (!trimmed) continue;
    const eq = trimmed.indexOf("=");
    if (eq <= 0) continue;
    const key = trimmed.slice(0, eq).trim();
    const val = trimmed.slice(eq + 1).trim();
    if (key) out[key] = val;
  }
  return out;
}

export function isSafeRelativeFilePath(raw: string): boolean {
  const trimmed = raw.trim();
  if (!trimmed || trimmed.startsWith("/") || trimmed.includes("\\") || trimmed.includes("\0")) return false;
  return trimmed.split("/").every((seg) => seg !== "" && seg !== "." && seg !== ".." && seg !== ".git");
}

export function validateLocalGitDraft(d: LocalGitDraft, protectedBranches: readonly string[]): Problems<keyof LocalGitDraft> {
  const out: Problems<keyof LocalGitDraft> = {};
  if (d.operation === "checkout" && !d.branch.trim()) out.branch = "Enter the branch to check out.";
  if (d.operation === "commit") {
    if (!d.branch.trim()) out.branch = "Choose a working branch.";
    else if (protectedBranches.includes(d.branch.trim())) out.branch = "Protected branches cannot receive direct commits.";
    if (!d.message.trim()) out.message = "Enter a commit message.";
    if (!isSafeRelativeFilePath(d.filePath)) out.filePath = "Enter a safe relative file path without .. or .git.";
  }
  if (d.operation === "push") {
    if (!d.branch.trim()) out.branch = "Choose a branch to push.";
    else if (protectedBranches.includes(d.branch.trim())) out.branch = "Protected branches cannot be pushed directly.";
  }
  if (d.operation === "compare") {
    if (!d.baseBranch.trim()) out.baseBranch = "Choose a base branch.";
    if (!d.headBranch.trim()) out.headBranch = "Choose a head branch.";
  }
  return out;
}

export function isWorkflowRunActive(run: Pick<WorkflowRunDetail, "status">): boolean {
  return ACTIVE_WORKFLOW_STATUSES.has(run.status.toLowerCase());
}

export function formatArtifactBytes(sizeInBytes: string): string {
  const trimmed = sizeInBytes.trim();
  if (!/^\d+$/.test(trimmed)) return sizeInBytes;
  const n = BigInt(trimmed);
  if (n < 1024n) return `${n.toString()} B`;
  if (n < 1024n * 1024n) return `${(n / 1024n).toString()} KiB`;
  return `${(n / (1024n * 1024n)).toString()} MiB`;
}

export function commitAuthorOf(c: Commit): string {
  return c.authorName ?? c.author ?? "unknown";
}

export function commitDateOf(c: Commit): string {
  return c.authoredAt ?? c.committedAt ?? "";
}

export function removeDeadLetterById(items: readonly DeadLetterItem[], id: string): DeadLetterItem[] {
  return items.filter((item) => item.id !== id);
}

export const hasProblems = (p: object): boolean => Object.keys(p).length > 0;

export function actionsFor(c: Connection): readonly ConnectionAction[] {
  return ACTIONS_BY_STATE[c.state] ?? [];
}

export function isTerminal(run: Pick<CiRun, "state">): boolean {
  return TERMINAL_RUN_STATES.includes(run.state);
}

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
