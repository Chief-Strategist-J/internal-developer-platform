import assert from "node:assert/strict";
import test from "node:test";
import { DisasterRecoveryHttpAdapter } from "../adapter/disaster-recovery.adapter";

test("listPlans calls /api/v1/dr/plans with X-Tenant-Id decoded from JWT", async () => {
  const sent: Array<{ url: string; headers: Record<string, string> }> = [];
  const original = globalThis.fetch;
  const payloadPart = btoa(JSON.stringify({ tenantId: "tenant-dr" }));
  const jwt = `hdr.${payloadPart}.sig`;
  globalThis.fetch = (async (url: string, init: RequestInit) => {
    sent.push({ url, headers: init.headers as Record<string, string> });
    return new Response(
      JSON.stringify({
        success: true,
        data: [
          {
            id: "plan-1",
            publicId: "drp_1",
            tenantId: "tenant-dr",
            planName: "core-dr",
            incidentTier: "TIER_1",
            primaryRegion: "us-central1",
            drRegion: "us-east1",
            topology: "WARM_STANDBY",
            targetRtoSeconds: 900,
            targetRpoSeconds: 60,
            status: "READY",
            dataStoreType: "CLOUD_SQL",
            secretSyncSource: "GOOGLE_SECRET_MANAGER",
            primaryClusterId: "c1",
            drClusterId: "c2",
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
    const res = await new DisasterRecoveryHttpAdapter("http://api").listPlans(jwt);
    const req = sent[0];
    assert.ok(req);
    assert.equal(req.url, "http://api/api/v1/dr/plans");
    assert.equal(req.headers["X-Tenant-Id"], "tenant-dr");
    assert.equal(res.success, true);
    if (res.success) {
      assert.equal(res.data[0]?.status, "READY");
    }
  } finally {
    globalThis.fetch = original;
  }
});

test("createPlan sends Idempotency-Key and maps validation errors", async () => {
  const sent: Array<{ url: string; headers: Record<string, string> }> = [];
  const original = globalThis.fetch;
  globalThis.fetch = (async (url: string, init: RequestInit) => {
    sent.push({ url, headers: init.headers as Record<string, string> });
    return new Response(JSON.stringify({ detail: "primaryRegion and drRegion must be distinct", traceId: "tr-dr" }), { status: 400 });
  }) as typeof fetch;
  try {
    const res = await new DisasterRecoveryHttpAdapter("http://api").createPlan("tok", {
      planName: "p1",
      incidentTier: "TIER_1",
      primaryRegion: "us-central1",
      drRegion: "us-central1",
      topology: "WARM_STANDBY",
      targetRtoSeconds: 900,
      targetRpoSeconds: 60,
      dataStoreType: "CLOUD_SQL",
      secretSyncSource: "GOOGLE_SECRET_MANAGER",
      primaryClusterId: "c1",
      drClusterId: "c2"
    });
    const req = sent[0];
    assert.ok(req);
    assert.equal(req.url, "http://api/api/v1/dr/plans");
    assert.ok(req.headers["Idempotency-Key"]);
    assert.equal(res.success, false);
    if (!res.success) {
      assert.match(res.error.message, /distinct.*tr-dr/);
    }
  } finally {
    globalThis.fetch = original;
  }
});
