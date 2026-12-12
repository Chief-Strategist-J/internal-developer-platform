import assert from "node:assert/strict";
import test from "node:test";
import { DeploymentStrategiesHttpAdapter } from "../adapter/deployment-strategies.adapter";

test("listRollouts sends bearer auth and parses execution list", async () => {
  const sent: Array<{ url: string; method: string; headers: Record<string, string> }> = [];
  const original = globalThis.fetch;
  globalThis.fetch = (async (url: string, init: RequestInit) => {
    sent.push({ url, method: init.method ?? "GET", headers: init.headers as Record<string, string> });
    return new Response(
      JSON.stringify({
        success: true,
        data: [
          {
            id: "exec-1",
            publicId: "dexec_00000000000000000000000001",
            tenantId: "t1",
            planId: "dplan_00000000000000000000000001",
            workloadId: "payments",
            targetImage: "ghcr.io/org/payments:v1",
            status: "ROUTING_STEP",
            currentStepIndex: 1,
            currentWeightPct: 25,
            errorMessage: "",
            correlationId: "c1",
            version: 1,
            createdAt: "2026-01-01T00:00:00Z",
            updatedAt: "2026-01-01T00:00:00Z"
          }
        ]
      }),
      { status: 200 }
    );
  }) as typeof fetch;
  try {
    const res = await new DeploymentStrategiesHttpAdapter("http://api").listRollouts("tok-1");
    const req = sent[0];
    assert.ok(req);
    assert.equal(req.url, "http://api/api/v1/deployment-strategies/rollouts");
    assert.equal(req.method, "GET");
    assert.equal(req.headers["Authorization"], "Bearer tok-1");
    assert.equal(res.success, true);
    if (res.success) {
      assert.equal(res.data.length, 1);
      assert.equal(res.data[0]?.status, "ROUTING_STEP");
    }
  } finally {
    globalThis.fetch = original;
  }
});

test("startRollout sends Idempotency-Key and surfaces problem traceId", async () => {
  const sent: Array<{ url: string; headers: Record<string, string> }> = [];
  const original = globalThis.fetch;
  globalThis.fetch = (async (url: string, init: RequestInit) => {
    sent.push({ url, headers: init.headers as Record<string, string> });
    return new Response(JSON.stringify({ detail: "active rollout exists", traceId: "tr-409" }), { status: 409 });
  }) as typeof fetch;
  try {
    const res = await new DeploymentStrategiesHttpAdapter("http://api").startRollout("tok-1", {
      planId: "dplan_1",
      workloadId: "svc-1",
      targetImage: "img:1"
    });
    const req = sent[0];
    assert.ok(req);
    assert.equal(req.url, "http://api/api/v1/deployment-strategies/rollouts");
    assert.ok(req.headers["Idempotency-Key"]);
    assert.equal(res.success, false);
    if (!res.success) {
      assert.match(res.error.message, /active rollout exists.*tr-409/);
    }
  } finally {
    globalThis.fetch = original;
  }
});
