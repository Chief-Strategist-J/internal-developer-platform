import { test } from "node:test";
import assert from "node:assert/strict";
import { capacityNode, ceilingOf, cpuMillis, previewMove, workloadOf } from "../controller/cluster-capacity.helpers";
import type { NodeWire, PodWire } from "../models/cluster-management.model";

const amounts = { cpuMillis: 4000, memoryBytes: 0, pods: 0, ephemeralStorageBytes: 0 };
const node = (name: string): NodeWire => ({ name, roles: [], ready: true, schedulable: true, conditions: [], kubeletVersion: "", os: "", architecture: "", zone: "", region: "", capacity: amounts, allocatable: amounts, taints: [] });
const pod = (owner: string, cpu: string, phase = "Running"): PodWire => ({ namespace: "a", name: "p", phase, node: "", ready: true, restarts: 0, images: [], lastTerminationReason: "", requests: { cpu }, limits: {}, owner });

test("requests are summed per workload and finished pods are left out", () => {
  assert.equal(cpuMillis("250m"), 250);
  assert.equal(cpuMillis("2"), 2000);
  assert.equal(workloadOf(pod("ReplicaSet/api-docs-7d9f8", "1")).key, "Deployment/a/api-docs");
  const n = capacityNode(node("one"), [pod("ReplicaSet/web-1", "500m"), pod("ReplicaSet/web-1", "500m"), pod("Job/x", "3", "Succeeded")], [{ nodeName: "one", cpuMillis: 800, version: 1 }]);
  assert.equal(n.usedMillis, 1000);
  assert.equal(ceilingOf(n), 800);
});

test("a move takes every replica and is blocked when the target cannot hold it", () => {
  const source = capacityNode(node("one"), [pod("ReplicaSet/web-1", "2")], []);
  const target = capacityNode(node("two"), [pod("ReplicaSet/web-1", "1"), pod("StatefulSet/db", "1")], []);
  const moved = previewMove([source, target], source.workloads[0]!, source, target);
  assert.deepEqual([moved.sourceAfter, moved.targetAfter, moved.movedMillis, moved.blocked], [0, 4000, 2000, ""]);
  const tight = { ...target, limit: { nodeName: "two", cpuMillis: 3000, version: 1 } };
  assert.equal(previewMove([source, tight], source.workloads[0]!, source, tight).blocked, "over");
});
