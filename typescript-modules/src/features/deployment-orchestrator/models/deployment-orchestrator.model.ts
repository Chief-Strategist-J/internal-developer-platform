export interface DeployRunRequestModel {
  tenant_id: string;
  service_name: string;
  namespace?: string;
  environment: string;
  image_repository?: string;
  image_digest?: string;
  port?: number;
  replicas?: number;
  strategy?: string;
  strategy_id?: string;
  wait?: boolean;
  repository_id?: string;
  repository_owner?: string;
  repository_name?: string;
  ref?: string;
  commit_sha?: string;
  dockerfile_path?: string;
  context_dir?: string;
  build_target?: string;
  compose_file?: string;
  compose_service?: string;
  build_mode?: BuildMode;
}

export interface FailureReasonWire {
  readonly code: string;
  readonly severity: "critical" | "high" | "medium" | "low" | "unknown";
  readonly title: string;
  readonly detail?: string;
  readonly fix?: string;
}

export interface DeploymentStageResultModel {
  stage: string;
  status: string;
  message?: string;
  reasons?: FailureReasonWire[];
  started_at?: string;
  finished_at?: string;
  duration_ms: number;
}

/** Live pod of a run, as the single-run read reports it. */
export interface RunPod { name: string; phase: string; ready: boolean; restarts: number; reason?: string; image?: string; node?: string }

export interface DeploymentRunModel {
  /** Only on the single-run read. */
  pods?: readonly RunPod[];
  pods_unavailable?: boolean;
  id: string;
  tenant_id: string;
  service_name: string;
  namespace: string;
  environment: string;
  image_repository: string;
  image_digest: string;
  port: number;
  replicas: number;
  strategy: string;
  strategy_id?: string;
  status: string;
  endpoint_url?: string;
  repository_id?: string;
  repository_owner?: string;
  repository_name?: string;
  repository_url?: string;
  ref?: string;
  commit_sha?: string;
  commit_message?: string;
  commit_author?: string;
  dockerfile_path?: string;
  context_dir?: string;
  build_mode?: BuildMode;
  build_target?: string;
  compose_file?: string;
  compose_service?: string;
  build_provider?: string;
  ci_run_id?: string;
  ci_run_url?: string;
  build_started_at?: string;
  build_finished_at?: string;
  build_duration_ms?: number;
  triggered_by?: string;
  failure_reason?: string;
  rolled_back_from_run_id?: string;
  rollback_reason?: string;
  stages: DeploymentStageResultModel[];
  created_at: string;
  updated_at: string;
}

export interface Source { repositoryId: string; owner: string; name: string; ref: string; commitSha: string; dockerfilePath: string; dockerfileName: string; suggestedServiceName: string; detectedPorts: readonly number[]; contextDir: string; buildTarget: string; composeFile: string; composeService: string }
export type SelectedService = Pick<Source, "dockerfilePath" | "dockerfileName" | "suggestedServiceName" | "detectedPorts" | "contextDir" | "buildTarget" | "composeFile" | "composeService">;
export const NO_DOCKERFILE: SelectedService = { dockerfilePath: "", dockerfileName: "", suggestedServiceName: "", detectedPorts: [], contextDir: "", buildTarget: "", composeFile: "", composeService: "" };
export const NO_SOURCE: Source = { repositoryId: "", owner: "", name: "", ref: "", commitSha: "", ...NO_DOCKERFILE };

export const REPOSITORY_ROOT_LABEL = "repository root";
const ROOT_DIRS: readonly string[] = ["", "."];

export interface DockerfileOptionInput { path: string; contextDir: string; fileName: string; suggestedServiceName: string }

export function dockerfileFolderLabel(contextDir: string): string {
  return ROOT_DIRS.includes(contextDir) ? REPOSITORY_ROOT_LABEL : contextDir;
}

export function prefillFromDockerfile(
  current: { serviceName: string; port: number | "" },
  detected: Pick<Source, "suggestedServiceName" | "detectedPorts">
): { serviceName?: string; port?: number } {
  const firstPort = detected.detectedPorts[0];
  return {
    ...(!current.serviceName && detected.suggestedServiceName ? { serviceName: detected.suggestedServiceName } : {}),
    ...(current.port === "" && firstPort !== undefined ? { port: firstPort } : {})
  };
}

