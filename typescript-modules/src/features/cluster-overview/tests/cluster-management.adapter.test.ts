import { test } from "node:test";
import assert from "node:assert/strict";
import { ClusterManagementHttpAdapter } from "../adapter/cluster-management.adapter";
import { itemsOf, parseEnvLines, parseKeyValueLines, parsePortLines, parseWords, stripSecretValues, toCreateResult } from "../controller/cluster-management.helpers";

test("form parsers, create result and the secret stripper", () => {
  assert.deepEqual(parseKeyValueLines("a=1\nb=x=y"), { a: "1", b: "x=y" });
  assert.equal(parseKeyValueLines("novalue"), null);
  assert.deepEqual(parsePortLines("80:8080/udp\n443"), [{ port: 80, targetPort: 8080, protocol: "UDP" }, { port: 443 }]);
  assert.equal(parsePortLines("x"), null);
  assert.equal(parsePortLines("70000"), null);
  assert.deepEqual(parseWords(" ls  -la "), ["ls", "-la"]);
  assert.equal(parseWords("  "), null);
  assert.deepEqual(stripSecretValues({ name: "s", data: { k: "v" }, nested: { stringData: {}, ok: 1 } }), { name: "s", nested: { ok: 1 } });
  assert.deepEqual(itemsOf(undefined), []);
  const made = toCreateResult({ ok: true, data: { kind: "Deployment", namespace: "ns", name: "a" } }, "Workload", true);
  assert.deepEqual(made.ok && made.data, { kind: "Deployment", namespace: "ns", name: "a", dryRun: true, created: false });
});

test("parseEnvLines builds EnvVarRef values and references, rejecting malformed lines", () => {
  assert.deepEqual(parseEnvLines("A=1\nB=configmap:cm/k\nC=secret:s/k"), [
    { name: "A", value: "1" }, { name: "B", configMapRef: "cm", key: "k" }, { name: "C", secretRef: "s", key: "k" }
  ]);
  assert.equal(parseEnvLines("novalue"), null);
});

test("ClusterManagementHttpAdapter.network calls GET /api/v1/clusters/{clusterId}/network without query params", async () => {
  let seenUrl = "";
  let seenAuth = "";
  const original = globalThis.fetch;
  globalThis.fetch = (async (input: URL | RequestInfo, init?: RequestInit) => {
    seenUrl = String(input);
    seenAuth = (init?.headers as Record<string, string>)?.Authorization ?? "";
    return new Response(JSON.stringify({
      success: true,
      statusCode: 200,
      data: {
        clusterId: "prod-1",
        partial: false,
        nodes: [{
          node: "node-1",
          observedAt: "2026-12-31T00:00:00Z",
          interfaces: [{ name: "eth0", rxBytes: 1000, txBytes: 2000, rxErrors: 0, txErrors: 1 }]
        }]
      },
      meta: {}
    }), { status: 200, headers: { "Content-Type": "application/json" } });
  }) as typeof fetch;
  try {
    const adapter = new ClusterManagementHttpAdapter("https://api.example", "tok", "prod-1");
    const res = await adapter.network();
    assert.equal(seenUrl, "https://api.example/api/v1/clusters/prod-1/network");
    assert.equal(seenAuth, "Bearer tok");
    assert.equal(res.ok, true);
    if (res.ok) {
      assert.equal(res.data.clusterId, "prod-1");
      assert.equal(res.data.partial, false);
      assert.equal(res.data.nodes[0]?.interfaces[0]?.rxBytes, 1000);
    }
  } finally {
    globalThis.fetch = original;
  }
});
