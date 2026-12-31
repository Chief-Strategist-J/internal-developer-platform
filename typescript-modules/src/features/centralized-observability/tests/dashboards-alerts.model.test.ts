import test from "node:test";
import assert from "node:assert/strict";
import {
  buildAlertRuleDeletePath,
  buildDashboardDeletePath,
  extractDashboardETag,
  missingAlertRuleFields,
  parseJsonObject,
  quoteETag,
  validateAlertRuleRequest,
  validateDashboardRequest
} from "../models/dashboards-alerts.model";
import {
  deleteAlertRule,
  deleteDashboard,
  getAlertRule,
  getDashboard,
  patchAlertRule,
  patchDashboard,
  planAlertRuleDelete,
  planDashboardDelete,
  validateAlertRule,
  validateDashboard
} from "../adapter/dashboards-alerts.adapter";

type Recorded = { url: string; init: RequestInit | undefined };

test("ETag and delete-plan path helpers behave accurately", () => {
  assert.equal(quoteETag(3), '"3"');
  assert.equal(quoteETag('"abc123"'), '"abc123"');
  assert.equal(extractDashboardETag({ contentType: "application/json", body: { meta: { version: 5 } } }), '"5"');
  assert.equal(buildDashboardDeletePath("dash/1", "plan 2"), "/api/v1/dashboards/dash%2F1?planId=plan%202");
  assert.equal(buildAlertRuleDeletePath("rule/1", "plan-9"), "/api/v1/alerts/rules/rule%2F1?planId=plan-9");
});

test("dashboard and alert rule validators check required fields and JSON objects", () => {
  assert.equal(validateDashboardRequest({ dashboard: {}, folderUid: "", message: "" }), "dashboard.title is required.");
  assert.equal(validateDashboardRequest({ dashboard: { title: "CPU" }, folderUid: "", message: "" }), null);
  assert.equal(missingAlertRuleFields({ title: "High CPU" }).length, 8);
  assert.ok(validateAlertRuleRequest({ rule: { title: "High CPU" } })?.includes("ruleGroup"));
  assert.equal(parseJsonObject("[]").ok, false);
  assert.equal(parseJsonObject('{"a":1}').ok, true);
});

test("dashboards adapter wires ETag, :validate, and two-step delete-plan -> ?planId=", async () => {
  const calls: Recorded[] = [];
  const fetcher: typeof fetch = async (input, init) => {
    const url = String(input);
    calls.push({ url, init });
    if (init?.method === "DELETE") return new Response(null, { status: 204 });
    if (url.endsWith("/delete-plan")) return new Response(JSON.stringify({ data: { id: "plan-d1", spec: { target: "grafana_dashboard/d1", etag: '"5"' }, status: {}, version: 1, createdAt: "", updatedAt: "" } }), { status: 200 });
    if (url.endsWith(":validate")) return new Response(JSON.stringify({ data: { valid: true } }), { status: 200 });
    return new Response(JSON.stringify({ data: { contentType: "application/json", body: { meta: { version: 5 }, dashboard: { title: "CPU" } } } }), { status: 200 });
  };

  const loaded = await getDashboard("http://api", "tok", "d1", fetcher);
  assert.equal(loaded.etag, '"5"');
  await validateDashboard("http://api", "tok", { dashboard: { title: "CPU" }, folderUid: "", message: "" }, fetcher);
  await patchDashboard("http://api", "tok", "d1", loaded.etag!, { dashboard: { title: "CPU v2" }, folderUid: "", message: "upd" }, fetcher);
  const plan = await planDashboardDelete("http://api", "tok", "d1", fetcher);
  await deleteDashboard("http://api", "tok", "d1", plan.id, fetcher);

  assert.equal(calls[1]?.url, "http://api/api/v1/dashboards:validate");
  assert.equal((calls[2]?.init?.headers as Record<string, string>)["If-Match"], '"5"');
  assert.ok((calls[2]?.init?.headers as Record<string, string>)["Idempotency-Key"]);
  assert.equal(calls[3]?.url, "http://api/api/v1/dashboards/d1/delete-plan");
  assert.equal(calls[4]?.url, "http://api/api/v1/dashboards/d1?planId=plan-d1");
  assert.equal(calls[4]?.init?.method, "DELETE");
  assert.ok((calls[4]?.init?.headers as Record<string, string>)["Idempotency-Key"]);
});

test("alert rules adapter captures ETag response header and executes two-step delete-plan", async () => {
  const calls: Recorded[] = [];
  const fetcher: typeof fetch = async (input, init) => {
    const url = String(input);
    calls.push({ url, init });
    if (init?.method === "DELETE") return new Response(null, { status: 204 });
    if (url.endsWith("/delete-plan")) return new Response(JSON.stringify({ data: { id: "plan-r1", spec: { target: "grafana_alert_rule/r1", etag: '"deadbeef"' }, status: {}, version: 1, createdAt: "", updatedAt: "" } }), { status: 200 });
    if (url.endsWith(":validate")) return new Response(JSON.stringify({ data: { valid: true } }), { status: 200 });
    return new Response(JSON.stringify({ data: { uid: "r1", title: "Rule" } }), { status: 200, headers: { ETag: '"deadbeef"' } });
  };

  const loaded = await getAlertRule("http://api", "tok", "r1", fetcher);
  assert.equal(loaded.etag, '"deadbeef"');
  await validateAlertRule("http://api", "tok", { rule: { title: "Rule" } }, fetcher);
  await patchAlertRule("http://api", "tok", "r1", loaded.etag!, { rule: { title: "Rule 2" } }, fetcher);
  const plan = await planAlertRuleDelete("http://api", "tok", "r1", fetcher);
  await deleteAlertRule("http://api", "tok", "r1", plan.id, fetcher);

  assert.equal(calls[1]?.url, "http://api/api/v1/alerts/rules:validate");
  assert.equal((calls[2]?.init?.headers as Record<string, string>)["If-Match"], '"deadbeef"');
  assert.ok((calls[2]?.init?.headers as Record<string, string>)["Idempotency-Key"]);
  assert.equal(calls[3]?.url, "http://api/api/v1/alerts/rules/r1/delete-plan");
  assert.equal(calls[4]?.url, "http://api/api/v1/alerts/rules/r1?planId=plan-r1");
  assert.equal(calls[4]?.init?.method, "DELETE");
  assert.ok((calls[4]?.init?.headers as Record<string, string>)["Idempotency-Key"]);
});
