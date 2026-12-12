import assert from "node:assert/strict";
import test from "node:test";
import { EnvironmentManagementHttpAdapter } from "../adapter/environment-management.adapter";

test("listEnvironments hits /v1/environments with bearer auth", async () => {
  const sent: Array<{ url: string; headers: Record<string, string> }> = [];
  const original = globalThis.fetch;
  globalThis.fetch = (async (url: string, init: RequestInit) => {
    sent.push({ url, headers: init.headers as Record<string, string> });
    return new Response(
      JSON.stringify({
        success: true,
        data: [
          {
            env_uid: "env-1",
            tenant_ref: "t1",
            app_ref: "payments",
            type_ref: "staging",
            class_ref: "nonprod",
            mode: "create",
            regions: ["us-central1"],
            project_ids: { "us-central1": "proj-1" },
            state: "READY",
            version: 1,
            created_at: "2026-01-01T00:00:00Z",
            updated_at: "2026-01-01T00:00:00Z"
          }
        ]
      }),
      { status: 200 }
    );
  }) as typeof fetch;
  try {
    const res = await new EnvironmentManagementHttpAdapter("http://api").listEnvironments("tok");
    const req = sent[0];
    assert.ok(req);
    assert.equal(req.url, "http://api/v1/environments");
    assert.equal(req.headers["Authorization"], "Bearer tok");
    assert.equal(res.success, true);
    if (res.success) {
      assert.equal(res.data[0]?.env_uid, "env-1");
      assert.equal(res.data[0]?.state, "READY");
    }
  } finally {
    globalThis.fetch = original;
  }
});

test("initializeProject parses /api/v1/projects:initialize and sends Idempotency-Key", async () => {
  const sent: Array<{ url: string; headers: Record<string, string> }> = [];
  const original = globalThis.fetch;
  globalThis.fetch = (async (url: string, init: RequestInit) => {
    sent.push({ url, headers: init.headers as Record<string, string> });
    return new Response(JSON.stringify({ detail: "parentResource required" }), { status: 400 });
  }) as typeof fetch;
  try {
    const res = await new EnvironmentManagementHttpAdapter("http://api").initializeProject("tok", {
      tenantId: "t1",
      gcpProjectId: "gcp-1",
      mode: "CREATE_NEW"
    });
    const req = sent[0];
    assert.ok(req);
    assert.equal(req.url, "http://api/api/v1/projects:initialize");
    assert.ok(req.headers["Idempotency-Key"]);
    assert.equal(res.success, false);
    if (!res.success) {
      assert.match(res.error.message, /parentResource required/);
    }
  } finally {
    globalThis.fetch = original;
  }
});
