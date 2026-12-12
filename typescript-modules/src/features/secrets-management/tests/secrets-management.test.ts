import assert from "node:assert/strict";
import test from "node:test";
import { SecretsManagementHttpAdapter } from "../adapter/secrets-management.adapter";

test("changes send the version seen and a failure names its trace", async () => {
  const sent: Array<{ url: string; headers: Record<string, string> }> = [];
  const original = globalThis.fetch;
  globalThis.fetch = (async (url: string, init: RequestInit) => {
    sent.push({ url, headers: init.headers as Record<string, string> });
    return new Response(JSON.stringify({ code: "PRECONDITION_FAILED", traceId: "abc123" }), { status: 412 });
  }) as typeof fetch;
  try {
    const res = await new SecretsManagementHttpAdapter("http://api").putVersion("t", { publicId: "sec_1", path: "a", version: 2, state: "active", updatedAt: "" }, "v");
    assert.equal(sent[0]!.url, "http://api/api/v1/secrets:put-version");
    assert.equal(sent[0]!.headers["If-Match"], "\"2\"");
    assert.ok(sent[0]!.headers["Idempotency-Key"]);
    assert.match(res.success ? "" : res.error.message, /Reload.*abc123/);
  } finally {
    globalThis.fetch = original;
  }
});
