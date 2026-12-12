import assert from "node:assert/strict";
import test from "node:test";
import { PlatformAuditTrailHttpAdapter } from "../adapter/platform-audit-trail.adapter";

function makeToken(tenantId: string): string {
  const payload = Buffer.from(JSON.stringify({ tenantId })).toString("base64url");
  return `hdr.${payload}.sig`;
}

test("listEvents fetches /api/v1/audit/events with cursor, Authorization, X-Tenant-Id, and parses page", async () => {
  const sent: Array<{ url: string; headers: Record<string, string> }> = [];
  const original = globalThis.fetch;
  globalThis.fetch = (async (url: string | URL | Request, init?: RequestInit) => {
    sent.push({ url: String(url), headers: (init?.headers ?? {}) as Record<string, string> });
    return new Response(JSON.stringify({
      data: [{
        id: "evt_1",
        type: "platform.secret.created",
        source: "secrets-management",
        subject: "sec_1",
        time: "2026-12-12T00:00:00Z",
        tier: 0,
        correlationId: "corr-1",
        redacted: true,
        data: {
          actor: { subject_id: "alice", tenant_id: "t-aud" },
          action: { service: "secrets", method: "POST", verb: "create" },
          target: { type: "secret", resource_id: "sec_1", tenant_id: "t-aud" },
          outcome: { status: "success", http_code: 201 }
        }
      }],
      meta: { page: { nextCursor: "cur-9", hasMore: true } }
    }), { status: 200 });
  }) as typeof fetch;
  try {
    const adapter = new PlatformAuditTrailHttpAdapter("http://api");
    const res = await adapter.listEvents(makeToken("t-aud"), "cur-1");
    assert.equal(res.success, true);
    if (res.success) {
      assert.equal(res.data.items.length, 1);
      assert.equal(res.data.items[0]?.redacted, true);
      assert.equal(res.data.nextCursor, "cur-9");
      assert.equal(res.data.hasMore, true);
    }
    const call = sent[0];
    assert.ok(call);
    assert.equal(call.url, "http://api/api/v1/audit/events?cursor=cur-1");
    assert.equal(call.headers["X-Tenant-Id"], "t-aud");
    assert.match(call.headers["Authorization"] ?? "", /^Bearer /);
  } finally {
    globalThis.fetch = original;
  }
});

test("listEvents surfaces unavailable or forbidden errors with traceId", async () => {
  const original = globalThis.fetch;
  globalThis.fetch = (async () => {
    return new Response(JSON.stringify({ code: "FORBIDDEN", detail: "missing audit:read", traceId: "tr-aud-403" }), { status: 403 });
  }) as typeof fetch;
  try {
    const adapter = new PlatformAuditTrailHttpAdapter("http://api");
    const res = await adapter.listEvents(makeToken("t-aud"));
    assert.equal(res.success, false);
    if (!res.success) {
      assert.match(res.error.message, /missing audit:read.*tr-aud-403/);
    }
  } finally {
    globalThis.fetch = original;
  }
});
