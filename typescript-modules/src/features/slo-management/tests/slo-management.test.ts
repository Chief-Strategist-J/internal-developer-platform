import assert from "node:assert/strict";
import test from "node:test";
import { SloManagementHttpAdapter } from "../adapter/slo-management.adapter";

function makeToken(tenantId: string): string {
  const payload = Buffer.from(JSON.stringify({ tenantId })).toString("base64url");
  return `hdr.${payload}.sig`;
}

test("listSLOs queries /api/v1/slo-management/slos with tenantId and parses cursor", async () => {
  const sent: Array<{ url: string; headers: Record<string, string> }> = [];
  const original = globalThis.fetch;
  globalThis.fetch = (async (url: string | URL | Request, init?: RequestInit) => {
    sent.push({ url: String(url), headers: (init?.headers ?? {}) as Record<string, string> });
    return new Response(JSON.stringify({
      data: [{
        id: "slo_1",
        publicId: "slo_1",
        tenantId: "t-sre",
        serviceName: "payments-api",
        namespace: "prod",
        ownerGroup: "sre",
        name: "availability",
        sliKind: "AVAILABILITY",
        targetPpm: 999000,
        windowDays: 28,
        goodEventsQuery: "good",
        totalEventsQuery: "total",
        latencyThresholdMs: 0,
        minTrafficFloor: 100,
        minAbsoluteErrorCount: 5,
        freezeMode: "ENFORCE",
        crdFamily: "SLOTH",
        status: "ACTIVE",
        version: 2,
        createdAt: "2026-12-12T00:00:00Z",
        updatedAt: "2026-12-12T00:00:00Z"
      }],
      meta: { page: { nextCursor: "slo_2" } }
    }), { status: 200 });
  }) as typeof fetch;
  try {
    const adapter = new SloManagementHttpAdapter("http://api");
    const res = await adapter.listSLOs(makeToken("t-sre"));
    assert.equal(res.success, true);
    if (res.success) {
      assert.equal(res.data.items.length, 1);
      assert.equal(res.data.nextCursor, "slo_2");
    }
    const call = sent[0];
    assert.ok(call);
    assert.equal(call.url, "http://api/api/v1/slo-management/slos?tenantId=t-sre");
    assert.equal(call.headers["X-Tenant-Id"], "t-sre");
  } finally {
    globalThis.fetch = original;
  }
});

test("transitionSLOLifecycle sends If-Match, Idempotency-Key, and handles 412 error", async () => {
  const sent: Array<{ url: string; method: string; headers: Record<string, string>; body: string }> = [];
  const original = globalThis.fetch;
  globalThis.fetch = (async (url: string | URL | Request, init?: RequestInit) => {
    sent.push({
      url: String(url),
      method: init?.method ?? "GET",
      headers: (init?.headers ?? {}) as Record<string, string>,
      body: typeof init?.body === "string" ? init.body : ""
    });
    return new Response(JSON.stringify({ code: "PRECONDITION_FAILED", detail: "stale SLO version", traceId: "tr-slo-412" }), { status: 412 });
  }) as typeof fetch;
  try {
    const adapter = new SloManagementHttpAdapter("http://api");
    const res = await adapter.transitionSLOLifecycle(makeToken("t-sre"), "slo_1", "ACTIVE", 2);
    assert.equal(res.success, false);
    if (!res.success) {
      assert.match(res.error.message, /stale SLO version.*tr-slo-412/);
    }
    const call = sent[0];
    assert.ok(call);
    assert.equal(call.method, "POST");
    assert.equal(call.url, "http://api/api/v1/slo-management/slos/slo_1:lifecycle?tenantId=t-sre");
    assert.equal(call.headers["If-Match"], '"2"');
    assert.ok(call.headers["Idempotency-Key"]);
    assert.deepEqual(JSON.parse(call.body), { targetStatus: "ACTIVE", version: 2 });
  } finally {
    globalThis.fetch = original;
  }
});
