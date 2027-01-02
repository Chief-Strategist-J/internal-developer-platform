import { test } from "node:test";
import assert from "node:assert/strict";
import { SloManagementHttpAdapter, type SLOEvaluationHistoryItemDTO } from "../adapter/slo-management.adapter";

const sampleEval: SLOEvaluationHistoryItemDTO = {
  evaluationId: "eval_01",
  serviceName: "checkout",
  totalRequests: "1000000",
  consumedErrors: "250",
  allowableErrors: "1000",
  sliPpm: 999750,
  remainingBudgetPpm: 750000,
  lowVolumeDeferred: false,
  budgetState: "HEALTHY",
  burnClassification: "NONE",
  evaluatedAt: "2026-12-31T00:00:00Z"
};

function mockFetch(handler: (url: string, init?: RequestInit) => Response | Promise<Response>) {
  const original = globalThis.fetch;
  globalThis.fetch = (async (input: URL | RequestInfo, init?: RequestInit) => handler(String(input), init)) as typeof fetch;
  return () => {
    globalThis.fetch = original;
  };
}

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" }
  });
}

test("patchSLO sends PATCH with If-Match, Idempotency-Key, SLOSpecPatch body, and no query parameters", async () => {
  let seenUrl = "";
  let seenInit: RequestInit | undefined;
  const restore = mockFetch((url, init) => {
    seenUrl = url;
    seenInit = init;
    return jsonResponse({
      data: {
        id: "slo_01",
        publicId: "slo_01",
        tenantId: "t1",
        serviceName: "checkout",
        namespace: "prod",
        ownerGroup: "core",
        name: "availability",
        sliKind: "AVAILABILITY",
        targetPpm: 999500,
        windowDays: 30,
        goodEventsQuery: "g",
        totalEventsQuery: "t",
        latencyThresholdMs: 0,
        minTrafficFloor: 100,
        minAbsoluteErrorCount: 5,
        freezeMode: "ENFORCE",
        crdFamily: "SLOTH",
        status: "ACTIVE",
        version: 4,
        createdAt: "2026-12-31T00:00:00Z",
        updatedAt: "2026-12-31T00:01:00Z",
        description: "Checkout availability"
      }
    });
  });
  try {
    const adapter = new SloManagementHttpAdapter("https://api.example");
    const res = await adapter.patchSLO("tok", "slo_01", { targetPpm: 999500, windowDays: 30, description: "Checkout availability" }, 3);
    assert.equal(seenUrl, "https://api.example/api/v1/slo-management/slos/slo_01");
    assert.equal(seenInit?.method, "PATCH");
    const headers = seenInit?.headers as Record<string, string>;
    assert.equal(headers.Authorization, "Bearer tok");
    assert.equal(headers["If-Match"], '"3"');
    assert.ok(headers["Idempotency-Key"]);
    assert.equal(headers["Content-Type"], "application/json");
    assert.equal(headers["X-Tenant-Id"], undefined);
    assert.deepEqual(JSON.parse(String(seenInit?.body)), {
      targetPpm: 999500,
      windowDays: 30,
      description: "Checkout availability"
    });
    assert.equal(res.success, true);
    if (res.success) {
      assert.equal(res.data.version, 4);
      assert.equal(res.data.description, "Checkout availability");
    }
  } finally {
    restore();
  }
});

test("getSLOHistory uses only limit and cursor query params and preserves stringified counts", async () => {
  let seenUrl = "";
  const restore = mockFetch((url) => {
    seenUrl = url;
    return jsonResponse({
      data: [sampleEval],
      meta: { page: { hasMore: true, nextCursor: "cur-next" } }
    });
  });
  try {
    const adapter = new SloManagementHttpAdapter("https://api.example");
    const res = await adapter.getSLOHistory("tok", "slo_01", { limit: 20, cursor: "cur-1" });
    assert.equal(seenUrl, "https://api.example/api/v1/slo-management/slos/slo_01/history?limit=20&cursor=cur-1");
    assert.equal(res.success, true);
    if (res.success) {
      assert.equal(res.data.hasMore, true);
      assert.equal(res.data.nextCursor, "cur-next");
      assert.equal(res.data.items[0]?.totalRequests, "1000000");
      assert.equal(res.data.items[0]?.consumedErrors, "250");
      assert.equal(res.data.items[0]?.allowableErrors, "1000");
    }
  } finally {
    restore();
  }
});

test("getSLOErrorBudget calls /error-budget with no query parameters and returns latest evaluation", async () => {
  let seenUrl = "";
  const restore = mockFetch((url) => {
    seenUrl = url;
    return jsonResponse({ data: sampleEval });
  });
  try {
    const adapter = new SloManagementHttpAdapter("https://api.example");
    const res = await adapter.getSLOErrorBudget("tok", "slo/01");
    assert.equal(seenUrl, "https://api.example/api/v1/slo-management/slos/slo%2F01/error-budget");
    assert.equal(res.success, true);
    if (res.success) {
      assert.equal(res.data.evaluationId, "eval_01");
      assert.equal(res.data.remainingBudgetPpm, 750000);
      assert.equal(res.data.totalRequests, "1000000");
    }
  } finally {
    restore();
  }
});
