import assert from "node:assert/strict";
import test from "node:test";
import { LOCAL_BUILD_LABEL, buildModeChoices, buildModeUnavailableReason, initialBuildMode, type BuildOptionsWire } from "../models/deployment-orchestrator.model";

const SERVER_OFF_REASON = "Server build is switched off.";
const off: BuildOptionsWire = {
  defaultMode: "",
  options: [{ mode: "server", available: false, reason: SERVER_OFF_REASON }, { mode: "ci", available: false, reason: "CI needs a registry." }]
};
const localHost: BuildOptionsWire = {
  defaultMode: "server",
  options: [{ mode: "server", available: true, target: "local-host" }, { mode: "ci", available: false, reason: "CI needs a registry." }]
};

test("without build options the static choices are unchanged", () => {
  const choices = buildModeChoices(null);
  assert.equal(choices.find((c) => c.value === "server")?.disabled, false);
  assert.equal(buildModeUnavailableReason(null, "server"), "");
});

test("an unavailable mode is disabled, labelled and carries the server reason", () => {
  const server = buildModeChoices(off).find((c) => c.value === "server");
  assert.equal(server?.disabled, true);
  assert.match(server?.label ?? "", /not available/);
  assert.equal(buildModeUnavailableReason(off, "server"), SERVER_OFF_REASON);
});

test("the host executor shows as a local build and becomes the default", () => {
  const server = buildModeChoices(localHost).find((c) => c.value === "server");
  assert.equal(server?.label, LOCAL_BUILD_LABEL);
  assert.equal(server?.disabled, false);
  assert.equal(initialBuildMode(localHost), "server");
  assert.equal(buildModeUnavailableReason(localHost, "server"), "");
});

test("the local idp CLI choice stays disabled whatever the server says", () => {
  assert.equal(buildModeChoices(localHost).find((c) => c.value === "local")?.disabled, true);
});

test("a long build log is summarised by its last line", async () => {
  const { stageSummary, STAGE_SUMMARY_MAX } = await import("../models/deployment-orchestrator.model");
  assert.equal(stageSummary("step 1\nstep 2\nERROR: no space left\n"), "ERROR: no space left");
  assert.ok(stageSummary("x".repeat(STAGE_SUMMARY_MAX * 2)).length <= STAGE_SUMMARY_MAX + 3);
});
