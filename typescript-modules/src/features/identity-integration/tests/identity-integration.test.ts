import assert from "node:assert/strict";
import test from "node:test";
import { IdentityIntegrationHttpAdapter } from "../adapter/identity-integration.adapter";

function makeToken(tenantId: string): string {
  const payload = Buffer.from(JSON.stringify({ tenantId })).toString("base64url");
  return `hdr.${payload}.sig`;
}

test("listIssuers parses issuer array and sends X-Tenant-Id header", async () => {
  const sent: Array<{ url: string; headers: Record<string, string> }> = [];
  const original = globalThis.fetch;
  globalThis.fetch = (async (url: string | URL | Request, init?: RequestInit) => {
    sent.push({ url: String(url), headers: (init?.headers ?? {}) as Record<string, string> });
    return new Response(JSON.stringify({
      data: [{
        id: "iss_1",
        publicId: "iss_1",
        tenantId: "t-id",
        issuerUrl: "https://accounts.google.com",
        clientId: "cid-1",
        allowedAlgs: ["RS256"],
        mfaRequiredProd: true,
        externalParty: false,
        version: 1
      }]
    }), { status: 200 });
  }) as typeof fetch;
  try {
    const adapter = new IdentityIntegrationHttpAdapter("http://api");
    const res = await adapter.listIssuers(makeToken("t-id"));
    assert.equal(res.success, true);
    if (res.success) {
      assert.equal(res.data.length, 1);
      assert.equal(res.data[0]?.clientId, "cid-1");
    }
    const call = sent[0];
    assert.ok(call);
    assert.equal(call.url, "http://api/api/v1/identity/issuers");
    assert.equal(call.headers["X-Tenant-Id"], "t-id");
  } finally {
    globalThis.fetch = original;
  }
});

test("approveGroupMapping sends If-Match and Idempotency-Key and handles 412 error", async () => {
  const sent: Array<{ url: string; headers: Record<string, string>; body: string }> = [];
  const original = globalThis.fetch;
  globalThis.fetch = (async (url: string | URL | Request, init?: RequestInit) => {
    sent.push({
      url: String(url),
      headers: (init?.headers ?? {}) as Record<string, string>,
      body: typeof init?.body === "string" ? init.body : ""
    });
    return new Response(JSON.stringify({ code: "PRECONDITION_FAILED", detail: "ETag mismatch", traceId: "tr-id-412" }), { status: 412 });
  }) as typeof fetch;
  try {
    const adapter = new IdentityIntegrationHttpAdapter("http://api");
    const res = await adapter.approveGroupMapping(makeToken("t-id"), "grp_1", 3);
    assert.equal(res.success, false);
    if (!res.success) {
      assert.match(res.error.message, /ETag mismatch.*tr-id-412/);
    }
    const call = sent[0];
    assert.ok(call);
    assert.equal(call.url, "http://api/api/v1/identity/group-mappings:approve");
    assert.equal(call.headers["If-Match"], '"3"');
    assert.ok(call.headers["Idempotency-Key"]);
    assert.deepEqual(JSON.parse(call.body), { tenantId: "t-id", id: "grp_1", expectedVersion: 3 });
  } finally {
    globalThis.fetch = original;
  }
});
