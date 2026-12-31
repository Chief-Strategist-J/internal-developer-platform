import { test } from "node:test";
import assert from "node:assert/strict";
import { IncidentApiError, IncidentManagementHttpAdapter } from "../adapter/incident-management.adapter";
import { formatIfMatch, type IncidentDTO } from "../models/incident-management.model";

const sampleIncident: IncidentDTO = {
  incidentId: "inc_01",
  title: "Checkout errors",
  service: "checkout",
  cluster: "prod-1",
  environment: "prod",
  severity: "sev2",
  state: "declared",
  source: "manual",
  version: 2,
  openedAt: "2026-12-31T00:00:00Z",
  lastAlertAt: "2026-12-31T00:00:00Z"
};

function mockFetch(handler: (url: string, init?: RequestInit) => Response | Promise<Response>) {
  const original = globalThis.fetch;
  globalThis.fetch = (async (input: URL | RequestInfo, init?: RequestInit) => handler(String(input), init)) as typeof fetch;
  return () => {
    globalThis.fetch = original;
  };
}

function jsonResponse(body: unknown, status = 200, headers: Record<string, string> = {}) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json", ...headers }
  });
}

test("formatIfMatch quotes versions and preserves already-quoted ETags", () => {
  assert.equal(formatIfMatch(3), '"3"');
  assert.equal(formatIfMatch('"4"'), '"4"');
  assert.equal(formatIfMatch("5"), '"5"');
  assert.equal(formatIfMatch("  "), "");
});

test("listIncidents sends cursor pagination params and maps meta.page", async () => {
  let seenUrl = "";
  let seenAuth = "";
  const restore = mockFetch((url, init) => {
    seenUrl = url;
    seenAuth = (init?.headers as Record<string, string>)?.Authorization ?? "";
    return jsonResponse({
      success: true,
      statusCode: 200,
      data: [sampleIncident],
      meta: { page: { hasMore: true, nextCursor: "cur-2" } }
    });
  });
  try {
    const adapter = new IncidentManagementHttpAdapter("https://api.example");
    const res = await adapter.listIncidents("tok", { limit: 25, cursor: "cur-1" });
    assert.equal(seenUrl, "https://api.example/api/v1/incidents?limit=25&cursor=cur-1");
    assert.equal(seenAuth, "Bearer tok");
    assert.equal(res.success, true);
    if (res.success) {
      assert.equal(res.data.items.length, 1);
      assert.equal(res.data.hasMore, true);
      assert.equal(res.data.nextCursor, "cur-2");
    }
  } finally {
    restore();
  }
});

test("createIncident posts manual payload with Idempotency-Key and returns ETag", async () => {
  let capturedInit: RequestInit | undefined;
  let capturedUrl = "";
  const restore = mockFetch((url, init) => {
    capturedUrl = url;
    capturedInit = init;
    return jsonResponse({ success: true, statusCode: 201, data: sampleIncident, meta: {} }, 201, { ETag: '"2"' });
  });
  try {
    const adapter = new IncidentManagementHttpAdapter("https://api.example");
    const res = await adapter.createIncident("tok", {
      title: "Checkout errors",
      severity: "sev2",
      service: "checkout",
      environment: "prod",
      note: "Reported by support"
    }, "idem-1");
    assert.equal(capturedUrl, "https://api.example/api/v1/incidents");
    assert.equal(capturedInit?.method, "POST");
    const headers = capturedInit?.headers as Record<string, string>;
    assert.equal(headers["Idempotency-Key"], "idem-1");
    assert.equal(headers["Content-Type"], "application/json");
    assert.deepEqual(JSON.parse(String(capturedInit?.body)), {
      title: "Checkout errors",
      severity: "sev2",
      service: "checkout",
      environment: "prod",
      note: "Reported by support"
    });
    assert.equal(res.success, true);
    if (res.success) {
      assert.equal(res.data.etag, '"2"');
      assert.equal(res.data.incident.incidentId, "inc_01");
    }
  } finally {
    restore();
  }
});

