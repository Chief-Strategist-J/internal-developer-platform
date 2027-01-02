import assert from "node:assert/strict";
import test from "node:test";
import { EMPTY_FORM, blockers, buildMode, matchingTrust, runBody } from "../models/quick-deploy.model";

const build = { defaultMode: "ci", options: [{ mode: "server", available: true }, { mode: "ci", available: false, reason: "off" }] };
const form = { ...EMPTY_FORM, repositoryId: "r", branch: "main", commitSha: "c", serviceName: "api", environment: "dev", namespace: "dev" };
const service = { name: "api", kind: "dockerfile", dockerfilePath: "Dockerfile", contextDir: ".", buildTarget: "", composeFile: "", buildable: true };

test("build mode falls back to an available platform build", () => {
  assert.equal(buildMode(build).mode, "server");
  assert.equal(buildMode(null).mode, "");
});

test("blockers are empty for a complete selection", () => {
  assert.deepEqual(blockers(form, service, build), []);
});

test("run body sends no port, plan or provenance the user did not choose", () => {
  const body = runBody("t", form, service, "server", undefined);
  assert.equal("port" in body || "strategy_id" in body || "repository_owner" in body, false);
});

test("an approved trust wins over a pending one", () => {
  const trust = { id: "1", serviceName: "api", environment: "dev", repositoryId: "r", status: "PENDING_APPROVAL", version: 1 };
  assert.equal(matchingTrust([trust, { ...trust, id: "2", status: "APPROVED" }], form)?.id, "2");
});

test("run body carries the cluster the user picked", () => {
  assert.equal((runBody("t", { ...form, clusterId: "c1" }, service, "server", undefined) as Record<string, unknown>)["cluster_id"], "c1");
});