export interface DockerfileDetailInput extends DockerfileOptionInput {
  stages: number;
  baseImages: readonly string[];
  exposedPorts: readonly number[];
  entrypoint: string;
  cmd: string;
  user: string;
  workdir: string;
}

export function dockerfileDetailEntries(d: DockerfileDetailInput): readonly (readonly [label: string, value: string])[] {
  const entries: readonly (readonly [string, string | undefined])[] = [
    ["File name", d.fileName || undefined],
    ["Folder", dockerfileFolderLabel(d.contextDir)],
    ["Service name", d.suggestedServiceName],
    ["Stages", d.stages > 0 ? String(d.stages) : undefined],
    ["Base images", d.baseImages.join(", ")],
    ["Exposed ports", d.exposedPorts.join(", ")],
    ["Entrypoint", d.entrypoint],
    ["Command", d.cmd],
    ["User", d.user],
    ["Working directory", d.workdir]
  ];
  return entries.filter((e): e is readonly [string, string] => Boolean(e[1]));
}

export const COMMIT_SHA_DISPLAY_LENGTH = 8;

export function runDetailEntries(run: DeploymentRunModel): readonly (readonly [label: string, value: string])[] {
  const repository = run.repository_owner && run.repository_name ? `${run.repository_owner}/${run.repository_name}` : run.repository_id;
  const entries: readonly (readonly [string, string | undefined])[] = [
    ["Repository", repository],
    ["Branch", run.ref],
    ["Commit", run.commit_sha?.slice(0, COMMIT_SHA_DISPLAY_LENGTH)],
    ["Dockerfile", run.dockerfile_path],
    ["Build mode", run.build_mode],
    ["Image repository", run.image_repository],
    ["Image digest", run.image_digest],
    ["Environment", run.environment],
    ["Namespace", run.namespace],
    ["Endpoint", run.endpoint_url]
  ];
  return entries.filter((e): e is readonly [string, string] => Boolean(e[1]));
}

const LINK_PROTOCOLS: readonly string[] = ["https:", "http:"];

export function repositoryLinkUrl(run: Pick<DeploymentRunModel, "repository_url" | "repository_owner" | "repository_name">): string | undefined {
  if (!run.repository_url || !run.repository_owner || !run.repository_name) return undefined;
  try {
    const url = new URL(run.repository_url);
    const path = url.pathname.replace(/\/+$/, "");
    return LINK_PROTOCOLS.includes(url.protocol) && path === `/${run.repository_owner}/${run.repository_name}` ? `${url.origin}${path}` : undefined;
  } catch {
    return undefined;
  }
}

const MS_PER_SECOND = 1000;
const SECONDS_PER_MINUTE = 60;

export function formatDurationMs(ms: number): string {
  if (ms < MS_PER_SECOND) return `${ms} ms`;
  const totalSeconds = Math.round(ms / MS_PER_SECOND);
  const minutes = Math.floor(totalSeconds / SECONDS_PER_MINUTE);
  return minutes ? `${minutes} min ${totalSeconds % SECONDS_PER_MINUTE} s` : `${totalSeconds} s`;
}

export function runElapsedMs(run: Pick<DeploymentRunModel, "created_at" | "updated_at">): number | undefined {
  const ms = Date.parse(run.updated_at) - Date.parse(run.created_at);
  return Number.isFinite(ms) && ms >= 0 ? ms : undefined;
}

export interface StrategySelection { id: string; replicas?: number }
export const NO_STRATEGY: StrategySelection = { id: "" };

export function strategyPayload(s: StrategySelection): Pick<DeployRunRequestModel, "strategy_id" | "replicas"> {
  return s.id ? { strategy_id: s.id, ...(s.replicas !== undefined ? { replicas: s.replicas } : {}) } : {};
}

