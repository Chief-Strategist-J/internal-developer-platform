import { test } from "node:test";
import assert from "node:assert/strict";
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
