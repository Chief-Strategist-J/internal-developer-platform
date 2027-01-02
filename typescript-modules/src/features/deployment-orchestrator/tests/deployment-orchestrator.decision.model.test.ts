import { test } from "node:test";
import assert from "node:assert/strict";
import { adoptSummary, decisionState, toDeadline, type DecisionRecordWire } from "../models/deployment-orchestrator.decision.model";

const record: DecisionRecordWire = {
  id: "dec_1", versionNo: 1, title: "Change", changeClass: "rollout", quorum: 2, deadline: "2027-01-02T00:00:00Z", status: "OPEN",
  voters: [], tally: { yes: 1, no: 1, abstain: 0 }, votingClosed: false, viewerEligible: true, version: 1,
};

test("a record is adoptable only with its quorum, before or after voting closes", () => {
  assert.equal(decisionState(record), "Voting open");
  assert.equal(decisionState({ ...record, votingClosed: true }), "Quorum not met");
  assert.equal(decisionState({ ...record, tally: { yes: 2, no: 0, abstain: 0 }, votingClosed: true }), "Adoptable");
  assert.equal(decisionState({ ...record, status: "ADOPTED" }), "Adopted");
});

test("the adopt summary states the version and the vote", () => {
  assert.match(adoptSummary(record), /adopted v1 with the 1–1–0 vote/);
});

test("an unfinished deadline is not sent", () => {
  assert.equal(toDeadline(""), "");
  assert.match(toDeadline("2027-01-02T10:00"), /Z$/);
});