export type BuildMode = "local" | "server" | "ci";
export const DEFAULT_BUILD_MODE: BuildMode = "server";
export const BUILD_MODE_OPTIONS: readonly { value: BuildMode; label: string; disabled: boolean }[] = [
  { value: "server", label: "Server build", disabled: false },
  { value: "ci", label: "CI build (premium)", disabled: false },
  { value: "local", label: "Local (idp CLI)", disabled: true }
];
export const BUILD_MODE_NOTES: Readonly<Record<BuildMode, string>> = {
  server: "The platform builds the image from the selected commit.",
  ci: "CI builds are a paid option billed later.",
  local: "Run idp deploy from your machine."
};
export interface BuildOptionWire { mode: BuildMode; available: boolean; target?: string; reason?: string }
export interface BuildOptionsWire { defaultMode: string; options: readonly BuildOptionWire[] }
export const LOCAL_HOST_TARGET = "local-host";
export const LOCAL_BUILD_LABEL = "Local build (this machine, then your cluster)";
export const BUILD_UNAVAILABLE_SUFFIX = "not available";

export function buildModeChoices(wire: BuildOptionsWire | null): { value: BuildMode; label: string; disabled: boolean }[] {
  return BUILD_MODE_OPTIONS.map((o) => {
    const w = wire?.options.find((x) => x.mode === o.value);
    if (!w) return { ...o };
    const label = o.value === "server" && w.target === LOCAL_HOST_TARGET ? LOCAL_BUILD_LABEL : o.label;
    return { value: o.value, label: w.available ? label : `${label} - ${BUILD_UNAVAILABLE_SUFFIX}`, disabled: !w.available };
  });
}

export const buildModeUnavailableReason = (wire: BuildOptionsWire | null, mode: BuildMode): string =>
  wire?.options.find((o) => o.mode === mode && !o.available)?.reason ?? "";

export function initialBuildMode(wire: BuildOptionsWire | null): BuildMode {
  const d = wire?.defaultMode;
  return d === "server" || d === "ci" ? d : DEFAULT_BUILD_MODE;
}

export const STAGE_SUMMARY_MAX = 160;
export function stageSummary(message: string): string {
  const lines = message.split("\n").map((l) => l.trim()).filter(Boolean);
  const last = lines[lines.length - 1] ?? "";
  return last.length > STAGE_SUMMARY_MAX ? `${last.slice(0, STAGE_SUMMARY_MAX)}...` : last;
}

export const PREMIUM_BADGE_LABEL = "Premium";
export const BUILD_WORKFLOW_MISSING_CODE = "BUILD_WORKFLOW_MISSING";

export const isPlatformBuild = (mode: BuildMode): boolean => mode !== "local";

export function buildSourcePayload(source: Source, buildMode: BuildMode): Pick<DeployRunRequestModel, "repository_id" | "repository_owner" | "repository_name" | "ref" | "commit_sha" | "dockerfile_path" | "context_dir" | "build_target" | "compose_file" | "compose_service" | "build_mode"> {
  // Server and CI builds derive owner/name server-side and reject them (DO-BUILD-PROVENANCE); only local mode sends them.
  const identity = isPlatformBuild(buildMode) ? {} : { repository_owner: source.owner, repository_name: source.name };
  const repo = source.repositoryId ? { repository_id: source.repositoryId, ...identity, ref: source.ref, commit_sha: source.commitSha } : {};
  const dockerfile = source.dockerfilePath ? { dockerfile_path: source.dockerfilePath } : {};
  if (!isPlatformBuild(buildMode)) return { ...repo, ...dockerfile };
  return {
    ...repo,
    ...dockerfile,
    ...(source.dockerfilePath ? { context_dir: source.contextDir } : {}),
    ...(source.buildTarget ? { build_target: source.buildTarget } : {}),
    ...(source.composeFile ? { compose_file: source.composeFile } : {}),
    ...(source.composeService ? { compose_service: source.composeService } : {}),
    build_mode: buildMode
  };
}

const imageName = (repository: string): string => repository.replace(/:[^/:]*$/, "");

const hasBuildSource = (run: DeploymentRunModel): boolean =>
  Boolean(run.build_mode && isPlatformBuild(run.build_mode) && run.repository_id && run.commit_sha && run.dockerfile_path);

/**
 * The run whose stored source rebuilds this run's image: the run itself when the platform built it,
 * otherwise a platform-built run that produced the same image (a redeploy or rollback carries no source).
 * shortcut: only the loaded runs are searched; an older build falls back to the stored image.
 */
