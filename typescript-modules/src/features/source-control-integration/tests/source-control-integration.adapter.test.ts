import { test } from "node:test";
import assert from "node:assert/strict";
import { SourceControlHttpAdapter } from "../adapter/source-control-integration.adapter";

test("connections use the backend field names in both directions", async () => {
  const wire = { connectionId: "scc_1", provider: "github", name: "github", baseUrl: "https://api.github.com", authScheme: "token", state: "ACTIVE", version: 2 };
  let sent: Record<string, unknown> = {};
  globalThis.fetch = async (_url, init) => {
    sent = JSON.parse(String(init?.body));
    return new Response(JSON.stringify({ success: true, data: wire }), { status: 201 });
  };
  const res = await new SourceControlHttpAdapter("").createConnection("t", { name: "github", providerType: "github", authScheme: "token", baseUrl: "", credentialRef: "source-control/github" });
  assert.deepEqual(sent, { name: "github", provider: "github", authScheme: "token", baseUrl: "", credentialRefs: { token: "source-control/github" } });
  assert.ok(res.success && res.data.publicId === "scc_1" && res.data.providerType === "github" && res.data.version === "2");
});
