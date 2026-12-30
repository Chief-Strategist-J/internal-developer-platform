/**
 * Runtime debug depth control (OB-01..OB-05).
 * Defaults to D3 when unconfigured (OB-05). Pure in-memory lookup: zero I/O.
 * Browser-safe: zero Node built-in imports.
 */

import { DEFAULTS } from "./constants";
import type { DebugDepth } from "./types";

const DEPTH_RANK: Record<DebugDepth, number> = {
  D0: 0,
  D1: 1,
  D2: 2,
  D3: 3,
};

let globalDepth: DebugDepth = DEFAULTS.DEBUG_DEPTH;

export function isValidDepth(value: unknown): value is DebugDepth {
  return value === "D0" || value === "D1" || value === "D2" || value === "D3";
}

export function setGlobalDepth(depth: DebugDepth): void {
  if (isValidDepth(depth)) {
    globalDepth = depth;
  }
}

export function getGlobalDepth(): DebugDepth {
  return globalDepth;
}

export function depthAtLeast(active: DebugDepth, min: DebugDepth): boolean {
  return DEPTH_RANK[active] >= DEPTH_RANK[min];
}

export function maxDepth(a: DebugDepth, b: DebugDepth): DebugDepth {
  return DEPTH_RANK[a] >= DEPTH_RANK[b] ? a : b;
}

export function parseDebugDepth(raw: string | undefined | null): DebugDepth | undefined {
  if (!raw) {
    return undefined;
  }
  const normalized = raw.trim().toUpperCase();
  return isValidDepth(normalized) ? normalized : undefined;
}

/**
 * Parses an optional debug depth override from W3C `tracestate`.
 * Format: `obs_debug=D3` (or `obs-debug=D2`).
 * Strictly ignored unless `isAuthorized` is true (prevents untrusted volume amplification).
 */
export function parseDebugTracestate(
  tracestate: string | undefined | null,
  isAuthorized: boolean,
): DebugDepth | undefined {
  if (!isAuthorized || !tracestate) {
    return undefined;
  }
  const members = tracestate.split(",");
  for (const member of members) {
    const eqIndex = member.indexOf("=");
    if (eqIndex <= 0) {
      continue;
    }
    const key = member.slice(0, eqIndex).trim().toLowerCase();
    if (key !== "obs_debug" && key !== "obs-debug") {
      continue;
    }
    const value = member.slice(eqIndex + 1).trim();
    const parsed = parseDebugDepth(value);
    if (parsed) {
      return parsed;
    }
  }
  return undefined;
}

export function resolveActiveDepth(override?: DebugDepth): DebugDepth {
  if (override && isValidDepth(override)) {
    return override;
  }
  return globalDepth;
}