test("getIncident, patchIncident, getTimeline, acknowledgeIncident, resolveIncident hit exact routes and headers", async () => {
  const calls: Array<{ url: string; method: string; headers: Record<string, string>; body?: string }> = [];
  const restore = mockFetch((url, init) => {
    calls.push({
      url,
      method: init?.method ?? "GET",
      headers: (init?.headers as Record<string, string>) ?? {},
      body: init?.body ? String(init.body) : undefined
    });
    if (url.endsWith("/timeline?limit=10&cursor=t1")) {
      return jsonResponse({
        success: true,
        data: [{ kind: "created", detail: { actor: "u1" }, occurredAt: "2026-12-31T00:00:00Z" }],
        meta: { page: { hasMore: false } }
      });
    }
    return jsonResponse({ success: true, data: { ...sampleIncident, version: 3, state: "acknowledged" }, meta: {} }, 200, { ETag: '"3"' });
  });
  try {
    const adapter = new IncidentManagementHttpAdapter("https://api.example");
    const g = await adapter.getIncident("tok", "inc/01");
    assert.equal(g.success, true);
    const p = await adapter.patchIncident("tok", "inc_01", { severity: "sev1", note: "escalated" }, '"2"', "idem-patch");
    assert.equal(p.success, true);
    const tl = await adapter.getTimeline("tok", "inc_01", { limit: 10, cursor: "t1" });
    assert.equal(tl.success, true);
    const ack = await adapter.acknowledgeIncident("tok", "inc_01", 2, "idem-ack");
    assert.equal(ack.success, true);
    const res = await adapter.resolveIncident("tok", "inc_01", '"3"', "idem-res");
    assert.equal(res.success, true);

    assert.equal(calls[0]?.url, "https://api.example/api/v1/incidents/inc%2F01");
    assert.equal(calls[0]?.method, "GET");

    assert.equal(calls[1]?.url, "https://api.example/api/v1/incidents/inc_01");
    assert.equal(calls[1]?.method, "PATCH");
    assert.equal(calls[1]?.headers["If-Match"], '"2"');
    assert.equal(calls[1]?.headers["Idempotency-Key"], "idem-patch");
    assert.deepEqual(JSON.parse(calls[1]?.body ?? "{}"), { severity: "sev1", note: "escalated" });

    assert.equal(calls[2]?.url, "https://api.example/api/v1/incidents/inc_01/timeline?limit=10&cursor=t1");
    assert.equal(calls[2]?.method, "GET");

    assert.equal(calls[3]?.url, "https://api.example/api/v1/incidents:acknowledge");
    assert.equal(calls[3]?.method, "POST");
    assert.equal(calls[3]?.headers["If-Match"], '"2"');
    assert.equal(calls[3]?.headers["Idempotency-Key"], "idem-ack");
    assert.deepEqual(JSON.parse(calls[3]?.body ?? "{}"), { incidentId: "inc_01" });

    assert.equal(calls[4]?.url, "https://api.example/api/v1/incidents:resolve");
    assert.equal(calls[4]?.method, "POST");
    assert.equal(calls[4]?.headers["If-Match"], '"3"');
    assert.equal(calls[4]?.headers["Idempotency-Key"], "idem-res");
    assert.deepEqual(JSON.parse(calls[4]?.body ?? "{}"), { incidentId: "inc_01" });
  } finally {
    restore();
  }
});

test("listAppIncidents maps AppIncidentPage envelope and surfaces Problem Details errors", async () => {
  let seenUrl = "";
  const restore = mockFetch((url) => {
    seenUrl = url;
    if (url.includes("missing")) {
      return jsonResponse({
        type: "about:blank",
        title: "Not Found",
        status: 404,
        detail: "incident not found",
        code: "NOT_FOUND",
        traceId: "tr-99",
        requestId: "req-1"
      }, 404);
    }
    return jsonResponse({
      success: true,
      data: {
        items: [{
          tenantId: "t1",
          id: "inc_01",
          appId: "app_0123456789abcdef0123456789",
          title: "Latency spike",
          severity: "SEV2",
          status: "OPEN",
          openedAt: "2026-12-31T00:00:00Z"
        }],
        truncated: false,
        partial: false
      },
      meta: { page: { hasMore: true, nextCursor: "next-app" } }
    });
  });
  try {
    const adapter = new IncidentManagementHttpAdapter("https://api.example");
    const okRes = await adapter.listAppIncidents("tok", "app_0123456789abcdef0123456789", { status: "OPEN", limit: 15 });
    assert.equal(seenUrl, "https://api.example/api/v1/apps/app_0123456789abcdef0123456789/incidents?status=OPEN&limit=15");
    assert.equal(okRes.success, true);
    if (okRes.success) {
      assert.equal(okRes.data.items.length, 1);
      assert.equal(okRes.data.hasMore, true);
      assert.equal(okRes.data.nextCursor, "next-app");
    }

    const errRes = await adapter.getIncident("tok", "missing");
    assert.equal(errRes.success, false);
    if (!errRes.success) {
      assert.ok(errRes.error instanceof IncidentApiError);
      assert.equal(errRes.error.status, 404);
      assert.equal(errRes.error.code, "NOT_FOUND");
      assert.equal(errRes.error.traceId, "tr-99");
      assert.match(errRes.error.message, /incident not found/);
    }
  } finally {
    restore();
  }
});