export function rebuildSourceOf(run: DeploymentRunModel, runs: readonly DeploymentRunModel[]): DeploymentRunModel | undefined {
  if (hasBuildSource(run)) return run;
  return runs.find((other) => hasBuildSource(other) && other.service_name === run.service_name
    && other.image_digest === run.image_digest && imageName(other.image_repository) === imageName(run.image_repository));
}

/**
 * Start or restart a finished run. The image of a platform build may be gone from the node, so it is built
 * again from the pinned commit; any other image is deployed again by digest. Null when neither is stored.
 */
export function restartRequest(run: DeploymentRunModel, runs: readonly DeploymentRunModel[], tenantId: string): DeployRunRequestModel | null {
  const source = rebuildSourceOf(run, runs);
  if (!source && !(run.image_repository && run.image_digest)) return null;
  const target = {
    tenant_id: tenantId, service_name: run.service_name, namespace: run.namespace, environment: run.environment,
    port: run.port, replicas: run.replicas, strategy: run.strategy, ...(run.strategy_id ? { strategy_id: run.strategy_id } : {})
  };
  if (!source) return { ...target, image_repository: run.image_repository, image_digest: run.image_digest, wait: true };
  const stored: Source = {
    ...NO_SOURCE, repositoryId: source.repository_id ?? "", ref: source.ref ?? "", commitSha: source.commit_sha ?? "",
    dockerfilePath: source.dockerfile_path ?? "", contextDir: source.context_dir ?? "", buildTarget: source.build_target ?? "",
    composeFile: source.compose_file ?? "", composeService: source.compose_service ?? ""
  };
  return { ...target, ...buildSourcePayload(stored, source.build_mode as BuildMode), wait: false };
}

/** What a run is doing now, in the words shown above its pipeline. Empty once it is ready. */
export function runPhaseNotice(run: DeploymentRunModel): { failed: boolean; text: string } | null {
  if (run.status === "READY") return null;
  if (isTerminalRunStatus(run.status)) return { failed: true, text: `Failed: ${run.failure_reason || "no reason was recorded"}` };
  const building = run.build_mode && isPlatformBuild(run.build_mode) && !run.image_digest;
  return { failed: false, text: building ? `Rebuilding the image from commit ${run.commit_sha?.slice(0, COMMIT_SHA_DISPLAY_LENGTH) ?? ""}.` : "Starting the app on the cluster." };
}

/** Structural shape of a Kubernetes focus request; the app shell maps it to the cluster view. */
export interface KubernetesFocusRequest {
  runId?: string;
  service?: string;
  namespace?: string;
}

export const MAX_ROLLBACK_REASON_LENGTH = 512;

/** One side of a rollback preview. Structural copy of the rollback API shape; passed in by the app shell. */
export interface RollbackTargetRun {
  runId: string;
  imageRepository: string;
  imageDigest: string;
  commitSha: string;
  ref: string;
}

export interface RollbackTargetView {
  canRollBack: boolean;
  reason: string;
  current: RollbackTargetRun | null;
  target: RollbackTargetRun | null;
}

export type RollbackTargetLoader = (runId: string) => Promise<RollbackTargetView | null>;

export function rollbackReasonError(reason: string): "required" | "tooLong" | "multiline" | "" {
  const text = reason.trim();
  if (!text) return "required";
  if (text.length > MAX_ROLLBACK_REASON_LENGTH) return "tooLong";
  return /[\r\n]/.test(text) ? "multiline" : "";
}

export const canViewInKubernetes = (run: Pick<DeploymentRunModel, "status">): boolean => run.status === "READY";

const FULL_SHA =/^[0-9a-f]{40}$/i;

export type RequestProblemKey = "commit" | "dockerfile" | "branch";

export function buildRequestProblem(source: Pick<Source, "commitSha" | "dockerfilePath" | "ref">, mode: BuildMode): RequestProblemKey | "" {
  if (!isPlatformBuild(mode)) return "";
  if (!FULL_SHA.test(source.commitSha)) return "commit";
  if (!source.dockerfilePath) return "dockerfile";
  if (mode === "ci" && !source.ref) return "branch";
  return "";
}

export const isCiDispatchFailure = (run: Pick<DeploymentRunModel, "build_mode" | "stages">): boolean =>
  run.build_mode === "ci" && run.stages.some((s) => s.stage === "ci_dispatch" && s.status.toUpperCase() === "FAILED");

