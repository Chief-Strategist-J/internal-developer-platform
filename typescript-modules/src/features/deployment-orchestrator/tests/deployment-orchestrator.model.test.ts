import assert from "node:assert/strict";
import test from "node:test";
import { NO_SOURCE, POLL_INTERVAL_MS, POLL_MAX_BACKOFF_MS, POLL_MAX_CONSECUTIVE_ERRORS, POLL_MAX_RUN_MS, pollDecision, buildRequestProblem, buildSourcePayload, isCiDispatchFailure, isScanSkipped, isStageRunning, isTerminalRunStatus, dockerfileDetailEntries, filterServices, formatDurationMs, isComposeProblem, nextPollDelayMs, prefillFromDockerfile, repositoryLinkUrl, runDetailEntries, runElapsedMs, serviceCountNote, serviceKey, serviceSummaryLines, shouldContinuePolling, sourceFieldsFromService, type DeploymentRunModel, type ServiceInput } from "../models/deployment-orchestrator.model";

test("buildSourcePayload: empty without a source and default build mode", () => {
  assert.deepEqual(buildSourcePayload(NO_SOURCE, "local"), {});
});

test("buildSourcePayload: includes repo, dockerfile and build mode only when set", () => {
  const src = { ...NO_SOURCE, repositoryId: "r1", owner: "o", name: "n", ref: "main", commitSha: "abc", dockerfilePath: "svc/Dockerfile" };
  assert.deepEqual(buildSourcePayload(src, "local"), { repository_id: "r1", repository_owner: "o", repository_name: "n", ref: "main", commit_sha: "abc", dockerfile_path: "svc/Dockerfile" });
  assert.equal(buildSourcePayload(src, "ci").build_mode, "ci");
});

test("buildSourcePayload: platform builds add context, target and compose fields only when set", () => {
  const src = { ...NO_SOURCE, repositoryId: "r1", commitSha: "abc", dockerfilePath: "svc/Dockerfile", contextDir: "svc", buildTarget: "prod", composeFile: "compose.yaml", composeService: "api" };
  assert.deepEqual(buildSourcePayload(src, "server"), { repository_id: "r1", ref: "", commit_sha: "abc", dockerfile_path: "svc/Dockerfile", context_dir: "svc", build_target: "prod", compose_file: "compose.yaml", compose_service: "api", build_mode: "server" });
  const plain = buildSourcePayload({ ...NO_SOURCE, repositoryId: "r1" }, "server");
  assert.equal("compose_file" in plain, false);
  assert.equal("context_dir" in buildSourcePayload(src, "local"), false);
});

test("buildSourcePayload: server and ci never send provenance fields the backend derives or refuses", () => {
  const src = { ...NO_SOURCE, repositoryId: "r1", owner: "o", name: "n", ref: "main", commitSha: "a".repeat(40), dockerfilePath: "svc/Dockerfile", contextDir: "svc" };
  const forbidden = ["repository_owner", "repository_name", "repository_url", "commit_message", "commit_author", "build_duration_ms"];
  for (const mode of ["server", "ci"] as const) {
    const payload = buildSourcePayload(src, mode);
    for (const key of forbidden) assert.equal(key in payload, false, `${mode} must not send ${key}`);
    assert.equal(payload.repository_id, "r1");
    assert.equal(payload.commit_sha, "a".repeat(40));
    assert.equal(payload.build_mode, mode);
  }
  const local = buildSourcePayload(src, "local");
  assert.equal(local.repository_owner, "o");
  assert.equal(local.repository_name, "n");
});

const svc = (over: Partial<ServiceInput>): ServiceInput => ({
  name: "api", kind: "compose", composeFile: "compose.yaml", dockerfilePath: "api/Dockerfile", contextDir: "api", buildTarget: "", image: "", ports: [8080],
  dependsOn: [], profiles: [], buildable: true, warnings: [], ...over
});

test("filterServices matches name, path, compose file and image, case-insensitively", () => {
  const list = [svc({}), svc({ name: "db", kind: "image", dockerfilePath: "", contextDir: "db", composeFile: "compose.yaml", image: "postgres:16", buildable: false })];
  assert.equal(filterServices(list, "").length, 2);
  assert.deepEqual(filterServices(list, "API").map((s) => s.name), ["api"]);
  assert.deepEqual(filterServices(list, "postgres").map((s) => s.name), ["db"]);
  assert.equal(filterServices(list, "nomatch").length, 0);
});

