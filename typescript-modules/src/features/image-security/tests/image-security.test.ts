import assert from "node:assert/strict";
import test from "node:test";
import { ImageSecurityHttpAdapter } from "../adapter/image-security.adapter";

function makeToken(tenantId: string): string {
  const payload = Buffer.from(JSON.stringify({ tenantId })).toString("base64url");
  return `hdr.${payload}.sig`;
}

test("listInventory requests tenantId query and parses items and nextCursor", async () => {
  const sent: Array<{ url: string; headers: Record<string, string> }> = [];
  const original = globalThis.fetch;
  globalThis.fetch = (async (url: string | URL | Request, init?: RequestInit) => {
    sent.push({ url: String(url), headers: (init?.headers ?? {}) as Record<string, string> });
    return new Response(JSON.stringify({
      data: {
        items: [{
          id: "inv_1",
          tenantId: "t-img",
          clusterId: "prod-1",
          namespace: "apps",
          workloadName: "api",
          slot: "CONTAINER",
          imageDigest: "sha256:abc",
          lastScannedAt: "2026-12-12T00:00:00Z"
        }]
      },
      meta: { page: { nextCursor: "cur-2" } }
    }), { status: 200 });
  }) as typeof fetch;
  try {
    const adapter = new ImageSecurityHttpAdapter("http://api");
    const res = await adapter.listInventory(makeToken("t-img"));
    assert.equal(res.success, true);
    if (res.success) {
      assert.equal(res.data.items.length, 1);
      assert.equal(res.data.nextCursor, "cur-2");
    }
    const call = sent[0];
    assert.ok(call);
    assert.equal(call.url, "http://api/api/v1/image-security/inventory?tenantId=t-img");
    assert.equal(call.headers["X-Tenant-Id"], "t-img");
  } finally {
    globalThis.fetch = original;
  }
});

test("assessScan hits mode endpoint and surfaces RULE_VIOLATED 422 problem", async () => {
  const sent: Array<{ url: string; method: string; headers: Record<string, string> }> = [];
  const original = globalThis.fetch;
  globalThis.fetch = (async (url: string | URL | Request, init?: RequestInit) => {
    sent.push({
      url: String(url),
      method: init?.method ?? "GET",
      headers: (init?.headers ?? {}) as Record<string, string>
    });
    return new Response(JSON.stringify({ code: "RULE_VIOLATED", detail: "PRIO_0 CVE detected", traceId: "tr-img-422" }), { status: 422 });
  }) as typeof fetch;
  try {
    const adapter = new ImageSecurityHttpAdapter("http://api");
    const res = await adapter.assessScan(makeToken("t-img"), {
      imageDigest: "sha256:bad",
      imageRepository: "gcr.io/org/app",
      namespace: "prod",
      vulnerabilities: []
    }, "cloud-gcp");
    assert.equal(res.success, false);
    if (!res.success) {
      assert.match(res.error.message, /PRIO_0 CVE detected.*tr-img-422/);
    }
    const call = sent[0];
    assert.ok(call);
    assert.equal(call.method, "POST");
    assert.equal(call.url, "http://api/api/v1/image-security/scans:cloud-gcp");
    assert.ok(call.headers["Idempotency-Key"]);
  } finally {
    globalThis.fetch = original;
  }
});
