import assert from "node:assert/strict";
import test from "node:test";
import { KINDS, routingUrl, toBody, toDraft } from "../models/routing.model";

test("urls fill path ids and drop empty query values", () => {
  assert.equal(routingUrl("/a/{clusterId}/b/{id}", { clusterId: "c 1", id: "x" }, { state: "", cluster: "k" }), "/a/c%201/b/x?cluster=k");
});

test("a form draft keeps only filled fields and round trips", () => {
  const fields = KINDS[2]!.fields;
  const body = toBody(fields, { name: "r", host: "svc", subsets: [{ name: "v1", labels: "version=v1" }], trafficPolicy: { maxConnections: "", outlier: {} } });
  assert.deepEqual(body, { name: "r", host: "svc", subsets: [{ name: "v1", labels: { version: "v1" } }] });
  assert.deepEqual(toBody(fields, toDraft(fields, body)), body);
});
