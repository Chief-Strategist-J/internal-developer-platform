import assert from "node:assert/strict";
import test from "node:test";
import { InfrastructureAsCodeHttpAdapter } from "../adapter/infrastructure-as-code.adapter";

test("putSettings sends If-Match ETag and Idempotency-Key", async () => {
  const sent: Array<{ url: string; method: string; headers: Record<string, string> }> = [];
  const original = globalThis.fetch;
  globalThis.fetch = (async (url: string, init: RequestInit) => {
    sent.push({ url, method: init.method ?? "GET", headers: init.headers as Record<string, string> });
    return new Response(
      JSON.stringify({
        success: true,
        data: { tenantId: "t1", budgetUsd: 8000, changeThresholdUsd: 400, updatedBy: "u1", updatedAt: "2026-01-01T00:00:00Z", version: 4 }
      }),
      { status: 200 }
    );
  }) as typeof fetch;
  try {
    const res = await new InfrastructureAsCodeHttpAdapter("http://api").putSettings("tok", 3, 8000, 400);
    const req = sent[0];
    assert.ok(req);
    assert.equal(req.url, "http://api/api/v1/iac/settings");
    assert.equal(req.method, "PUT");
    assert.equal(req.headers["If-Match"], "\"3\"");
    assert.ok(req.headers["Idempotency-Key"]);
    assert.equal(res.success, true);
    if (res.success) {
      assert.equal(res.data.version, 4);
    }
  } finally {
    globalThis.fetch = original;
  }
});

test("listRuns surfaces error envelope details", async () => {
  const original = globalThis.fetch;
  globalThis.fetch = (async () =>
    new Response(JSON.stringify({ detail: "a verified principal is required", traceId: "tr-iac" }), { status: 401 })
  ) as typeof fetch;
  try {
    const res = await new InfrastructureAsCodeHttpAdapter("http://api").listRuns("bad");
    assert.equal(res.success, false);
    if (!res.success) {
      assert.match(res.error.message, /verified principal.*tr-iac/);
    }
  } finally {
    globalThis.fetch = original;
  }
});
