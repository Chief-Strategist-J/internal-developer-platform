import assert from "node:assert/strict";
import { test } from "node:test";
import { guideForFailure, unmetCriticalCount, type BuildSettingsWire, type FailureGuideWire } from "../models/deployment-orchestrator.model";

const guides: FailureGuideWire[] = [
  { match: "namespace must not be empty", stage: "image_gate", title: "no env", why: "w", fix: "f" },
  { match: "exit status", title: "docker", why: "w", fix: "f" }
];

test("guide matches the failing stage and text, case-insensitively", () => {
  assert.equal(guideForFailure(guides, "image_gate", "BLOCKED Namespace must not be empty")?.title, "no env");
  assert.equal(guideForFailure(guides, "build", "BLOCKED namespace must not be empty"), null);
  assert.equal(guideForFailure(guides, "build", "docker: exit status 1")?.title, "docker");
  assert.equal(guideForFailure(guides, "build", "something else"), null);
});

test("counts only unmet critical items", () => {
  const item = { key: "k", title: "t", group: "g", value: "", source: "unset", editable: false, why: "", fix: "" } as const;
  const settings: BuildSettingsWire = { version: 0, guides: [], items: [
    { ...item, level: "critical", met: false }, { ...item, level: "critical", met: true }, { ...item, level: "optional", met: false }
  ] };
  assert.equal(unmetCriticalCount(settings), 1);
  assert.equal(unmetCriticalCount(null), 0);
});

import { reasonCounts, runFailureReasons, type DeploymentRunModel } from "../models/deployment-orchestrator.model";

test("collects reasons only from failed stages and counts by severity", () => {
  const run = { stages: [
    { stage: "build", status: "PASSED", duration_ms: 1, reasons: [{ code: "x", severity: "low", title: "ignored" }] },
    { stage: "image_gate", status: "FAILED", duration_ms: 1, reasons: [
      { code: "CVE-1", severity: "critical", title: "a", fix: "f" }, { code: "CVE-2", severity: "critical", title: "b" }, { code: "CVE-3", severity: "low", title: "c" }
    ] }
  ] } as unknown as DeploymentRunModel;
  const reasons = runFailureReasons(run);
  assert.equal(reasons.length, 3);
  assert.deepEqual(reasonCounts(reasons), { critical: 2, low: 1 });
});
