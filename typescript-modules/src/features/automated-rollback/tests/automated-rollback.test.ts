import { cell } from "../../../shared/utils.live";
import assert from "node:assert/strict";
import test from "node:test";
import { label, problem } from "../../../shared/utils.plain";
import forms from "../../../shared/create-forms.json";
import titles from "../../../shared/plain-titles.json";
import guides from "../../../shared/guides.json";
import { buildRequest } from "../../../shared/utils.actions";
import { choices, listPaths } from "../../../shared/utils.lookups";
import { rollbackProgress } from "../models/automated-rollback.progress";
import { rowsOf } from "../../../shared/utils.live";
import { AutomatedRollbackHttpAdapter } from "../adapter/automated-rollback.adapter";
import { ROLLBACK_SETTINGS } from "../models/automated-rollback.settings";
import { changedSettings } from "../../../shared/utils.settings";

test("a filled form becomes a request", () => {
  const fields = [{ name: "id", type: "string", required: true, inPath: true }, { name: "note", type: "string", required: false }, { name: "dry", type: "boolean", required: false }];
  assert.deepEqual(buildRequest("/v1/flows/{id}:approve", fields, { id: "a/b", note: "" }), { url: "/v1/flows/a%2Fb:approve", body: { dry: false } });
});

test("people read everyday words: every action has a title, fields and errors are plain", () => {
  assert.deepEqual(Object.keys(forms).filter((path) => !(path in titles)), []);
  assert.deepEqual([label("tenantId"), label("image_digest"), label("createdAt")], ["Tenant ID", "Version fingerprint", "Created at"]);
  assert.match(problem(403), /permission/);
  const targets = Object.values(guides).flat().flatMap((task) => task.steps.map((s) => s[1] ?? ""));
  assert.deepEqual(targets.filter((t) => t.startsWith("/") && !(t in forms)), []);
});

test("server codes show as normal text, names stay as saved", () => {
  assert.equal(cell("ROLLED_BACK"), "Old version is back for all users");
  assert.equal(cell("CANARY_ABORT", "mode"), "New version stopped while only a few users had it");
  assert.equal(cell(5000, "budgetUsd"), "$5,000");
  assert.equal(cell("ACTIVE", "status"), "Active");
  assert.equal(cell("experimental", "lifecycle"), "Experimental");
  assert.equal(cell("payments-api", "name"), "payments-api");
  assert.equal(cell(false, "active"), "No");
});

test("form fields offer saved records to pick from", () => {
  const lists = { "/api/v1/services": [{ id: "svc-1", name: "Online shop" }], "/v1/flows": [{ id: "flow-9" }], "/api/v1/reconciliations": [{ targetRevision: "v2" }] };
  assert.deepEqual(choices({ name: "appName", type: "string", required: true }, "/api/v1/reconciliations", lists, ["Online shop"]), ["Online shop"]);
  assert.deepEqual(choices({ name: "targetRevision", type: "string", required: true }, "/api/v1/reconciliations", lists, ["main"]), ["v2", "main"]);
  assert.deepEqual(choices({ name: "id", type: "string", required: true, inPath: true }, "/v1/flows/{id}:approve", lists, []), ["flow-9"]);
  assert.deepEqual(listPaths("/v1/flows/{id}:approve", [{ name: "id", type: "string", required: true, inPath: true }]), ["/v1/flows"]);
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
