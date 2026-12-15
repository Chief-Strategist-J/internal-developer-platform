import { test } from "node:test";
import assert from "node:assert/strict";
import { hasMoreRows, mergePages, pageFromEnvelope, pageParams, safeHttpUrl } from "../controller/cluster-overview.helpers";
import { CLUSTER_PAGE_LIMIT, CURSOR_PARAM, LIMIT_PARAM } from "../models/cluster-overview.model";

test("pageParams always sends the API page cap and adds the cursor only when following one", () => {
  assert.deepEqual(pageParams(), { [LIMIT_PARAM]: String(CLUSTER_PAGE_LIMIT) });
  assert.deepEqual(pageParams(""), { [LIMIT_PARAM]: String(CLUSTER_PAGE_LIMIT) });
  assert.deepEqual(pageParams("abc.def"), { [LIMIT_PARAM]: String(CLUSTER_PAGE_LIMIT), [CURSOR_PARAM]: "abc.def" });
  assert.equal(LIMIT_PARAM, "limit");
  assert.equal(CURSOR_PARAM, "cursor");
});

test("pageFromEnvelope reads meta.page and tolerates a missing or malformed envelope", () => {
  assert.deepEqual(pageFromEnvelope({ meta: { page: { hasMore: true, nextCursor: "c1" } } }), { hasMore: true, nextCursor: "c1" });
  assert.deepEqual(pageFromEnvelope({ meta: { page: { hasMore: false } } }), { hasMore: false });
  assert.deepEqual(pageFromEnvelope(null), { hasMore: false });
  assert.deepEqual(pageFromEnvelope({ meta: { page: { hasMore: "yes", nextCursor: 5 } } }), { hasMore: false });
});

test("hasMoreRows is true when the API has another page or the source was truncated", () => {
  assert.equal(hasMoreRows({ hasMore: true }), true);
  assert.equal(hasMoreRows({ truncated: true }), true);
  assert.equal(hasMoreRows({}), false);
  assert.equal(hasMoreRows(null), false);
});

test("mergePages appends a further page and takes the newest paging state", () => {
  const merged = mergePages<{ items: number[]; hasMore?: boolean; nextCursor?: string }>({ items: [1, 2], hasMore: true, nextCursor: "c1" }, { items: [3], hasMore: false });
  assert.deepEqual(merged, { items: [1, 2, 3], hasMore: false });
  assert.deepEqual(mergePages({ name: "a" }, { name: "b" }), { name: "b" });
});

test("cluster-overview keeps using the shared safeHttpUrl", () => {
  assert.equal(safeHttpUrl("javascript:alert(1)"), null);
  assert.ok(safeHttpUrl("https://example.org"));
});