export const isScanSkipped = (s: Pick<DeploymentStageResultModel, "stage" | "message">): boolean =>
  s.stage === "image_gate" && /skipped/i.test(s.message ?? "");

export const isStageRunning = (s: Pick<DeploymentStageResultModel, "status">): boolean => s.status.toUpperCase() === "RUNNING";

export type RunProgressCheck = { status: string };
export const TERMINAL_RUN_STATUSES: readonly string[] = ["READY", "BLOCKED", "FAILED"];
export const POLL_INTERVAL_MS = 2000;
export const POLL_MAX_BACKOFF_MS = 30000;
export const POLL_MAX_CONSECUTIVE_ERRORS = 6;

export const isTerminalRunStatus = (status: string): boolean => TERMINAL_RUN_STATUSES.includes(status.toUpperCase());

export function nextPollDelayMs(consecutiveErrors: number): number {
  return Math.min(POLL_INTERVAL_MS * 2 ** consecutiveErrors, POLL_MAX_BACKOFF_MS);
}

export function shouldContinuePolling(run: RunProgressCheck, consecutiveErrors: number): boolean {
  return !isTerminalRunStatus(run.status) && consecutiveErrors < POLL_MAX_CONSECUTIVE_ERRORS;
}

/** A run stuck in a non-terminal status is watched for at most this long, then the user decides to resume. */
export const POLL_MAX_RUN_MS = 15 * 60 * 1000;

export type PollDecision = "poll" | "pause-hidden" | "done" | "errors" | "ceiling";

export function pollDecision(o: { status: string; consecutiveErrors: number; watchedMs: number; hidden: boolean }): PollDecision {
  if (isTerminalRunStatus(o.status)) return "done";
  if (o.consecutiveErrors >= POLL_MAX_CONSECUTIVE_ERRORS) return "errors";
  if (o.watchedMs >= POLL_MAX_RUN_MS) return "ceiling";
  return o.hidden ? "pause-hidden" : "poll";
}

export const SERVICE_KIND_LABELS = { compose: "Compose service", dockerfile: "Dockerfile", image: "Image only" } as const;
export const SEARCH_DEBOUNCE_MS = 300;

export interface ServiceInput {
  name: string;
  kind: keyof typeof SERVICE_KIND_LABELS;
  composeFile: string;
  dockerfilePath: string;
  contextDir: string;
  buildTarget: string;
  image: string;
  ports: readonly number[];
  dependsOn: readonly string[];
  profiles: readonly string[];
  buildable: boolean;
  warnings: readonly string[];
}

export const COMPOSE_PROBLEM_WARNINGS: readonly string[] = ["invalid compose YAML", "compose file could not be read"];

export const isComposeProblem = (s: Pick<ServiceInput, "kind" | "buildable" | "warnings">): boolean =>
  s.kind === "compose" && !s.buildable && s.warnings.some((w) => COMPOSE_PROBLEM_WARNINGS.includes(w));

export const serviceKey =(s: Pick<ServiceInput, "name" | "composeFile" | "dockerfilePath">): string => [s.composeFile, s.dockerfilePath, s.name].join("|");

export function filterServices<T extends ServiceInput>(services: readonly T[], query: string): readonly T[] {
  const q = query.trim().toLowerCase();
  if (!q) return services;
  return services.filter((s) => [s.name, s.dockerfilePath, s.composeFile, s.contextDir, s.image].some((v) => v.toLowerCase().includes(q)));
}

export const serviceCountNote = (count: number): string => (count > 1 ? `${count} services found. Each one can be deployed separately.` : "");

const baseName = (path: string): string => path.slice(path.lastIndexOf("/") + 1);

export function sourceFieldsFromService(s: ServiceInput): SelectedService {
  return {
    dockerfilePath: s.dockerfilePath,
    dockerfileName: baseName(s.dockerfilePath),
    suggestedServiceName: s.name,
    detectedPorts: s.ports,
    contextDir: s.contextDir,
    buildTarget: s.buildTarget,
    composeFile: s.composeFile,
    composeService: s.kind === "compose" ? s.name : ""
  };
}

