import assert from "node:assert/strict";
import { test } from "node:test";
import { blockerSummary, chosenTransfers, ownedRows, unassigned } from "../ui/offboarding.model";

const rows = ownedRows([
  { key: "services", recorded: true, items: [{ id: "a", name: "web" }, { id: "b", name: "api" }] },
  { key: "servers", recorded: false, items: [] }
]);

test("every owned item blocks until it has a receiver", () => {
  assert.equal(blockerSummary(unassigned(rows, {})), "2 blockers left");
  const picked = { "services/a": "u1" };
  assert.equal(blockerSummary(unassigned(rows, picked)), "1 blocker left");
  assert.deepEqual(chosenTransfers(rows, picked), [{ category: "services", assetId: "a", receiverId: "u1" }]);
  assert.equal(blockerSummary(unassigned(rows, { ...picked, "services/b": "u1" })), "No blockers");
});
