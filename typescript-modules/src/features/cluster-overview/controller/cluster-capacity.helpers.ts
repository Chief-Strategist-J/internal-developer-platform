import type { NodeWire, PodWire } from "../models/cluster-management.model";
import type { CapacityLimitWire, CapacityNode, CapacityWorkload, MovePreview } from "../models/cluster-capacity.model";

const MILLI = 1000;
const FINISHED = new Set(["Succeeded", "Failed"]);
const BLOCKING_TAINTS = new Set(["NoSchedule", "NoExecute"]);
export const MOVABLE_KINDS = new Set(["Deployment", "StatefulSet"]);

export function cpuMillis(quantity: string | undefined): number {
  if (!quantity) return 0;
  const n = quantity.endsWith("m") ? Number(quantity.slice(0, -1)) : Number(quantity) * MILLI;
  return Number.isFinite(n) ? n : 0;
}

export const cores = (millis: number): string => String(Math.round((millis / MILLI) * 100) / 100);
export const toMillis = (value: number): number => Math.round(value * MILLI);

/** A ReplicaSet owner is `<deployment>-<hash>`, so the deployment is the name without the last part. */
export function workloadOf(pod: PodWire): Omit<CapacityWorkload, "cpuMillis"> {
  const [ownerKind, owner] = pod.owner ? (pod.owner.split("/") as [string, string]) : ["Pod", pod.name];
  const deployment = ownerKind === "ReplicaSet" && owner.includes("-");
  const kind = deployment ? "Deployment" : ownerKind;
  const name = deployment ? owner.slice(0, owner.lastIndexOf("-")) : owner;
  return { key: `${kind}/${pod.namespace}/${name}`, kind, namespace: pod.namespace, name };
}

export function capacityNode(node: NodeWire, pods: PodWire[], limits: CapacityLimitWire[]): CapacityNode {
  const byKey = new Map<string, CapacityWorkload>();
  for (const pod of pods) {
    if (FINISHED.has(pod.phase)) continue;
    const w = workloadOf(pod);
    const seen = byKey.get(w.key) ?? { ...w, cpuMillis: 0 };
    seen.cpuMillis += cpuMillis(pod.requests.cpu);
    byKey.set(w.key, seen);
  }
  const workloads = [...byKey.values()].sort((a, b) => b.cpuMillis - a.cpuMillis || a.key.localeCompare(b.key));
  return {
    name: node.name, roles: node.roles, ready: node.ready, schedulable: node.schedulable,
    taints: node.taints.filter((t) => BLOCKING_TAINTS.has(t.effect)).map((t) => t.key),
    allocatableMillis: node.allocatable.cpuMillis, limit: limits.find((l) => l.nodeName === node.name) ?? null,
    usedMillis: workloads.reduce((sum, w) => sum + w.cpuMillis, 0), workloads
  };
}

/** The entered limit, never above what Kubernetes can allocate; without an entry it is the allocatable CPU. */
export const ceilingOf = (n: CapacityNode): number => (n.limit ? Math.min(n.limit.cpuMillis, n.allocatableMillis) : n.allocatableMillis);

/** Pinning moves every replica, including ones on nodes other than the source. */
export function previewMove(nodes: CapacityNode[], workload: CapacityWorkload, source: CapacityNode, target: CapacityNode): MovePreview {
  const on = (n: CapacityNode) => n.workloads.find((w) => w.key === workload.key)?.cpuMillis ?? 0;
  const total = nodes.reduce((sum, n) => sum + on(n), 0);
  const movedMillis = total - on(target);
  const targetAfter = target.usedMillis + movedMillis;
  const blocked = !MOVABLE_KINDS.has(workload.kind) ? "kind" : !target.ready || !target.schedulable ? "unavailable" : target.taints.length ? "tainted" : targetAfter > ceilingOf(target) ? "over" : "";
  return { sourceBefore: source.usedMillis, sourceAfter: source.usedMillis - on(source), targetBefore: target.usedMillis, targetAfter, movedMillis, blocked };
}
