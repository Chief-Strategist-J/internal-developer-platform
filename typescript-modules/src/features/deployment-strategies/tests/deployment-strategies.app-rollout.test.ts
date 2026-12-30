import { rolloutErrorMessage } from "../models/deployment-strategies.messages";
import { buildAuthHeaders } from "../adapter/deployment-strategies.adapter";
import assert from "node:assert/strict";
import test from "node:test";
import { ACTION_STATES, canSetTraffic, splitFor } from "../models/deployment-strategies.app-rollout";

test("traffic split always sums to 100 and finished rollouts take no action", () => {
  assert.equal(splitFor(10).reduce((sum, d) => sum + d.weight, 0), 100);
  assert.equal(canSetTraffic("COMPLETED"), false);
  assert.ok(Object.values(ACTION_STATES).every((states) => !states.includes("COMPLETED") && !states.includes("ABORTED")));
});

test("errors map to message keys and auth headers do not forge traceparent", () => {
  assert.match(rolloutErrorMessage(412, "t1"), /Reload and try again\. \(trace t1\)$/);
  assert.equal(rolloutErrorMessage(599), "The request failed.");
  assert.equal(buildAuthHeaders("x.y.z").traceparent, undefined);
});
