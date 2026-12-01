import assert from "node:assert/strict";
import test from "node:test";
import { DeploymentOrchestratorState } from "../state/deployment-orchestrator.state";

test("DeploymentOrchestratorState: reset clears runs and activeRun", () => {
  const state = new DeploymentOrchestratorState();
  state.isLoading = true;
  state.hasError = true;
  state.reset();
  assert.deepEqual(state.runs, []);
  assert.equal(state.activeRun, null);
  assert.equal(state.isLoading, false);
  assert.equal(state.hasError, false);
});
