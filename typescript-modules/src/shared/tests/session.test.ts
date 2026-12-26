import { test } from "node:test";
import assert from "node:assert/strict";
import { providerStep, RENEW_EARLY_MS } from "../../app/session";

test("a provider session is redirected once, then kept until it expires", () => {
  const now = Date.now();
  const due = { token: "t", until: now + RENEW_EARLY_MS / 2, provider: true };
  assert.equal(providerStep({ ...due, until: now + RENEW_EARLY_MS * 2 }, now), "adopt");
  assert.equal(providerStep(due, now), "redirect");
  assert.equal(providerStep({ ...due, until: now - 1 }, now), "redirect");
  assert.equal(providerStep({ ...due, tried: true }, now), "wait");
  assert.equal(providerStep({ ...due, tried: true, until: now - 1 }, now), "end");
  assert.equal(providerStep(null, now), "end");
});
