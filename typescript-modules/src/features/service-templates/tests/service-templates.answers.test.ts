import assert from "node:assert/strict";
import test from "node:test";
import { parseAnswers } from "../ui/service-templates.overview";
import { POLICY_FIELDS, emptyPolicyFields } from "../ui/template-policy.form";

test("parseAnswers keeps '=' inside a value and drops blank pairs", () => {
  assert.deepEqual(parseAnswers(" port=8080, query=a=b, "), [{ key: "port", value: "8080" }, { key: "query", value: "a=b" }]);
  assert.deepEqual(parseAnswers(""), []);
});

test("an unsaved policy lists every required field as empty, and no optional one", () => {
  assert.deepEqual(emptyPolicyFields({}), POLICY_FIELDS.filter((f) => !f.optional).map((f) => f.key));
  assert.ok(emptyPolicyFields({ allowedRuntimes: [] }).includes("allowedRuntimes"));
  assert.ok(!emptyPolicyFields({ defaultReplicas: 2 }).includes("defaultReplicas"));
});
