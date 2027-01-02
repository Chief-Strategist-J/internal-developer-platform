import assert from "node:assert/strict";
import test from "node:test";
import { filterFromSearch, filterParams, formatMs, formatWindow, type OverviewFilter } from "../models/overview.model";

test("a shared link restores the same filter", () => {
  const filter: OverviewFilter = { environment: "production", cluster: "c1", serviceIds: ["a", "b"], timeRange: "7d" };
  assert.deepEqual(filterFromSearch(`?${filterParams(filter)}`), filter);
  assert.equal(filterFromSearch("?range=2y").timeRange, "24h");
});

test("no sample reads Unknown, never zero", () => {
  assert.equal(formatMs(null), "Unknown");
  assert.equal(formatMs(341), "341 ms");
  assert.equal(formatMs(1800), "1.8 s");
  assert.equal(formatWindow(300), "5 min");
});
