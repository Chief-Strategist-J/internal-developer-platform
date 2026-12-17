import { test } from "node:test";
import assert from "node:assert/strict";
import { ClusterManagementHttpAdapter } from "../adapter/cluster-management.adapter";
import { itemsOf, parseEnvLines, parseKeyValueLines, parsePortLines, parseWords, stripSecretValues, toCreateResult } from "../controller/cluster-management.helpers";

type Seen = { url: string; init: RequestInit };
function stub(status: number, body: unknown, headers: Record<string, string> = {}) {
  const seen: Seen[] = [];
  globalThis.fetch = (async (url: string, init: RequestInit) => { seen.push({ url, init }); return new Response(JSON.stringify(body), { status, headers }); }) as typeof fetch;
  return seen;
}
const api = new ClusterManagementHttpAdapter("http://h", "tok", "c 1");
const meta = { requestId: "r1", timestamp: "t", executionTimeMs: 1, apiVersion: "v1", traceId: "t1", correlationId: "c1" };

test("paths, methods and headers follow the contract", async () => {
  const seen = stub(200, { success: true, statusCode: 200, data: {}, meta });
  await api.scaleWorkload({ kind: "Deployment", namespace: "ns", name: "a" }, { replicas: 2 }, "k1");
  await api.updateMetadata({ displayName: "x" }, "k2", "\"v1\"");
  await api.checkNamespace({ name: "n" }, "k3");
  await api.podLogs({ namespace: "ns", podName: "p" }, { tailLines: 50, timestamps: true, previous: false });
  await api.drain("n1", { dryRun: true, force: false }, "k4");
  await api.rollbackWorkload({ kind: "Deployment", namespace: "ns", name: "a" }, { revision: 3 }, "k5");
  await api.execPod({ namespace: "ns", podName: "p" }, { command: ["ls"], tty: false }, "k6");
  const [scale, patch, dry, logs, drain, rollback, exec] = seen;
  assert.equal(scale?.url, "http://h/api/v1/clusters/c%201/workloads/Deployment/ns/a/scale");
  assert.equal(scale?.init.method, "POST");
  assert.equal((scale?.init.headers as Record<string, string>)["Idempotency-Key"], "k1");
  assert.equal(patch?.init.method, "PATCH");
  assert.equal((patch?.init.headers as Record<string, string>)["If-Match"], "\"v1\"");
  assert.match(dry?.url ?? "", /\/namespaces\?dryRun=true$/);
  assert.match(logs?.url ?? "", /logs\?tailLines=50&timestamps=true&previous=false$/);
  assert.equal(drain?.init.body, JSON.stringify({ dryRun: true, force: false }));
  assert.equal(rollback?.init.body, JSON.stringify({ revision: 3 }));
  assert.equal(exec?.init.body, JSON.stringify({ command: ["ls"], tty: false }));
});

test("success returns data with meta.page merged into the list page, the ids and the ETag", async () => {
  stub(200, { success: true, statusCode: 200, data: { items: [{ name: "n" }], truncated: false, partial: false }, meta: { ...meta, page: { hasMore: true, nextCursor: "abc" } } }, { ETag: "\"e1\"" });
  const res = await api.nodes();
  assert.equal(res.ok, true);
  if (res.ok) {
    const page = res.data as { hasMore?: boolean; nextCursor?: string };
    assert.deepEqual([page.hasMore, page.nextCursor, res.ids?.traceId, res.ids?.correlationId, res.etag], [true, "abc", "t1", "c1", "\"e1\""]);
  }
});

test("list calls add limit and cursor only when continuing a page", async () => {
  const seen = stub(200, { data: { items: [], truncated: false, partial: false } });
  await api.nodes();
  await api.nodes("abc");
  assert.ok(!seen[0]?.url.includes("?"));
  assert.match(seen[1]?.url ?? "", /cursor=abc/);
});

test("problem responses keep code, status and the trace, request and correlation ids, with header fallback", async () => {
  stub(403, { detail: "exec is off", code: "FORBIDDEN", traceId: "bt", requestId: "br" }, { "X-Trace-Id": "ht", "X-Correlation-Id": "hc" });
  const res = await api.execPod({ namespace: "ns", podName: "p" }, { command: ["ls"] }, "k");
  assert.equal(res.ok, false);
  if (!res.ok) assert.deepEqual([res.problem, res.status, res.code, res.traceId, res.requestId, res.correlationId], ["exec is off", 403, "FORBIDDEN", "bt", "br", "hc"]);
});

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
