import assert from "node:assert/strict";
import test from "node:test";
import { diagramsIn } from "../../../shared/utils.diagrams";
import { rollbackProgress } from "../models/automated-rollback.progress";
import { rowsOf } from "../../../shared/utils.live";
import { AutomatedRollbackHttpAdapter } from "../adapter/automated-rollback.adapter";
import { ROLLBACK_SETTINGS } from "../models/automated-rollback.settings";
import { ROLLBACK_NODES, ROLLBACK_STEPS } from "../ui/automated-rollback.flow";
import { changedSettings } from "../../../shared/utils.settings";

test("every flow step references real nodes and settings", () => {
  const nodes = new Set(ROLLBACK_NODES.map((n) => n.id));
  const keys = new Set(ROLLBACK_SETTINGS.map((s) => s.key));
  for (const step of ROLLBACK_STEPS) {
    for (const key of step.settings) assert.ok(keys.has(key), `${step.name}: unknown setting ${key}`);
    for (const id of [...step.edges.flatMap((e) => [e.from, e.to]), ...Object.keys(step.tones), ...Object.keys(step.tags)]) assert.ok(nodes.has(id), `${step.name}: unknown node ${id}`);
  }
});

test("only edited settings are sent, with API types", () => {
  assert.deepEqual(changedSettings(ROLLBACK_SETTINGS, { err_delta: "0.02", slo_segments: "region, zone", first_deploy_approver_role: "sre", lat_ratio: " " }),
    { err_delta: 0.02, slo_segments: ["region", "zone"], first_deploy_approver_role: "sre" });
});

test("saving settings sends If-Match and an idempotency key, and explains a stale version", async () => {
  const original = globalThis.fetch;
  let headers: Record<string, string> = {};
  globalThis.fetch = (async (_url: unknown, init: RequestInit) => {
    headers = init.headers as Record<string, string>;
    return new Response(JSON.stringify({ detail: "stale" }), { status: 412 });
  }) as typeof fetch;
  try {
    const res = await new AutomatedRollbackHttpAdapter("").saveSettings("t", 3, { err_delta: 0.02 });
    assert.equal(headers["If-Match"], '"3"');
    assert.ok(headers["Idempotency-Key"]);
    assert.equal(res.success, false);
    assert.match(res.error?.message ?? "", /Reload/);
  } finally {
    globalThis.fetch = original;
  }
});

test("live data accepts lists, paged results, settings and single records", () => {
  assert.deepEqual(rowsOf([{ a: 1 }]), [{ a: 1 }]);
  assert.deepEqual(rowsOf({ items: [{ a: 1 }], total: 1 }), [{ a: 1 }]);
  assert.deepEqual(rowsOf({ settings: { err_delta: { value: 0.01, source: "platform" } }, version: 0 }), [{ setting: "err_delta", value: 0.01, source: "platform" }]);
  assert.deepEqual(rowsOf({ status: "ok" }), [{ field: "status", value: "ok" }]);
  assert.deepEqual(rowsOf(null), []);
});

test("rollback status maps to done, current and remaining steps", () => {
  assert.deepEqual(rollbackProgress({ status: "ABORTING" }), { requested: "done", traffic: "now", scaled: "todo", revert: "todo", synced: "todo", unfreeze: "todo" });
  assert.equal(rollbackProgress({ status: "REVERT_PR_OPENED" }).synced, "now");
  assert.equal(rollbackProgress({ status: "ROLLED_BACK" }).synced, "done");
  assert.equal(rollbackProgress({ status: "FAILED" }).traffic, "failed");
  assert.equal(rollbackProgress({ status: "FAILED", revertPrUrl: "https://x" }).synced, "failed");
});

test("doc diagrams become clickable flow steps", () => {
  const [seq] = diagramsIn("## 1. Abort\n```mermaid\nsequenceDiagram\n participant A as API\n participant D as Postgres\n A->>D: save\n alt stale\n D-->>A: 412\n end\n```");
  assert.equal(seq?.title, "Abort");
  assert.deepEqual(seq?.nodes.map((n) => n.label), ["API", "Postgres"]);
  assert.deepEqual(seq?.steps.map((s) => [s.title, s.keyIdea]), [["save", undefined], ["412", "Only if stale"]]);
  const [chart] = diagramsIn('```mermaid\nflowchart TD\n A["Start"] -->|ok| B{Check} --> C[(Store)]\n```');
  assert.deepEqual(chart?.nodes.map((n) => n.label), ["Start", "Check", "Store"]);
  assert.equal(chart?.steps.length, 2);
});
