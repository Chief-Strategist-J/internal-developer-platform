import assert from "node:assert/strict";
import test from "node:test";
import { CREATE_OPTION_VALUE, newValueError, uniqueValues, withCreateOption } from "../../../shared/utils.create";
import { NANOS_PER_SECOND, buildPlanInput, planFormError, type PlanFormValues } from "../models/deployment-strategies.plan-form";
import { rolloutTargetFromRun } from "../models/deployment-strategies.run-option";

const filled: PlanFormValues = { name: " p ", strategyType: "CANARY", weightPct: 10, pauseSeconds: 5, metrics: ["m"], failureThreshold: 0.1, minSamples: 3, replicas: 2 };

test("planFormError requires name, numbers and metrics", () => {
  assert.notEqual(planFormError({ ...filled, name: " " }), "");
  assert.notEqual(planFormError({ ...filled, replicas: "" }), "");
  assert.notEqual(planFormError({ ...filled, metrics: [] }), "");
  assert.equal(planFormError(filled), "");
});

test("buildPlanInput converts seconds to nanoseconds and trims the name", () => {
  const input = buildPlanInput(filled);
  assert.equal(input.name, "p");
  assert.equal(input.steps[0]?.pauseDuration, 5 * NANOS_PER_SECOND);
  assert.equal(input.replicas, 2);
});

test("create option helpers", () => {
  assert.equal(withCreateOption([{ value: "a", label: "A" }], "+ New").at(-1)?.value, CREATE_OPTION_VALUE);
  assert.notEqual(newValueError("A", ["a"]), "");
  assert.notEqual(newValueError(" ", []), "");
  assert.equal(newValueError("b", ["a"]), "");
  assert.deepEqual(uniqueValues(["a", "b"], ["b", ""], ["c"]), ["a", "b", "c"]);
});

test("rolloutTargetFromRun prefers the run and falls back to trimmed manual input", () => {
  assert.deepEqual(rolloutTargetFromRun({ id: "1", label: "l", workloadId: "w", targetImage: "i" }, "x", "y"), { workloadId: "w", targetImage: "i" });
  assert.deepEqual(rolloutTargetFromRun(undefined, " x ", " y "), { workloadId: "x", targetImage: "y" });
});

import { derivedNumberValue, FORM_DERIVED_NUMBERS, FORM_FIELD_SOURCES, optionsForFormField, parseListOptions } from "../../../shared/backend-lists";

test("parseListOptions reads arrays, items and envelopes and drops duplicates", () => {
  assert.deepEqual(parseListOptions("services", { data: [{ name: "a" }, { name: "a" }, { name: "b" }] }).map((o) => o.value), ["a", "b"]);
  assert.deepEqual(parseListOptions("reasons", { data: { items: [{ code: "c", label: "C" }] } }), [{ value: "c", label: "C" }]);
  assert.deepEqual(parseListOptions("namespaces", ["x"]).map((o) => o.value), ["x"]);
});

test("image digest options follow the chosen repository", () => {
  const rows = [{ image_repository: "r1", image_digest: "d1" }, { image_repository: "r2", image_digest: "d2" }];
  const src = FORM_FIELD_SOURCES["/api/v1/deployments"]!["image_digest"]!;
  assert.deepEqual(optionsForFormField(src, rows, { image_repository: "r1" }).map((o) => o.value), ["d1"]);
  assert.deepEqual(optionsForFormField(src, rows, {}), []);
});

test("derived numbers: replicas from the plan, port from the latest run", () => {
  const spec = FORM_DERIVED_NUMBERS["/api/v1/deployments"]!;
  assert.equal(derivedNumberValue(spec["replicas"]!, [{ name: "p", replicas: 3 }], { strategy: "p" }), 3);
  assert.equal(derivedNumberValue(spec["port"]!, [{ service_name: "s", port: 80, created_at: "1" }, { service_name: "s", port: 90, created_at: "2" }], { service_name: "s" }), 90);
  assert.equal(derivedNumberValue(spec["port"]!, [], { service_name: "s" }), undefined);
});
