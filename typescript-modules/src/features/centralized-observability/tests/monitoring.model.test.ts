import test from "node:test";
import assert from "node:assert/strict";
import { buildRequest, fieldsOf, isNotConfigured, resultOf, tableOf, type Operation } from "../models/monitoring.model";

const op = (method: string, path: string): Operation => ({ id: "x", source: "s", group: "g", title: "t", method, path, params: [{ name: "q", required: true }], configured: true });

test("buildRequest fills the path, then the query or the body", () => {
  assert.equal(buildRequest(op("GET", "/a/{id}"), { id: "a/b", q: "x y", empty: "" }).path, "/a/a%2Fb?q=x+y");
  assert.equal(buildRequest(op("POST", "/a"), { q: "{\"n\":1}", name: "{x" }).body, "{\"q\":{\"n\":1},\"name\":\"{x\"}");
  assert.deepEqual(fieldsOf(op("GET", "/a/{id}")).map((f) => f.name), ["id", "q"]);
});

test("answers become a table only for a list of objects", () => {
  assert.deepEqual(tableOf(resultOf({ contentType: "application/json", body: [{ a: 1 }, { b: 2 }] }))?.columns, ["a", "b"]);
  assert.equal(tableOf(resultOf({ contentType: "text/plain", body: "up 1" })), null);
  assert.equal(tableOf([1, 2]), null);
});

test("not configured is read from the problem rule", () => {
  assert.equal(isNotConfigured({ errors: [{ rule: "SOURCE_NOT_CONFIGURED" }] }), true);
  assert.equal(isNotConfigured({ code: "OTHER" }), false);
});
