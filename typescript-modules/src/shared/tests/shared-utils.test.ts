import { test } from "node:test";
import assert from "node:assert/strict";
import { keyForAttempt, newIdempotencyKey } from "../utils.keys";
import { safeHttpUrl } from "../utils.url";
import { shouldClearPick, shouldFillDerived } from "../utils.picks";

const none: ReadonlySet<string> = new Set();

test("clearing rule: clears only an absent value from a clean, loaded list", () => {
  const base = { value: "x", offered: false, listLoaded: true, listError: "", recentlyCreated: none };
  assert.equal(shouldClearPick(base), true);
  assert.equal(shouldClearPick({ ...base, offered: true }), false);
  assert.equal(shouldClearPick({ ...base, listError: "HTTP 500" }), false);
  assert.equal(shouldClearPick({ ...base, listLoaded: false }), false);
  assert.equal(shouldClearPick({ ...base, recentlyCreated: new Set(["x"]) }), false);
  assert.equal(shouldClearPick({ ...base, value: "" }), false);
});

test("derived field fills only while untouched or empty", () => {
  assert.equal(shouldFillDerived(8080, false), true);
  assert.equal(shouldFillDerived(9000, true), false);
  assert.equal(shouldFillDerived("", true), true);
});

test("newIdempotencyKey is a unique uuid-shaped key", () => {
  const a = newIdempotencyKey();
  assert.match(a, /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/);
  assert.notEqual(a, newIdempotencyKey());
});

test("newIdempotencyKey works without crypto.randomUUID (plain-http hosts)", () => {
  const original = Object.getOwnPropertyDescriptor(globalThis, "crypto");
  try {
    for (const fake of [{ getRandomValues: (b: Uint8Array) => b.fill(7) }, undefined]) {
      Object.defineProperty(globalThis, "crypto", { value: fake, configurable: true });
      assert.match(newIdempotencyKey(), /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/);
    }
  } finally {
    if (original) Object.defineProperty(globalThis, "crypto", original);
  }
});

test("safeHttpUrl lets only http(s) become links", () => {
  assert.ok(safeHttpUrl("https://example.org/run/1"));
  assert.ok(safeHttpUrl("http://svc.local:8080"));
  assert.equal(safeHttpUrl("javascript:alert(1)"), null);
  assert.equal(safeHttpUrl("data:text/html,x"), null);
  assert.equal(safeHttpUrl("not a url"), null);
  assert.equal(safeHttpUrl(""), null);
});

test("keyForAttempt reuses a key until the attempt is cleared", () => {
  const store = new Map<string, string>();
  const first = keyForAttempt(store, "deploy");
  assert.equal(keyForAttempt(store, "deploy"), first);
  assert.notEqual(keyForAttempt(store, "rollback-1"), first);
  store.delete("deploy");
  assert.notEqual(keyForAttempt(store, "deploy"), first);
});
