import { test } from "node:test";
import assert from "node:assert/strict";
import {
  footprintQueryError, formatBytes, formatMillicores, healthOf, namespacesWithoutDefaultDeny, pageCount, paginate, parseQuantity, percent,
  quotaPercent, readyText, safeHttpUrl, shouldPoll, sortEvents, summarizeStorage, toneFor, truncateMessage, usageTone
} from "../controller/cluster-overview.helpers";
import type { ClaimWire, EventWire, OverviewWire, VolumeWire } from "../models/cluster-overview.model";

test("bytes and millicores are formatted for people", () => {
  assert.equal(formatBytes(0), "0 B");
  assert.equal(formatBytes(1024 * 1024 * 1.5), "1.5 MiB");
  assert.equal(formatBytes(-1), "");
  assert.equal(formatMillicores(250), "250m");
  assert.equal(formatMillicores(1500), "1.5 cores");
});

test("kubernetes quantities parse to plain numbers", () => {
  assert.equal(parseQuantity("500m"), 0.5);
  assert.equal(parseQuantity("4"), 4);
  assert.equal(parseQuantity("2Gi"), 2 * 1024 ** 3);
  assert.equal(parseQuantity("1k"), 1000);
  assert.equal(parseQuantity("abc"), null);
  assert.equal(parseQuantity("5Xi"), null);
  assert.equal(parseQuantity(undefined), null);
});

test("quota percent comes from used and hard quantities", () => {
  assert.equal(quotaPercent({ used: "1", hard: "4" }), 25);
  assert.equal(quotaPercent({ used: "500m", hard: "2" }), 25);
  assert.equal(quotaPercent({ used: "1Gi", hard: "0" }), null);
  assert.equal(quotaPercent({ used: "x", hard: "4" }), null);
});

test("percent is clamped and never NaN", () => {
  assert.equal(percent(1, 0), 0);
  assert.equal(percent(150, 100), 100);
  assert.equal(percent(1, 4), 25);
});

test("status maps to a tone and usage maps to a severity", () => {
  assert.equal(toneFor("Bound"), "green");
  assert.equal(toneFor("Lost"), "red");
  assert.equal(toneFor("never-seen"), "gray");
  assert.equal(usageTone(10), "green");
  assert.equal(usageTone(85), "yellow");
  assert.equal(usageTone(99), "red");
});

test("health is derived from the overview", () => {
  const base: OverviewWire = {
    identity: { name: "c", serverVersion: "v", platform: "p", provider: "x", reachable: true },
    health: { nodesReady: 1, nodesNotReady: 0, podsByPhase: {}, warningEvents: 0, namespacesShown: 1 }
  };
  assert.equal(healthOf(base), "healthy");
  assert.equal(healthOf({ ...base, health: { ...base.health, warningEvents: 2 } }), "degraded");
  assert.equal(healthOf({ ...base, identity: { ...base.identity, reachable: false } }), "unreachable");
});

test("events list warnings first and messages are bounded", () => {
  const e = (type: string, lastSeen: string): EventWire => ({ namespace: "n", type, reason: "r", message: "m", objectKind: "Pod", objectName: "o", count: 1, lastSeen });
  const sorted = sortEvents([e("Normal", "2026-01-02T00:00:00Z"), e("Warning", "2026-01-01T00:00:00Z")]);
  assert.equal(sorted[0]?.type, "Warning");
  assert.equal(truncateMessage("abcdef", 4).length, 4);
  assert.equal(truncateMessage("abc", 4), "abc");
});

test("pagination bounds", () => {
  assert.deepEqual(paginate([1, 2, 3], 1, 2), [3]);
  assert.equal(pageCount(0, 25), 1);
  assert.equal(pageCount(26, 25), 2);
});

test("only http links are clickable", () => {
  assert.equal(safeHttpUrl("javascript:alert(1)"), null);
  assert.equal(safeHttpUrl("not a url"), null);
  assert.ok(safeHttpUrl("https://example.org/a"));
});

test("namespaces without default deny are flagged", () => {
  const flagged = namespacesWithoutDefaultDeny([
    { namespace: "a", defaultDenyIngress: true, defaultDenyEgress: false },
    { namespace: "b", defaultDenyIngress: false, defaultDenyEgress: false }
  ]);
  assert.deepEqual(flagged, ["b"]);
});

test("workload readiness text handles cron jobs", () => {
  assert.equal(readyText({ kind: "Deployment", ready: 1, desired: 2 }), "1/2");
  assert.match(readyText({ kind: "CronJob", ready: 3, desired: 0 }), /^3 /);
});

test("storage totals parse quantities", () => {
  const claim: ClaimWire = {
    namespace: "a", name: "c", phase: "Pending", requested: "10", capacity: "",
    accessModes: [], storageClass: "", volumeName: "", volumeMode: "Filesystem", usedByPods: [], createdAt: ""
  };
  const volume: VolumeWire = {
    name: "v", capacity: "30", accessModes: [], reclaimPolicy: "Delete", phase: "Available",
    claimNamespace: "", claimName: "", storageClass: "", sourceType: "s", volumeMode: "Filesystem"
  };
  assert.deepEqual(summarizeStorage([claim], [volume]), { requested: 10, allocated: 0, provided: 30, claims: 1, unbound: 1 });
});

test("footprint lookup needs a run id or service with namespace", () => {
  assert.equal(footprintQueryError({}), true);
  assert.equal(footprintQueryError({ service: "x" }), true);
  assert.equal(footprintQueryError({ runId: "r" }), false);
  assert.equal(footprintQueryError({ service: "x", namespace: "y" }), false);
});

test("polling stops when unmounted, hidden or switched off", () => {
  assert.equal(shouldPoll({ enabled: true, mounted: true, hidden: false }), true);
  assert.equal(shouldPoll({ enabled: true, mounted: false, hidden: false }), false);
  assert.equal(shouldPoll({ enabled: true, mounted: true, hidden: true }), false);
  assert.equal(shouldPoll({ enabled: false, mounted: true, hidden: false }), false);
});
