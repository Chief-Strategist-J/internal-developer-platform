import assert from "node:assert/strict";
import test from "node:test";
import { buildTriggerBody, canTriggerRollback, type RollbackTargetModel, type TriggerRollbackModel } from "../models/automated-rollback.model";

const form: TriggerRollbackModel = { serviceName: "s", rolloutId: "r", abortedSha: "a", targetSha: "b", mode: "CANARY_ABORT", reason: "why", newWritesReadableByOldVersion: false };
const preview = (canRollBack: boolean): RollbackTargetModel => ({ deployRunId: "d", serviceName: "s", environment: "e", current: null, target: null, canRollBack, reason: "" });

test("a chosen run sends only the run id", () => {
  const body = buildTriggerBody(form, "run1");
  assert.equal(body["deployRunId"], "run1");
  assert.equal("serviceName" in body, false);
});

test("manual entry sends the typed values", () => {
  assert.equal(buildTriggerBody(form, "")["abortedSha"], "a");
});

test("trigger is blocked when the preview says it cannot roll back", () => {
  assert.equal(canTriggerRollback(form, "run1", preview(false)), false);
  assert.equal(canTriggerRollback(form, "run1", null), false);
  assert.equal(canTriggerRollback(form, "run1", preview(true)), true);
  assert.equal(canTriggerRollback({ ...form, reason: "" }, "run1", preview(true)), false);
  assert.equal(canTriggerRollback(form, "", null), true);
});
