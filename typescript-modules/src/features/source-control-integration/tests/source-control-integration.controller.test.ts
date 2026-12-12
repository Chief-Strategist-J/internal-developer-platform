import assert from "node:assert/strict";
import test from "node:test";
import {
  actionsFor, applyDetection, baseUrlProblem, EMPTY_CONNECTION_DRAFT, hasProblems, isTerminal, mergeById, runTimeline,
  selectProvider, validateBinding, validateConnection, validateRepository, validateTrigger
} from "../controller/source-control-integration.controller";
import { CiRun, Connection, CONNECTION_STATES, Provider } from "../models/source-control-integration.model";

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
