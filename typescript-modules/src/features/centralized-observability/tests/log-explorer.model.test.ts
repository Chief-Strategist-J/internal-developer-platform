import test from "node:test";
import assert from "node:assert/strict";
import { compare, differing, filterLines, subjects } from "../models/log-explorer.model";

const line = (service: string, level: string) => ({ timestamp: "2026-12-31T10:00:00Z", service, level, line: level });

test("filterLines filters across services and counts FATAL as an error", () => {
  const lines = [line("a", "FATAL"), line("b", "INFO")];
  assert.equal(filterLines(lines, [], ["ERROR"]).length, 1);
  assert.equal(filterLines(lines, ["b"], []).length, 1);
  assert.equal(filterLines(lines, [], []).length, 2);
});

test("subjects give each version the time until the next rollout", () => {
  const run = (digest: string, at: string) => ({ service_name: "a", environment: "dev", image_digest: digest, status: "READY", updated_at: at });
  const out = subjects([], [run("sha256:2", "2026-12-31T11:00:00.000Z"), run("sha256:1", "2026-12-31T10:00:00.000Z")], "2026-12-31T00:00:00.000Z", "2026-12-31T12:00:00.000Z");
  assert.deepEqual(out.map((s) => s.id.split("@").slice(0, 2).join("@")), ["a", "a@2", "a@1"]);
  assert.equal(out[2]?.to, "2026-12-31T11:00:00.000Z");
});

test("compare names the column with fewer errors", () => {
  const rows = compare([[line("a", "ERROR"), line("a", "ERROR")], [line("b", "INFO")]]);
  assert.equal(rows[1]?.values[1]?.note, "2 fewer");
  assert.equal(rows[1]?.values[0]?.lines.length, 2);
  assert.equal(differing(rows), 3);
});
