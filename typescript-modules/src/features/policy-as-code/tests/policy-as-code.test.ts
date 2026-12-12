import assert from "node:assert/strict";
import test from "node:test";
import { PolicyAsCodeHttpAdapter, PolicyRecord } from "../adapter/policy-as-code.adapter";

function makeToken(tenantId: string): string {
  const payload = Buffer.from(JSON.stringify({ tenantId })).toString("base64url");
  return `hdr.${payload}.sig`;
}

test("listPolicies sends tenantId query, Authorization and X-Tenant-Id headers", async () => {
  const sent: Array<{ url: string; headers: Record<string, string> }> = [];
  const original = globalThis.fetch;
  const samplePolicy: PolicyRecord = {
    ID: "pol_1",
    PublicID: "pol_1",
    TenantID: "t-sec",
    Source: "API",
    ExternalID: "SEC-01",
    CorrelationID: "corr-1",
    Name: "No privileged pods",
    Description: "Block privileged",
    EnforcementPoint: "CEL",
    Severity: "HIGH",
    LifecycleState: "DENY",
    RuleExpression: "privileged == false",
    Exceptable: true,
    DetectionPair: "DET-01",
    Version: 1,
    CreatedAt: "2026-12-12T00:00:00Z",
    UpdatedAt: "2026-12-12T00:00:00Z"
  };
  globalThis.fetch = (async (url: string | URL | Request, init?: RequestInit) => {
    sent.push({ url: String(url), headers: (init?.headers ?? {}) as Record<string, string> });
    return new Response(JSON.stringify({ data: [samplePolicy], meta: { page: { nextCursor: "c2" } } }), { status: 200 });
  }) as typeof fetch;
  try {
    const adapter = new PolicyAsCodeHttpAdapter("http://api");
    const res = await adapter.listPolicies(makeToken("t-sec"));
    assert.equal(res.success, true);
    if (res.success) {
      assert.equal(res.data.items.length, 1);
      assert.equal(res.data.nextCursor, "c2");
    }
    const call = sent[0];
    assert.ok(call);
    assert.equal(call.url, "http://api/api/v1/policies?tenantId=t-sec");
    assert.equal(call.headers["X-Tenant-Id"], "t-sec");
    assert.match(call.headers["Authorization"] ?? "", /^Bearer /);
  } finally {
    globalThis.fetch = original;
  }
});

test("transitionLifecycle posts event with Idempotency-Key and surfaces traceId on failure", async () => {
  const sent: Array<{ url: string; method: string; headers: Record<string, string>; body: string }> = [];
  const original = globalThis.fetch;
  globalThis.fetch = (async (url: string | URL | Request, init?: RequestInit) => {
    sent.push({
      url: String(url),
      method: init?.method ?? "GET",
      headers: (init?.headers ?? {}) as Record<string, string>,
      body: typeof init?.body === "string" ? init.body : ""
    });
    return new Response(JSON.stringify({ code: "STATE_CONFLICT", detail: "active violations remain", traceId: "tr-pol-9" }), { status: 409 });
  }) as typeof fetch;
  try {
    const adapter = new PolicyAsCodeHttpAdapter("http://api");
    const res = await adapter.transitionLifecycle(makeToken("t-sec"), "pol_1", "PROMOTE_TO_DENY", 2);
    assert.equal(res.success, false);
    if (!res.success) {
      assert.match(res.error.message, /active violations remain.*tr-pol-9/);
    }
    const call = sent[0];
    assert.ok(call);
    assert.equal(call.method, "POST");
    assert.equal(call.url, "http://api/api/v1/policies/pol_1/lifecycle?tenantId=t-sec");
    assert.ok(call.headers["Idempotency-Key"]);
    assert.deepEqual(JSON.parse(call.body), { event: "PROMOTE_TO_DENY", activeViolations: 2 });
  } finally {
    globalThis.fetch = original;
  }
});
