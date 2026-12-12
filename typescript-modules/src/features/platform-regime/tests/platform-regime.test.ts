import assert from "node:assert/strict";
import test from "node:test";
import { PlatformRegimeHttpAdapter } from "../adapter/platform-regime.adapter";

function makeToken(tenantId: string): string {
  const payload = Buffer.from(JSON.stringify({ tenantId })).toString("base64url");
  return `hdr.${payload}.sig`;
}

test("getActiveRegime requests /api/v1/regimes/active with tenantId and parses policy", async () => {
  const sent: Array<{ url: string; headers: Record<string, string> }> = [];
  const original = globalThis.fetch;
  globalThis.fetch = (async (url: string | URL | Request, init?: RequestInit) => {
    sent.push({ url: String(url), headers: (init?.headers ?? {}) as Record<string, string> });
    return new Response(JSON.stringify({
      data: {
        id: "1",
        publicId: "rgm_ABC",
        tenantId: "t-gov",
        source: "API",
        externalId: "rgm-1",
        correlationId: "corr-1",
        jurisdiction: "EU-GDPR",
        auditRetentionDays: 365,
        dataResidencyRegions: ["europe-west1"],
        kmsKeyCustodyMode: "CMEK",
        rtoMinutesTier0: 15,
        rpoMinutesTier0: 5,
        rtoMinutesTier1: 60,
        rpoMinutesTier1: 15,
        clusterMode: "GKE_STANDARD",
        primaryRegionCount: 1,
        standbyRegionCount: 1,
        tenantIsolationMode: "INTERNAL_ONLY",
        status: "ACTIVE",
        version: 1,
        createdAt: "2026-12-12T00:00:00Z",
        updatedAt: "2026-12-12T00:00:00Z"
      }
    }), { status: 200 });
  }) as typeof fetch;
  try {
    const adapter = new PlatformRegimeHttpAdapter("http://api");
    const res = await adapter.getActiveRegime(makeToken("t-gov"));
    assert.equal(res.success, true);
    if (res.success) {
      assert.equal(res.data.publicId, "rgm_ABC");
      assert.equal(res.data.kmsKeyCustodyMode, "CMEK");
    }
    const call = sent[0];
    assert.ok(call);
    assert.equal(call.url, "http://api/api/v1/regimes/active?tenantId=t-gov");
    assert.equal(call.headers["X-Tenant-Id"], "t-gov");
  } finally {
    globalThis.fetch = original;
  }
});

test("registerRegime sends Idempotency-Key and maps validation errors", async () => {
  const sent: Array<{ url: string; method: string; headers: Record<string, string> }> = [];
  const original = globalThis.fetch;
  globalThis.fetch = (async (url: string | URL | Request, init?: RequestInit) => {
    sent.push({
      url: String(url),
      method: init?.method ?? "GET",
      headers: (init?.headers ?? {}) as Record<string, string>
    });
    return new Response(JSON.stringify({ code: "VALIDATION_FAILED", detail: "auditRetentionDays cannot be less than 30", traceId: "tr-reg-1" }), { status: 400 });
  }) as typeof fetch;
  try {
    const adapter = new PlatformRegimeHttpAdapter("http://api");
    const res = await adapter.registerRegime(makeToken("t-gov"), {
      jurisdiction: "US",
      auditRetentionDays: 7,
      dataResidencyRegions: ["us-central1"],
      kmsKeyCustodyMode: "CMEK",
      rtoMinutesTier0: 15,
      rpoMinutesTier0: 5,
      rtoMinutesTier1: 60,
      rpoMinutesTier1: 15,
      clusterMode: "GKE_STANDARD",
      primaryRegionCount: 1,
      standbyRegionCount: 1,
      tenantIsolationMode: "INTERNAL_ONLY"
    });
    assert.equal(res.success, false);
    if (!res.success) {
      assert.match(res.error.message, /auditRetentionDays.*tr-reg-1/);
    }
    assert.equal(sent[0]?.method, "POST");
    assert.equal(sent[0]?.url, "http://api/api/v1/regimes");
    assert.ok(sent[0]?.headers["Idempotency-Key"]);
  } finally {
    globalThis.fetch = original;
  }
});
