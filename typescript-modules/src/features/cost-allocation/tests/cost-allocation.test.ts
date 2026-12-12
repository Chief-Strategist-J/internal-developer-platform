import assert from "node:assert/strict";
import test from "node:test";
import { AllocationInput, CostAllocationHttpAdapter } from "../adapter/cost-allocation.adapter";

function makeToken(tenantId: string): string {
  const payload = Buffer.from(JSON.stringify({ tenantId })).toString("base64url");
  return `hdr.${payload}.sig`;
}

test("listPublishedLines requests /api/v1/cost-allocation/runs and preserves string minor units", async () => {
  const sent: Array<{ url: string; headers: Record<string, string> }> = [];
  const original = globalThis.fetch;
  globalThis.fetch = (async (url: string | URL | Request, init?: RequestInit) => {
    sent.push({ url: String(url), headers: (init?.headers ?? {}) as Record<string, string> });
    return new Response(JSON.stringify({
      data: [{
        kind: "TENANT",
        tenantId: "t-fin",
        serviceId: "orders-api",
        costCenter: "CC-100",
        invoiceMonth: "2026-12",
        usageMonth: "2026-12",
        costType: "NODE_COMPUTE",
        netMinor: "25000",
        currency: "USD",
        sourceLineIds: ["l1"]
      }]
    }), { status: 200 });
  }) as typeof fetch;
  try {
    const adapter = new CostAllocationHttpAdapter("http://api");
    const res = await adapter.listPublishedLines(makeToken("t-fin"));
    assert.equal(res.success, true);
    if (res.success) {
      assert.equal(res.data.length, 1);
      assert.equal(res.data[0]?.netMinor, "25000");
    }
    const call = sent[0];
    assert.ok(call);
    assert.equal(call.url, "http://api/api/v1/cost-allocation/runs");
    assert.equal(call.headers["X-Tenant-Id"], "t-fin");
  } finally {
    globalThis.fetch = original;
  }
});

test("createRun and publishRun send Idempotency-Key and surface errors with traceId", async () => {
  const sent: Array<{ url: string; method: string; headers: Record<string, string> }> = [];
  const original = globalThis.fetch;
  globalThis.fetch = (async (url: string | URL | Request, init?: RequestInit) => {
    sent.push({
      url: String(url),
      method: init?.method ?? "GET",
      headers: (init?.headers ?? {}) as Record<string, string>
    });
    if (String(url).endsWith(":publish")) {
      return new Response(JSON.stringify({ code: "FORBIDDEN", detail: "operator only", traceId: "tr-cost-1" }), { status: 403 });
    }
    return new Response(JSON.stringify({
      data: {
        runId: "run_1",
        invoiceMonth: "2026-12",
        ruleVersion: "v1",
        state: "RECONCILED",
        lines: [],
        allocatedMinor: "1000",
        invoiceMinor: "1000",
        differenceMinor: "0",
        currency: "USD",
        violations: [],
        inputsHash: "in-h",
        resultHash: "res-h"
      }
    }), { status: 201 });
  }) as typeof fetch;
  try {
    const adapter = new CostAllocationHttpAdapter("http://api");
    const input: AllocationInput = {
      runId: "run_1",
      invoiceMonth: "2026-12",
      source: "EXPORT",
      lines: [],
      requests: [],
      projects: [],
      ruleSets: [{ version: "v1", effectiveFrom: "2026-12-01", basis: "REQUESTS", idleSpread: "BY_REQUEST_SHARE" }],
      invoice: { invoiceMonth: "2026-12", netMinor: "1000", currency: "USD" },
      catalog: { owners: [], costCenters: ["CC-PLAT"] },
      platformCostCenter: "CC-PLAT",
      exportGapDays: []
    };
    const created = await adapter.createRun(makeToken("operator"), input);
    assert.equal(created.success, true);
    const pub = await adapter.publishRun(makeToken("other"), "run_1");
    assert.equal(pub.success, false);
    if (!pub.success) {
      assert.match(pub.error.message, /operator only.*tr-cost-1/);
    }
    assert.equal(sent[0]?.url, "http://api/api/v1/cost-allocation/runs");
    assert.ok(sent[0]?.headers["Idempotency-Key"]);
    assert.equal(sent[1]?.url, "http://api/api/v1/cost-allocation/runs/run_1:publish");
  } finally {
    globalThis.fetch = original;
  }
});