test("service helpers: key, summary lines, selection fields, compose problems, count note", () => {
  const s = svc({ dependsOn: ["db"], warnings: ["also defined in other.yaml"] });
  assert.equal(serviceKey(s), "compose.yaml|api/Dockerfile|api");
  const lines = serviceSummaryLines(s);
  assert.deepEqual(lines.find(([l]) => l === "Dockerfile"), ["Dockerfile", "api/Dockerfile (Dockerfile)"]);
  assert.deepEqual(lines.find(([l]) => l === "Depends on"), ["Depends on", "db"]);
  assert.ok(!lines.some(([l]) => l === "Image"));
  assert.deepEqual(sourceFieldsFromService(s), { dockerfilePath: "api/Dockerfile", dockerfileName: "Dockerfile", suggestedServiceName: "api", detectedPorts: [8080], contextDir: "api", buildTarget: "", composeFile: "compose.yaml", composeService: "api" });
  assert.equal(isComposeProblem(svc({ buildable: false, warnings: ["invalid compose YAML"] })), true);
  assert.equal(isComposeProblem(s), false);
  assert.equal(serviceCountNote(1), "");
  assert.match(serviceCountNote(2), /^2 services found/);
});

test("run statuses: only READY, BLOCKED and FAILED are terminal", () => {
  for (const status of ["READY", "BLOCKED", "FAILED"]) assert.equal(isTerminalRunStatus(status), true);
  for (const status of ["PENDING", "CHECKING_GATES", "PROVISIONING", "DEPLOYING", "ROLLED_BACK"]) assert.equal(isTerminalRunStatus(status), false);
});

test("buildRequestProblem: platform builds need a full sha, a Dockerfile and, for CI, a branch", () => {
  const sha = "a".repeat(40);
  assert.equal(buildRequestProblem({ commitSha: "abc", dockerfilePath: "d", ref: "main" }, "local"), "");
  assert.equal(buildRequestProblem({ commitSha: "abc", dockerfilePath: "d", ref: "main" }, "server"), "commit");
  assert.equal(buildRequestProblem({ commitSha: sha, dockerfilePath: "", ref: "main" }, "server"), "dockerfile");
  assert.equal(buildRequestProblem({ commitSha: sha, dockerfilePath: "d", ref: "" }, "ci"), "branch");
  assert.equal(buildRequestProblem({ commitSha: sha, dockerfilePath: "d", ref: "" }, "server"), "");
});

test("stage helpers: ci dispatch failure, scan skipped, running", () => {
  const stages = [{ stage: "ci_dispatch", status: "FAILED", duration_ms: 1 }];
  assert.equal(isCiDispatchFailure({ build_mode: "ci", stages }), true);
  assert.equal(isCiDispatchFailure({ build_mode: "server", stages }), false);
  assert.equal(isScanSkipped({ stage: "image_gate", message: "scan skipped by policy" }), true);
  assert.equal(isScanSkipped({ stage: "build", message: "skipped" }), false);
  assert.equal(isStageRunning({ status: "running" }), true);
});

test("polling: stops on terminal status or too many errors, backs off and caps", () => {
  assert.equal(shouldContinuePolling({ status: "IN_PROGRESS" }, 0), true);
  assert.equal(shouldContinuePolling({ status: "ready" }, 0), false);
  assert.equal(shouldContinuePolling({ status: "PENDING" }, POLL_MAX_CONSECUTIVE_ERRORS), false);
  assert.equal(nextPollDelayMs(0), POLL_INTERVAL_MS);
  assert.equal(nextPollDelayMs(1), POLL_INTERVAL_MS * 2);
  assert.equal(nextPollDelayMs(50), POLL_MAX_BACKOFF_MS);
});

const run = (over: Partial<DeploymentRunModel>): DeploymentRunModel => ({
  id: "run-1", tenant_id: "t", service_name: "svc", namespace: "ns", environment: "env", image_repository: "repo", image_digest: "dig",
  port: 1, replicas: 1, strategy: "rolling", status: "READY", stages: [], created_at: "2026-01-01T00:00:00Z", updated_at: "2026-01-01T00:01:05Z", ...over
});

