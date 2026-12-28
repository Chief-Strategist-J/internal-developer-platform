import type { RolloutStatus } from "../adapter/deployment-strategies.adapter";

export type RolloutAction = "pause" | "resume" | "promote" | "abort" | "rollback";

export interface Destination { subset: string; weight: number }

const LIVE: readonly RolloutStatus[] = ["ROUTING_STEP", "ANALYZING", "PAUSED"];

// Mirrors the server state table; the server still decides.
export const ACTION_STATES: Record<RolloutAction, readonly RolloutStatus[]> = {
  pause: ["ROUTING_STEP", "ANALYZING"],
  resume: ["ROUTING_STEP", "ANALYZING", "PAUSED"],
  promote: LIVE,
  abort: ["INITIALIZING", ...LIVE, "PROMOTING"],
  rollback: ["INITIALIZING", ...LIVE, "PROMOTING", "ABORTING"]
};

export const MAX_REASON_LENGTH = 512;
export const TOTAL_WEIGHT = 100;

export const canSetTraffic = (status: RolloutStatus) => LIVE.includes(status);

export const splitFor = (canaryWeight: number): Destination[] => [
  { subset: "stable", weight: TOTAL_WEIGHT - canaryWeight },
  { subset: "canary", weight: canaryWeight }
];
