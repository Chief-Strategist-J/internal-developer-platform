import assert from "node:assert/strict";
import test from "node:test";
import { GitOpsReconciliationHttpAdapter } from "../adapter/gitops-reconciliation.adapter";

test("listReconciliations parses paginated envelope and query params", async () => {
  const sent: Array<{ url: string; headers: Record<string, string> }> = [];
  const original = globalThis.fetch;
  globalThis.fetch = (async (url: string, init: RequestInit) => {
    sent.push({ url, headers: init.headers as Record<string, string> });
    return new Response(
      JSON.stringify({
        success: true,
        data: [
          {
            id: "rec-1",
            tenantId: "t1",
            serviceId: "svc-1",
            appName: "app-1",
            targetRevision: "main",
            currentRevision: "main",
            syncPhase: "SYNCED",
            healthStatus: "HEALTHY",
            rollbackTriggered: false,
            idempotencyKey: "k1",
            version: 1,
            createdAt: "2026-01-01T00:00:00Z",
            updatedAt: "2026-01-01T00:00:00Z"
          }
        ],
        meta: { page: { nextCursor: "cur-2" } }
      }),
      { status: 200 }
    );
  }) as typeof fetch;
  try {
    const res = await new GitOpsReconciliationHttpAdapter("http://api").listReconciliations("tok", { serviceId: "svc-1" });
    const req = sent[0];
    assert.ok(req);
    assert.equal(req.url, "http://api/api/v1/reconciliations?serviceId=svc-1");
    assert.equal(req.headers["Authorization"], "Bearer tok");
    assert.equal(res.success, true);
    if (res.success) {
      assert.equal(res.data.items.length, 1);
      assert.equal(res.data.nextCursor, "cur-2");
    }
  } finally {
    globalThis.fetch = original;
  }
});

test("triggerSync sends Idempotency-Key and maps error responses", async () => {
  const sent: Array<{ url: string; method: string; headers: Record<string, string> }> = [];
  const original = globalThis.fetch;
  globalThis.fetch = (async (url: string, init: RequestInit) => {
    sent.push({ url, method: init.method ?? "GET", headers: init.headers as Record<string, string> });
    return new Response(JSON.stringify({ detail: "sync blocked by active deny window", traceId: "tr-sync" }), { status: 403 });
  }) as typeof fetch;
  try {
    const res = await new GitOpsReconciliationHttpAdapter("http://api").triggerSync("tok", {
      serviceId: "svc-1",
      appName: "app-1",
      targetRevision: "abc",
      prune: false,
      dryRun: false
    });
    const req = sent[0];
    assert.ok(req);
    assert.equal(req.url, "http://api/api/v1/reconciliations");
    assert.equal(req.method, "POST");
    assert.ok(req.headers["Idempotency-Key"]);
    assert.equal(res.success, false);
    if (!res.success) {
      assert.match(res.error.message, /deny window.*tr-sync/);
    }
  } finally {
    globalThis.fetch = original;
  }
});