export function serviceSummaryLines(s: ServiceInput): readonly (readonly [label: string, value: string])[] {
  const entries: readonly (readonly [string, string | undefined])[] = [
    ["Compose file", s.composeFile],
    ["Dockerfile", s.dockerfilePath],
    ["Folder", s.dockerfilePath ? dockerfileFolderLabel(s.contextDir) : undefined],
    ["Build target", s.buildTarget],
    ["Image", s.image],
    ["Ports", s.ports.join(", ")],
    ["Depends on", s.dependsOn.join(", ")],
    ["Profiles", s.profiles.join(", ")],
    ["Warnings", s.warnings.join("; ")]
  ];
  return entries.filter((e): e is readonly [string, string] => Boolean(e[1]));
}

export type PipelineStageId = "source" | "build" | "gates" | "deploy";
export type PipelineStageStatus = "PASSED" | "RUNNING" | "QUEUED" | "BLOCKED" | "FAILED" | "SKIPPED" | "PENDING";

export interface PipelineStageView {
  id: PipelineStageId;
  step: number;
  title: string;
  subtitle: string;
  status: PipelineStageStatus;
  provider?: string;
  commandOrDispatch?: string;
  startedAt?: string;
  finishedAt?: string;
  durationMs?: number;
  reason?: string;
  stages: DeploymentStageResultModel[];
}

const SOURCE_STAGE_NAMES: readonly string[] = ["source_fetch", "source_scan"];
const SERVER_BUILD_STAGE_NAMES: readonly string[] = ["build", "image_import"];
const CI_BUILD_STAGE_NAMES: readonly string[] = ["ci_dispatch", "ci_build", "ci_artifact"];
const GATE_STAGE_NAMES: readonly string[] = ["image_gate", "identity-integration", "image-security", "policy-as-code"];
const DEPLOY_STAGE_NAMES: readonly string[] = ["provision-and-rollout", "compensate-workload"];

function aggregateStageStatus(stages: readonly DeploymentStageResultModel[], fallback: PipelineStageStatus): PipelineStageStatus {
  if (!stages.length) return fallback;
  const upper = stages.map((s) => s.status.toUpperCase());
  if (upper.some((s) => s === "FAILED")) return "FAILED";
  if (upper.some((s) => s === "BLOCKED")) return "BLOCKED";
  if (upper.some((s) => s === "RUNNING")) return "RUNNING";
  if (upper.some((s) => s === "QUEUED")) return "QUEUED";
  if (stages.every((s) => isScanSkipped(s) || /skipped/i.test(s.status))) return "SKIPPED";
  if (upper.every((s) => s === "PASSED")) return "PASSED";
  return fallback;
}

function stageWindow(stages: readonly DeploymentStageResultModel[]): { startedAt?: string; finishedAt?: string; durationMs?: number } {
  const started = stages.map((s) => s.started_at).filter((v): v is string => Boolean(v));
  const finished = stages.map((s) => s.finished_at).filter((v): v is string => Boolean(v));
  const totalMs = stages.reduce((acc, s) => acc + (s.duration_ms > 0 ? s.duration_ms : 0), 0);
  return {
    startedAt: started[0],
    finishedAt: finished[finished.length - 1],
    durationMs: totalMs > 0 ? totalMs : undefined
  };
}

function stageReason(stages: readonly DeploymentStageResultModel[], fallback?: string): string | undefined {
  const problematic = stages.find((s) => ["FAILED", "BLOCKED"].includes(s.status.toUpperCase()) && s.message);
  if (problematic?.message) return problematic.message;
  const skipped = stages.find((s) => (isScanSkipped(s) || /skipped/i.test(s.message ?? "")) && s.message);
  if (skipped?.message) return skipped.message;
  return fallback;
}

export function buildModeStageLabel(mode?: BuildMode): string {
  if (mode === "local") return "Local";
  if (mode === "ci") return "CI-CD";
  return "Platform";
}

export function buildProviderLabel(run: Pick<DeploymentRunModel, "build_mode" | "build_provider">): string {
  if (run.build_provider) return run.build_provider;
  if (run.build_mode === "local") return "idp-cli (local host)";
  if (run.build_mode === "ci") return "CI workflow";
  return "Platform builder";
}

