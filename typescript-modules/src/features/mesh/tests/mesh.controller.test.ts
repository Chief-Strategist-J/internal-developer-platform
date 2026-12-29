import assert from "node:assert/strict";
import test from "node:test";
import { MeshHttpAdapter } from "../adapter/mesh.adapter";
import { MeshController } from "../controller/mesh.controller";
import { CLUSTER_PANELS, OBSERVABILITY_PANELS, meshUrl, sections, telemetryGap } from "../models/mesh.model";
import { MeshState } from "../state/mesh.state";

const target = { clusterId: "local", minutes: "15", serviceId: "YS9i" };

test("reset clears the state flags", () => {
  const state = new MeshState();
  state.hasError = true;
  new MeshController(state, new MeshHttpAdapter("")).reset();
  assert.equal(state.hasError, false);
});

test("panel URLs carry the window or the time range", () => {
  const now = new Date("2026-01-01T01:00:00.000Z");
  assert.equal(meshUrl(CLUSTER_PANELS[0]!.path, target), "/api/v1/clusters/local/mesh");
  assert.match(meshUrl("/x/{id}", target, "window"), /^\/x\/YS9i\?window=900$/);
  const range = meshUrl(OBSERVABILITY_PANELS[0]!.path, target, "range", now);
  assert.match(range, /from=2026-01-01T00%3A45%3A00.000Z&to=2026-01-01T01%3A00%3A00.000Z$/);
});

test("nested fields are shown one by one and a telemetry gap is named", () => {
  const data = { telemetry: { collected: false, reason: "no metrics" }, byResponseCode: {} };
  assert.deepEqual(sections(data).fields, [["telemetry.collected", "false"], ["telemetry.reason", "no metrics"], ["byResponseCode", "{}"]]);
  assert.equal(telemetryGap(data), "no metrics");
});

test("a missing number is shown as not collected, never as zero", () => {
  assert.deepEqual(sections({ errorRatio: null, edges: [] }), { fields: [["errorRatio", "not collected"]], tables: [["edges", []]] });
});
