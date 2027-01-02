export const PATHS = {
  repositories: "/api/v1/source-control/repositories",
  buildOptions: "/api/v1/deployments/build-options",
  buildSettings: "/api/v1/deployments/settings",
  deployments: "/api/v1/deployments",
  plans: "/api/v1/deployment-strategies/plans",
  autoscalers: "/api/v1/cluster/autoscalers",
  apps: "/api/v1/apps",
  ciTrust: "/api/v1/identity/ci-trust"
} as const;

export interface Repository { repositoryId: string; owner: string; name: string; defaultBranch?: string }
export interface Service { name: string; kind: string; dockerfilePath: string; contextDir: string; buildTarget: string; composeFile: string; ports?: readonly number[]; buildable: boolean }
export interface App { id: string; name: string; source?: { repositoryId?: string; branch?: string } }
export interface Environment { name: string; requiresApproval?: boolean }
export interface Named { id: string; name: string; replicas?: number }
export interface Trust { id: string; serviceName: string; environment: string; repositoryId: string; status: string; version: number }
export interface Setting { title: string; level: string; met: boolean; fix: string }
export interface BuildOptions { defaultMode: string; options: readonly { mode: string; available: boolean; reason?: string }[] }
export interface Reason { title: string; detail?: string; fix?: string }
export interface Run {
  id: string; service_name: string; environment: string; namespace: string; status: string; endpoint_url?: string; failure_reason?: string;
  stages?: readonly { stage: string; status: string; message?: string; reasons?: readonly Reason[] }[] | null;
}

export interface Lookups {
  repositories: readonly Repository[]; apps: readonly App[]; plans: readonly Named[];
  trusts: readonly Trust[]; settings: readonly Setting[]; build: BuildOptions | null;
}
export const NO_LOOKUPS: Lookups = { repositories: [], apps: [], plans: [], trusts: [], settings: [], build: null };

export interface Form {
  repositoryId: string; branch: string; commitSha: string; serviceId: string; serviceName: string;
  environment: string; namespace: string; port: string; clusterId: string; planId: string;
}
export const EMPTY_FORM: Form = { repositoryId: "", branch: "", commitSha: "", serviceId: "", serviceName: "", environment: "", namespace: "", port: "", clusterId: "", planId: "" };

export type StepId = "register" | "environment" | "deploy" | "rollout" | "autoscaling" | "exposure";
export type StepStatus = "pending" | "running" | "done" | "blocked";
// The times are when this page saw the step start and end; the platform does not record them.
export interface Step { status: StepStatus; note: string; startedAt?: number; finishedAt?: number }
export type Steps = Record<StepId, Step>;
export const STEP_TITLES: Record<StepId, string> = {
  register: "Register application", environment: "Add environment", deploy: "Build and deploy",
  rollout: "Rollout strategy", autoscaling: "Autoscaling", exposure: "Network exposure"
};
const pending: Step = { status: "pending", note: "" };
export const NO_STEPS: Steps = { register: pending, environment: pending, deploy: pending, rollout: pending, autoscaling: pending, exposure: pending };

export const serviceId = (s: Service): string => [s.composeFile, s.dockerfilePath, s.name].join("|");
export const deployable = (services: readonly Service[]): Service[] => services.filter((s) => s.buildable && s.dockerfilePath);

/** The server's default build mode, else the first platform build it reports as available. */
export function buildMode(build: BuildOptions | null): { mode: string; problem: string } {
  const platform = (build?.options ?? []).filter((o) => o.mode === "server" || o.mode === "ci");
  const preferred = platform.find((o) => o.mode === build?.defaultMode);
  const chosen = preferred?.available ? preferred : platform.find((o) => o.available);
  if (chosen) return { mode: chosen.mode, problem: "" };
  return { mode: "", problem: preferred?.reason ?? platform[0]?.reason ?? "The platform reports no available build." };
}

/** What certainly stops the button. The server still decides everything else. */
export function blockers(form: Form, service: Service | undefined, build: BuildOptions | null): string[] {
  return [
    !form.repositoryId && "Pick a repository.",
    form.repositoryId && !form.commitSha && "Pick a branch that has a commit.",
    form.commitSha && !service && "Pick a service that has a Dockerfile.",
    service && !form.serviceName && "Enter a service name.",
    !form.environment && "Pick an environment.",
    form.environment && !form.namespace && "Enter a namespace.",
    buildMode(build).problem
  ].filter((v): v is string => Boolean(v));
}

export const matchingTrust = (trusts: readonly Trust[], form: Form): Trust | undefined => {
  const found = trusts.filter((t) => t.serviceName === form.serviceName && t.environment === form.environment && t.repositoryId === form.repositoryId);
  return found.find((t) => t.status === "APPROVED") ?? found[0];
};

export function runBody(tenant: string, form: Form, service: Service, mode: string, replicas: number | undefined) {
  return {
    tenant_id: tenant, service_name: form.serviceName, namespace: form.namespace, environment: form.environment,
    ...(form.port ? { port: Number(form.port) } : {}),
    ...(form.clusterId ? { cluster_id: form.clusterId } : {}),
    ...(form.planId ? { strategy_id: form.planId, ...(replicas !== undefined ? { replicas } : {}) } : {}),
    repository_id: form.repositoryId, ref: form.branch, commit_sha: form.commitSha,
    dockerfile_path: service.dockerfilePath, context_dir: service.contextDir,
    ...(service.buildTarget ? { build_target: service.buildTarget } : {}),
    ...(service.composeFile ? { compose_file: service.composeFile } : {}),
    ...(service.kind === "compose" ? { compose_service: service.name } : {}),
    build_mode: mode, wait: false
  };
}

export function runProblem(run: Run): string {
  const failed = (run.stages ?? []).filter((s) => ["FAILED", "BLOCKED"].includes(s.status.toUpperCase()));
  const lines = failed.flatMap((s) => s.reasons?.length
    ? s.reasons.map((r) => [r.title, r.detail, r.fix && `What to do: ${r.fix}`].filter(Boolean).join(". "))
    : [`${s.stage}: ${s.message ?? s.status}`]);
  return lines.join("\n") || run.failure_reason || `The run ended as ${run.status}.`;
}

export const runningStage = (run: Run): string =>
  (run.stages ?? []).find((s) => s.status.toUpperCase() === "RUNNING")?.stage ?? run.status;
