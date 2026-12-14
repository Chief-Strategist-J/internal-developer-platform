import { test } from "node:test";
import assert from "node:assert/strict";
import { toSnapshot } from "../../../shared/cluster-inventory";
import { kindFor, optionsFor } from "../../../shared/ref-options";

const wire = { cluster: "kind", truncated: false, scanned_at: "2026-01-01T00:00:00Z", workloads: [{ namespace: "dev", name: "api", image: "reg/api@sha256:22", desired: 2, ready: 2, managed: true, commit_sha: "abc" }] };

test("the inventory keeps recorded code details", () => {
  const [app] = toSnapshot(wire).apps;
  assert.equal(app?.commitSha, "abc");
  assert.equal(app?.repositoryId, "");
});

test("field labels resolve to live values", () => {
  const sources = { tenant: "t1", snapshot: toSnapshot(wire), services: [], repositories: [] };
  assert.deepEqual(optionsFor(kindFor("Image repository"), sources), ["reg/api"]);
  assert.deepEqual(optionsFor(kindFor("Image digest"), sources), ["sha256:22"]);
  assert.deepEqual(optionsFor(kindFor("Namespace"), sources), ["dev"]);
  assert.deepEqual(optionsFor(kindFor("Tenant ID"), sources), ["t1"]);
  assert.deepEqual(optionsFor(kindFor("Description"), sources), []);
});
