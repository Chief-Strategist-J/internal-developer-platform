import assert from "node:assert/strict";
import test from "node:test";
import { SourceControlIntegrationState } from "../state/source-control-integration.state";

test("SourceControlIntegrationState: initializes with clean default properties", () => {
  const state = new SourceControlIntegrationState();
  assert.deepEqual(state.providers, []);
  assert.deepEqual(state.connections, []);
  assert.deepEqual(state.repos, []);
  assert.deepEqual(state.localJobs, []);
  assert.deepEqual(state.dlqItems, []);
  assert.equal(state.selectedConn, "");
  assert.equal(state.selectedRepo, "");
  assert.equal(state.notice, null);
  assert.equal(state.isLoading, false);
});

test("SourceControlIntegrationState: reset clears all state fields back to initial", () => {
  const state = new SourceControlIntegrationState();
  state.selectedConn = "scn_1";
  state.selectedRepo = "scr_1";
  state.branch = "main";
  state.notice = { ok: true, text: "saved" };
  state.isLoading = true;
  state.hasError = true;
  state.errorMessage = "boom";
  state.lastTraceId = "trace-1";

  state.reset();

  assert.equal(state.selectedConn, "");
  assert.equal(state.selectedRepo, "");
  assert.equal(state.branch, "");
  assert.equal(state.notice, null);
  assert.equal(state.isLoading, false);
  assert.equal(state.hasError, false);
  assert.equal(state.errorMessage, null);
  assert.equal(state.lastTraceId, null);
});