test("runDetailEntries: shows only present fields and prefers owner/name", () => {
  const labels = (r: DeploymentRunModel) => runDetailEntries(r).map(([l]) => l);
  assert.ok(!labels(run({})).includes("Repository"));
  const entries = runDetailEntries(run({ repository_id: "id1", repository_owner: "o", repository_name: "n", commit_sha: "0123456789abcdef" }));
  assert.deepEqual(entries.find(([l]) => l === "Repository"), ["Repository", "o/n"]);
  assert.deepEqual(entries.find(([l]) => l === "Commit"), ["Commit", "01234567"]);
});

test("repositoryLinkUrl: links only when the path is /owner/name", () => {
  const base = { repository_owner: "o", repository_name: "n" };
  assert.equal(repositoryLinkUrl({ ...base, repository_url: "https://host.test/o/n" }), "https://host.test/o/n");
  assert.equal(repositoryLinkUrl({ ...base, repository_url: "https://host.test/o/n/" }), "https://host.test/o/n");
  assert.equal(repositoryLinkUrl({ ...base, repository_url: "https://host.test/other/n" }), undefined);
  assert.equal(repositoryLinkUrl({ ...base, repository_url: "javascript:alert(1)" }), undefined);
  assert.equal(repositoryLinkUrl({ ...base, repository_url: "not a url" }), undefined);
  assert.equal(repositoryLinkUrl({ repository_url: "https://host.test/o/n" }), undefined);
});

test("formatDurationMs and runElapsedMs", () => {
  assert.equal(formatDurationMs(250), "250 ms");
  assert.equal(formatDurationMs(65000), "1 min 5 s");
  assert.equal(runElapsedMs(run({})), 65000);
  assert.equal(runElapsedMs(run({ updated_at: "bad" })), undefined);
});

test("prefillFromDockerfile: fills only empty fields from real detection", () => {
  const detected = { suggestedServiceName: "api", detectedPorts: [8080, 9090] };
  assert.deepEqual(prefillFromDockerfile({ serviceName: "", port: "" }, detected), { serviceName: "api", port: 8080 });
  assert.deepEqual(prefillFromDockerfile({ serviceName: "mine", port: 3000 }, detected), {});
  assert.deepEqual(prefillFromDockerfile({ serviceName: "", port: "" }, { suggestedServiceName: "", detectedPorts: [] }), {});
});

test("dockerfileDetailEntries: shows only fields with a value", () => {
  const entries = dockerfileDetailEntries({ path: "Dockerfile", contextDir: ".", fileName: "Dockerfile", suggestedServiceName: "", stages: 2, baseImages: ["a", "b"], exposedPorts: [], entrypoint: "", cmd: "run", user: "", workdir: "" });
  assert.deepEqual(entries.map(([l]) => l), ["File name", "Folder", "Stages", "Base images", "Command"]);
  assert.deepEqual(entries.find(([l]) => l === "Folder"), ["Folder", "repository root"]);
});

import { rollbackReasonError } from "../models/deployment-orchestrator.model";

test("deployment rollback reason rules", () => {
  assert.equal(rollbackReasonError(" "), "required");
  assert.equal(rollbackReasonError("a\nb"), "multiline");
  assert.equal(rollbackReasonError("x".repeat(513)), "tooLong");
  assert.equal(rollbackReasonError("ok"), "");
});

test("pollDecision: terminal, errors, ceiling and hidden tab", () => {
  const base = { status: "IN_PROGRESS", consecutiveErrors: 0, watchedMs: 0, hidden: false };
  assert.equal(pollDecision(base), "poll");
  assert.equal(pollDecision({ ...base, hidden: true }), "pause-hidden");
  assert.equal(pollDecision({ ...base, status: "READY", hidden: true }), "done");
  assert.equal(pollDecision({ ...base, consecutiveErrors: POLL_MAX_CONSECUTIVE_ERRORS }), "errors");
  assert.equal(pollDecision({ ...base, watchedMs: POLL_MAX_RUN_MS - 1 }), "poll");
  assert.equal(pollDecision({ ...base, watchedMs: POLL_MAX_RUN_MS }), "ceiling");
});
