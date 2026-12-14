import assert from "node:assert/strict";
import test from "node:test";
import {
  actionsFor, applyDetection, baseUrlProblem, commitAuthorOf, commitDateOf, EMPTY_CONNECTION_DRAFT,
  EMPTY_LOCAL_GIT_DRAFT, formatArtifactBytes, hasProblems, isSafeRelativeFilePath, isTerminal, isWorkflowRunActive,
  mergeById, parseWorkflowInputsText, removeDeadLetterById, runTimeline, selectProvider, validateBinding,
  validateCompare, validateConnection, validateLocalGitDraft, validateRepository, validateTrigger, validateWorkflowDispatch
} from "../controller/source-control-integration.controller";
import {
  CiRun, Connection, CONNECTION_STATES, DeadLetterItem, Provider, Workflow
} from "../models/source-control-integration.model";

const cloud: Provider = { type: "p-cloud", displayName: "Cloud", authSchemes: ["token"], capabilities: ["read", "webhook"], ciSystems: ["ci-a"], baseUrlTemplate: "https://cloud.example", selfHosted: false };
const own: Provider = { type: "p-own", displayName: "Own", authSchemes: ["token", "app"], capabilities: ["read"], ciSystems: [], baseUrlTemplate: "", selfHosted: true };
const providers = [cloud, own];
const secrets = ["team/git-token"];
const good = { name: "main", providerType: "p-cloud", authScheme: "token", baseUrl: "https://cloud.example", credentialRef: "team/git-token" };

test("a complete draft is valid", () => assert.equal(hasProblems(validateConnection(good, providers, secrets)), false));

test("an empty draft names every missing field", () => {
  const p = validateConnection(EMPTY_CONNECTION_DRAFT, providers, secrets);
  assert.deepEqual(Object.keys(p).sort(), ["baseUrl", "credentialRef", "name", "providerType"]);
});

test("a pasted token is not a known secret and is rejected", () => {
  const p = validateConnection({ ...good, credentialRef: "ghp_abcdefghijklmnop" }, providers, secrets);
  assert.match(p.credentialRef ?? "", /Tokens cannot be typed/);
});

test("unsupported auth scheme and provider are rejected", () => {
  assert.ok(validateConnection({ ...good, authScheme: "app" }, providers, secrets).authScheme);
  assert.ok(validateConnection({ ...good, providerType: "nope" }, providers, secrets).providerType);
});

test("base URL rules: https only, no userinfo, no query", () => {
  assert.equal(baseUrlProblem("https://git.example.com"), undefined);
  assert.ok(baseUrlProblem("http://git.example.com"));
  assert.ok(baseUrlProblem("https://u:p@git.example.com"));
  assert.ok(baseUrlProblem("https://git.example.com/?a=1"));
  assert.ok(baseUrlProblem("not a url"));
});

test("selecting a provider fills the host and only-choice scheme; self-hosted starts blank", () => {
  assert.deepEqual(selectProvider(EMPTY_CONNECTION_DRAFT, providers, "p-cloud"), { ...EMPTY_CONNECTION_DRAFT, providerType: "p-cloud", authScheme: "token", baseUrl: "https://cloud.example" });
  const s = selectProvider({ ...good, baseUrl: "https://old" }, providers, "p-own");
  assert.equal(s.baseUrl, "");
  assert.equal(s.authScheme, "");
  assert.equal(selectProvider(good, providers, "gone").providerType, "");
});

test("detection pre-fills a known provider and host, and ignores an unknown one", () => {
  const d = applyDetection(EMPTY_CONNECTION_DRAFT, providers, { providerType: "p-own", baseUrl: "https://git.corp", owner: "o", name: "n" });
  assert.equal(d.providerType, "p-own");
  assert.equal(d.baseUrl, "https://git.corp");
  assert.equal(applyDetection(EMPTY_CONNECTION_DRAFT, providers, { providerType: "zzz", baseUrl: "https://x", owner: "o", name: "n" }), EMPTY_CONNECTION_DRAFT);
});

const active = { publicId: "c1", state: "ACTIVE" } as Connection;

test("repository validation needs an active connection, clean names and offered purposes", () => {
  assert.equal(hasProblems(validateRepository({ connectionId: "c1", owner: "o", name: "n", purposes: ["read"] }, active, cloud)), false);
  assert.ok(validateRepository({ connectionId: "", owner: "o", name: "n", purposes: ["read"] }, undefined, undefined).connectionId);
  assert.ok(validateRepository({ connectionId: "c1", owner: "o", name: "n", purposes: ["read"] }, { ...active, state: "SUSPENDED" }, cloud).connectionId);
  assert.ok(validateRepository({ connectionId: "c1", owner: "a b", name: "x/y", purposes: [] }, active, cloud).owner);
  assert.ok(validateRepository({ connectionId: "c1", owner: "o", name: "x/y", purposes: ["read"] }, active, cloud).name);
  assert.ok(validateRepository({ connectionId: "c1", owner: "o", name: "n", purposes: [] }, active, cloud).purposes);
  assert.ok(validateRepository({ connectionId: "c1", owner: "o", name: "n", purposes: ["webhook"] }, active, own).purposes);
});

test("binding and trigger validation", () => {
  assert.equal(hasProblems(validateBinding({ ciSystem: "ci-a", pipelineRef: "build" }, ["ci-a"])), false);
  assert.equal(Object.keys(validateBinding({ ciSystem: "x", pipelineRef: " " }, ["ci-a"])).length, 2);
  assert.equal(Object.keys(validateTrigger({ ref: "", commitSha: "" })).length, 2);
  assert.equal(hasProblems(validateTrigger({ ref: "main", commitSha: "abc" })), false);
});

