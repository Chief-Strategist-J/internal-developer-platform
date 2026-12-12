import assert from "node:assert/strict";
import test from "node:test";
import { AutoscalingHttpAdapter, EvaluatePlanInput } from "../adapter/autoscaling.adapter";

function sampleInput(): EvaluatePlanInput {
  return {
    plan: {
      workload: { namespace: "payments", name: "api", kind: "Deployment" },
      environment: "PRODUCTION",
      tier: "TIER_1",
      replicaWriters: ["HPA"],
      replicasPinnedInGit: false,
      minReplicas: 2,
      maxReplicas: 10,
      zones: 3,
      topologySpreadDeclared: true,
      scaleToZero: false,
      synchronousApi: true,
      horizontalMetrics: ["cpu"],
      requests: { cpuMilli: "250", memoryBytes: "536870912" },
      vertical: { mode: "OFF", metrics: [] },
      rolloutSurgePods: 1,
      canaryPods: 1
    },
    policy: { tier: "TIER_1", minReplicasFloor: 2, minZones: 2, scaleToZero: false, topologySpread: true, tierCritical: true },
    ceilings: { quotaCpuMilli: "64000", quotaPods: "64", nodePoolMaxPods: "100", ipHeadroomPods: "100", budgetMaxPods: "40" },
    signal: { state: "AVAILABLE", currentReplicas: 2, proposedReplicas: 4 },
    cluster: {
      spot: { onSpot: false, classAllowedOnSpot: false, stateful: false, shutdownSeconds: 30, effectiveGraceSeconds: 30, statefulBudgetSeconds: 60, standardNonGpuPoolPresent: true },
      reservation: { reserved: true, fallbackClassesListed: true },
      ip: { nodePoolMaxNodes: "20", podsPerNodeRange: "32", podRangeSize: "1024" },
      disruption: { allowedDisruptions: 1, unhealthyPodEviction: "IfHealthyBudget", barePods: 0 },
      canary: { enabled: true, analysisPerRevision: true, dynamicStableScale: true, trafficRouting: true },
      budget: { currency: "USD", projectedMaxSpendMinor: "1000", tenantBudgetMinor: "5000", overrunApproved: false },
      migAutoscalerEnabled: true,
      scalingEventsRetained: true,
      database: { talksToDatabase: false, perPodPoolSize: 5, dbConnectionBudget: 200, automatedVerticalScaleRequested: false, inScheduledMaintenanceWindow: false, operatorApprovalRecorded: false, storageAutoIncreaseLimit: "1000", usesTransactionPooler: true, requiresSessionState: false },
      ingestion: { backbone: "", topicPartitions: 0, consumerMaxReplicas: 0, consumerMinReplicas: 0, dualMetricConfigured: false, signal: "", deadLetterConfigured: false, limitToPartitionsWithLag: false, invalidOffsetDecided: false },
      serverless: { httpScaleToZero: false, behindInterceptor: false, coldStartSeconds: 0, coldStartBudgetSeconds: 0, toleratesReconnectStorm: false }
    }
  };
}

test("evaluatePlan posts to /api/v1/autoscaling/plans:evaluate without body tenantId", async () => {
  const sent: Array<{ url: string; headers: Record<string, string>; body: string }> = [];
  const original = globalThis.fetch;
  globalThis.fetch = (async (url: string, init: RequestInit) => {
    sent.push({ url, headers: init.headers as Record<string, string>, body: String(init.body ?? "") });
    return new Response(
      JSON.stringify({
        success: true,
        data: { allowed: false, violations: [{ invariant: "AS-INV-01", code: "DUAL_WRITER", severity: "PAGE", message: "conflict" }] }
      }),
      { status: 200 }
    );
  }) as typeof fetch;
  try {
    const res = await new AutoscalingHttpAdapter("http://api").evaluatePlan("tok", sampleInput());
    const req = sent[0];
    assert.ok(req);
    assert.equal(req.url, "http://api/api/v1/autoscaling/plans:evaluate");
    assert.ok(req.headers["Idempotency-Key"]);
    assert.equal(req.body.includes("tenantId"), false);
    assert.equal(res.success, true);
    if (res.success) {
      assert.equal(res.data.allowed, false);
      assert.equal(res.data.violations[0]?.invariant, "AS-INV-01");
    }
  } finally {
    globalThis.fetch = original;
  }
});

test("evaluatePlan returns error on 422 validation failure", async () => {
  const original = globalThis.fetch;
  globalThis.fetch = (async () =>
    new Response(JSON.stringify({ detail: "plan tier does not match tier policy", traceId: "tr-as" }), { status: 422 })
  ) as typeof fetch;
  try {
    const res = await new AutoscalingHttpAdapter("http://api").evaluatePlan("tok", sampleInput());
    assert.equal(res.success, false);
    if (!res.success) {
      assert.match(res.error.message, /tier policy.*tr-as/);
    }
  } finally {
    globalThis.fetch = original;
  }
});
