/** Wire and view shapes of the capacity board. CPU is in millicores everywhere. */
export interface CapacityLimitWire { nodeName: string; cpuMillis: number; version: number }
export interface CapacityLimitListWire { items: CapacityLimitWire[] }

export interface CapacityWorkload { key: string; kind: string; namespace: string; name: string; cpuMillis: number }
export interface CapacityNode {
  name: string; roles: string[]; ready: boolean; schedulable: boolean; taints: string[]; allocatableMillis: number;
  limit: CapacityLimitWire | null; usedMillis: number; workloads: CapacityWorkload[];
}
export interface MovePreview { sourceBefore: number; sourceAfter: number; targetBefore: number; targetAfter: number; movedMillis: number; blocked: "" | "tainted" | "unavailable" | "over" | "kind" }