export function buildCommandOrDispatch(run: Pick<DeploymentRunModel, "build_mode" | "service_name" | "environment" | "dockerfile_path" | "ci_run_id" | "stages">): string {
  if (run.build_mode === "local") {
    const df = run.dockerfile_path ? ` --dockerfile ${run.dockerfile_path}` : "";
    return `idp deploy --service ${run.service_name} --env ${run.environment}${df}`;
  }
  if (run.build_mode === "ci") {
    const dispatch = run.stages.find((s) => s.stage === "ci_dispatch");
    if (run.ci_run_id) return `CI workflow run #${run.ci_run_id}`;
    return dispatch?.message || "CI workflow dispatch";
  }
  return run.dockerfile_path ? `Platform build (${run.dockerfile_path})` : "Platform container build";
}

export function buildPipelineStages(run: DeploymentRunModel): readonly PipelineStageView[] {
  const byNames = (names: readonly string[]) => run.stages.filter((s) => names.includes(s.stage));
  const sourceStages = byNames(SOURCE_STAGE_NAMES);
  const buildNames = run.build_mode === "ci" ? CI_BUILD_STAGE_NAMES : run.build_mode === "local" ? ["build"] : SERVER_BUILD_STAGE_NAMES;
  const buildStages = byNames(buildNames);
  const gateStages = byNames(GATE_STAGE_NAMES);
  const deployStages = byNames(DEPLOY_STAGE_NAMES);

  const repoLabel = run.repository_owner && run.repository_name ? `${run.repository_owner}/${run.repository_name}` : run.repository_id;
  const sourceSubtitle = repoLabel ? `${repoLabel}${run.ref ? `@${run.ref}` : ""}` : run.build_mode === "local" ? "Local workspace (idp CLI)" : "Repository & Dockerfile";
  const sourceFallback: PipelineStageStatus =
    run.build_mode === "local"
      ? (run.image_repository || run.dockerfile_path || run.commit_sha ? "PASSED" : "PENDING")
      : buildStages.length > 0 || run.commit_sha || run.dockerfile_path
        ? "PASSED"
        : run.status === "FAILED"
          ? "FAILED"
          : "PENDING";
  const sourceWin = stageWindow(sourceStages);
  const sourceStatus = aggregateStageStatus(sourceStages, sourceFallback);
  // A step after a failed one never ran, so the run's FAILED status must not mark it failed.
  const sourceFailed = sourceStages.length > 0 && sourceStatus === "FAILED";

  const buildFallback: PipelineStageStatus = sourceFailed
    ? "PENDING"
    : run.build_mode === "local"
      ? (run.image_repository && run.image_digest ? "PASSED" : run.status === "FAILED" ? "FAILED" : "PENDING")
      : run.image_digest
        ? "PASSED"
        : run.status === "FAILED"
          ? "FAILED"
          : "PENDING";
  const buildStatus = aggregateStageStatus(buildStages, buildFallback);
  const buildWin = stageWindow(buildStages);

  const gateFallback: PipelineStageStatus =
    run.status === "CHECKING_GATES"
      ? "RUNNING"
      : ["READY", "DEPLOYING", "PROVISIONING"].includes(run.status.toUpperCase())
        ? "PASSED"
        : run.status === "BLOCKED"
          ? "BLOCKED"
          : "PENDING";
  const gateStatus = aggregateStageStatus(gateStages, gateFallback);
  const gateWin = stageWindow(gateStages);

  const deployFallback: PipelineStageStatus =
    run.status === "READY"
      ? "PASSED"
      : ["PROVISIONING", "DEPLOYING"].includes(run.status.toUpperCase())
        ? "RUNNING"
        : run.status === "FAILED" && !sourceFailed && buildStatus !== "FAILED"
          ? "FAILED"
          : run.status === "BLOCKED"
            ? "BLOCKED"
            : "PENDING";
  const deployStatus = aggregateStageStatus(deployStages, deployFallback);
  const deployWin = stageWindow(deployStages);

  return [
    {
      id: "source",
      step: 1,
      title: "1. Source & Dockerfile",
      subtitle: sourceSubtitle,
      status: sourceStatus,
      startedAt: sourceWin.startedAt,
      finishedAt: sourceWin.finishedAt,
      durationMs: sourceWin.durationMs,
      reason: stageReason(sourceStages),
      stages: sourceStages
    },
    {
      id: "build",
      step: 2,
      title: `2. Image Build (${buildModeStageLabel(run.build_mode)})`,
      subtitle: run.image_repository || "Container image build",
      status: buildStatus,
      provider: buildProviderLabel(run),
      commandOrDispatch: buildCommandOrDispatch(run),
      startedAt: run.build_started_at ?? buildWin.startedAt,
      finishedAt: run.build_finished_at ?? buildWin.finishedAt,
      durationMs: run.build_duration_ms ?? buildWin.durationMs,
      reason: stageReason(buildStages, buildStatus === "FAILED" ? run.failure_reason : undefined),
      stages: buildStages
    },
    {
      id: "gates",
      step: 3,
      title: "3. Security & Policy Gates",
      subtitle: "Image security, identity & policy-as-code",
      status: gateStatus,
      startedAt: gateWin.startedAt,
      finishedAt: gateWin.finishedAt,
      durationMs: gateWin.durationMs,
      reason: stageReason(gateStages, gateStatus === "BLOCKED" ? run.failure_reason : undefined),
      stages: gateStages
    },
    {
      id: "deploy",
      step: 4,
      title: "4. Cluster Deploy",
      subtitle: `${run.environment}${run.namespace ? ` (${run.namespace})` : ""}`,
      status: deployStatus,
      startedAt: deployWin.startedAt,
      finishedAt: deployWin.finishedAt,
      durationMs: deployWin.durationMs,
      reason: stageReason(deployStages, deployStatus === "FAILED" ? run.failure_reason : undefined),
      stages: deployStages
    }
  ];
}