test("every connection state has an action list; revoked is terminal and suspended can resume", () => {
  for (const s of CONNECTION_STATES) assert.ok(Array.isArray(actionsFor({ ...active, state: s })));
  assert.deepEqual(actionsFor({ ...active, state: "REVOKED" }), []);
  assert.ok(actionsFor({ ...active, state: "SUSPENDED" }).includes("resume"));
  assert.ok(!actionsFor({ ...active, state: "SUSPENDED" }).includes("verify"));
});

test("timeline sorts history, appends the current state when missing, and terminal states are detected", () => {
  const run = { state: "RUNNING", updatedAt: "2026-01-01T00:00:09Z", history: [{ state: "RUNNING", at: "2026-01-01T00:00:05Z" }, { state: "QUEUED", at: "2026-01-01T00:00:01Z" }] } as unknown as CiRun;
  assert.deepEqual(runTimeline(run).map((s) => s.state), ["QUEUED", "RUNNING"]);
  const behind = { ...run, state: "SUCCEEDED" } as unknown as CiRun;
  assert.deepEqual(runTimeline(behind).map((s) => s.state), ["QUEUED", "RUNNING", "SUCCEEDED"]);
  assert.equal(isTerminal(behind), true);
  assert.equal(isTerminal(run), false);
});

test("mergeById replaces an item or appends a new one", () => {
  assert.deepEqual(mergeById([{ publicId: "a", v: 1 }], { publicId: "a", v: 2 }), [{ publicId: "a", v: 2 }]);
  assert.equal(mergeById([{ publicId: "a" }], { publicId: "b" }).length, 2);
});

test("compare validation rejects missing or identical refs", () => {
  assert.deepEqual(Object.keys(validateCompare("", "")).sort(), ["base", "head"]);
  assert.ok(validateCompare("main", "main").head);
  assert.equal(hasProblems(validateCompare("main", "feat/x")), false);
});

test("workflow dispatch validation rejects disabled workflows and parses key=value inputs", () => {
  const wfs: Workflow[] = [
    { workflowId: "9007199254740993", name: "Deploy", path: ".github/workflows/deploy.yml", state: "active" },
    { workflowId: "9007199254740998", name: "Old", path: ".github/workflows/old.yml", state: "disabled_manually" }
  ];
  assert.ok(validateWorkflowDispatch({ workflowId: "9007199254740998", ref: "main", inputsText: "" }, wfs).workflowId);
  assert.ok(validateWorkflowDispatch({ workflowId: "9007199254740993", ref: "", inputsText: "" }, wfs).ref);
  assert.equal(hasProblems(validateWorkflowDispatch({ workflowId: "9007199254740993", ref: "main", inputsText: "env=staging" }, wfs)), false);
  assert.deepEqual(parseWorkflowInputsText("env=staging\n#skip\nurl=https://a/b?x=1\n\n"), { env: "staging", url: "https://a/b?x=1" });
});

test("local git validation rejects traversal paths and direct writes to protected branches", () => {
  assert.equal(isSafeRelativeFilePath("app/config.yaml"), true);
  for (const bad of ["", "../escape", "a/../b", ".git/config", "/etc/passwd", "a\\b"]) {
    assert.equal(isSafeRelativeFilePath(bad), false, bad);
  }
  const protErr = validateLocalGitDraft({ ...EMPTY_LOCAL_GIT_DRAFT, operation: "commit", branch: "main", message: "bad", filePath: "a.txt" }, ["main"]);
  assert.ok(protErr.branch);
  const pathErr = validateLocalGitDraft({ ...EMPTY_LOCAL_GIT_DRAFT, operation: "commit", branch: "feat/a", message: "bad", filePath: "../x" }, ["main"]);
  assert.ok(pathErr.filePath);
  const okCommit = validateLocalGitDraft({ ...EMPTY_LOCAL_GIT_DRAFT, operation: "commit", branch: "feat/a", message: "ok", filePath: "src/app.ts" }, ["main"]);
  assert.equal(hasProblems(okCommit), false);
  assert.ok(validateLocalGitDraft({ ...EMPTY_LOCAL_GIT_DRAFT, operation: "push", branch: "main" }, ["main"]).branch);
  assert.deepEqual(Object.keys(validateLocalGitDraft({ ...EMPTY_LOCAL_GIT_DRAFT, operation: "compare" }, ["main"])).sort(), ["baseBranch", "headBranch"]);
});

test("workflow run activity, 64-bit byte formatting, commit fallbacks, and DLQ replay helper", () => {
  assert.equal(isWorkflowRunActive({ status: "in_progress" }), true);
  assert.equal(isWorkflowRunActive({ status: "completed" }), false);
  assert.equal(formatArtifactBytes("512"), "512 B");
  assert.equal(formatArtifactBytes("2048"), "2 KiB");
  assert.equal(formatArtifactBytes("9007199254740997"), "8589934592 MiB");
  assert.equal(commitAuthorOf({ sha: "1", message: "m", authorName: "alice" }), "alice");
  assert.equal(commitDateOf({ sha: "1", message: "m", authoredAt: "2026-01-01T00:00:00Z" }), "2026-01-01T00:00:00Z");
  const dlq: DeadLetterItem[] = [
    { id: "id-1", connectionId: "scn_1", repositoryId: "scr_1", deliveryId: "d1", eventType: "push", outcome: "accepted", attempts: 5, lastError: "err", receivedAt: "2026-01-01T00:00:00Z" }
  ];
  assert.equal(removeDeadLetterById(dlq, "id-1").length, 0);
});
