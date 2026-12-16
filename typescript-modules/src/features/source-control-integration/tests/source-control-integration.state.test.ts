import assert from "node:assert/strict";
import test from "node:test";
import { ScmError } from "../models/source-control-integration.model";
import {
  clearBranchAndCommitState, clearCommitDetailState, clearRepositoryScopedState, clearWorkflowRunDetailState,
  noticeFromScmError, SourceControlIntegrationState
} from "../state/source-control-integration.state";

test("SourceControlIntegrationState: initializes with clean default properties", () => {
  const state = new SourceControlIntegrationState();
  assert.equal(state.activeTab, "overview");
  assert.deepEqual(state.providers, []);
  assert.deepEqual(state.connections, []);
  assert.deepEqual(state.repos, []);
  assert.deepEqual(state.localJobs, []);
  assert.deepEqual(state.dlqItems, []);
  assert.equal(state.selectedConn, "");
  assert.equal(state.selectedRepo, "");
  assert.equal(state.notice, null);
  assert.equal(state.isLoading, false);
  assert.equal(state.loading.bootstrap, false);
});

test("SourceControlIntegrationState: reset and scoped clear helpers reset deterministically", () => {
  const state = new SourceControlIntegrationState();
  state.activeTab = "actions";
  state.selectedConn = "scn_1";
  state.selectedRepo = "scr_1";
  state.branch = "main";
  state.selectedSha = "sha123";
  state.selectedRunId = "9001";
  state.commitsHasMore = true;
  state.notice = { ok: true, text: "saved" };
  state.loading.commits = true;
  state.isLoading = true;
  state.hasError = true;
  state.errorMessage = "boom";
  state.lastTraceId = "trace-1";

  clearCommitDetailState(state);
  assert.equal(state.selectedSha, "");

  clearBranchAndCommitState(state);
  assert.equal(state.branch, "");
  assert.equal(state.commitsHasMore, false);

  clearWorkflowRunDetailState(state);
  assert.equal(state.selectedRunId, "");

  clearRepositoryScopedState(state);
  assert.deepEqual(state.branches, []);
  assert.deepEqual(state.workflowRuns, []);

  state.reset();
  assert.equal(state.activeTab, "overview");
  assert.equal(state.selectedConn, "");
  assert.equal(state.selectedRepo, "");
  assert.equal(state.notice, null);
  assert.equal(state.loading.commits, false);
  assert.equal(state.isLoading, false);
  assert.equal(state.hasError, false);
  assert.equal(state.errorMessage, null);
  assert.equal(state.lastTraceId, null);
});

test("noticeFromScmError preserves reloadTarget for 412/428 and trace metadata", () => {
  const err412 = new ScmError("Conflict", "precondition_failed", 412, "PRECONDITION_FAILED", false, "tr-1", null, []);
  const notice = noticeFromScmError(err412, "connection");
  assert.equal(notice.ok, false);
  assert.equal(notice.reloadTarget, "connection");
  assert.equal(notice.traceId, "tr-1");
});
