import { test } from "node:test";
import assert from "node:assert/strict";
import { moduleInputs, placeFieldErrors } from "../models/infrastructure-as-code.model";

test("moduleInputs sends only declared, filled inputs in their declared types", () => {
  const specs = [
    { Name: "data_class", Type: "string", Required: true },
    { Name: "ha", Type: "bool", Required: false },
    { Name: "nodes", Type: "int", Required: false },
    { Name: "schedule", Type: "string", Required: false }
  ];
  assert.deepEqual(moduleInputs(specs, { data_class: "internal", ha: "false", nodes: "3", region: "x" }), { data_class: "internal", ha: false, nodes: 3 });
});

test("placeFieldErrors keeps errors that match no field", () => {
  const { byPointer, unmatched } = placeFieldErrors(
    [{ pointer: "/inputs/data_class", detail: "required" }, { pointer: "/inputs/region", detail: "not a module input" }],
    ["/inputs/data_class"]
  );
  assert.equal(byPointer["/inputs/data_class"], "required");
  assert.deepEqual(unmatched.map((e) => e.pointer), ["/inputs/region"]);
});