export type SettingLevel = "critical" | "recommended" | "optional";

export interface SettingItemWire {
  readonly key: string;
  readonly title: string;
  readonly group: string;
  readonly level: SettingLevel;
  readonly met: boolean;
  readonly value: string;
  readonly source: "tenant" | "platform" | "unset";
  readonly editable: boolean;
  readonly why: string;
  readonly fix: string;
  readonly readOnlyReason?: string;
  readonly options?: readonly { readonly value: string; readonly label: string }[];
}

export interface FailureGuideWire {
  readonly match: string;
  readonly stage?: string;
  readonly title: string;
  readonly why: string;
  readonly fix: string;
}

export interface BuildSettingsWire {
  readonly version: number;
  readonly items: readonly SettingItemWire[];
  readonly guides: readonly FailureGuideWire[];
}

export const SETTING_LEVEL_ORDER: readonly SettingLevel[] = ["critical", "recommended", "optional"];
export const SETTING_LEVEL_LABEL: Readonly<Record<SettingLevel, string>> = { critical: "Critical", recommended: "Recommended", optional: "Optional" };
export const SETTING_LEVEL_COLOR: Readonly<Record<SettingLevel, string>> = { critical: "red", recommended: "yellow", optional: "gray" };

export function unmetCriticalCount(settings: BuildSettingsWire | null): number {
  return settings ? (settings.items ?? []).filter((i) => i.level === "critical" && !i.met).length : 0;
}

/** First guide whose match text appears in the failure text; a guide with a stage only applies to that stage. */
export function guideForFailure(guides: readonly FailureGuideWire[], stage: string, text: string): FailureGuideWire | null {
  const haystack = text.toLowerCase();
  return guides.find((g) => (!g.stage || g.stage === stage) && haystack.includes(g.match.toLowerCase())) ?? null;
}

export const REASON_SEVERITY_COLOR: Readonly<Record<FailureReasonWire["severity"], string>> = {
  critical: "red", high: "orange", medium: "yellow", low: "gray", unknown: "gray"
};

export function reasonCounts(reasons: readonly FailureReasonWire[]): Readonly<Record<string, number>> {
  return reasons.reduce<Record<string, number>>((acc, r) => ({ ...acc, [r.severity]: (acc[r.severity] ?? 0) + 1 }), {});
}

/** Every reason from the failed stages of a run, in the order the server sent them (most severe first per stage). */
export function runFailureReasons(run: DeploymentRunModel): FailureReasonWire[] {
  return (run.stages ?? []).flatMap((s) => (s.status === "FAILED" || s.status === "BLOCKED" ? s.reasons ?? [] : []));
}

/** Build setting saved as a boolean; its options are on and off. */
export const SETTING_KEEP_IMAGES = "keep_images";
export const SETTING_ON = "on";
