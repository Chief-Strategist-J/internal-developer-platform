"use client";

import { useLocalStorage } from "@mantine/hooks";

export const MASTER_CATEGORIES = [
  { key: "approverRoles", label: "Approver roles", help: "Roles that can approve risky actions.", defaults: [] },
  { key: "segments", label: "SLO segments", help: "Ways to split an error budget.", defaults: [] },
  { key: "regions", label: "Regions", help: "Allowed cloud regions.", defaults: [] },
  { key: "severities", label: "Severities", help: "Vulnerability levels.", defaults: ["critical", "high", "medium", "low"] },
  { key: "signals", label: "Scaling signals", help: "What triggers autoscaling.", defaults: ["cpu", "requests per second", "queue depth"] },
  { key: "enforcementModes", label: "Policy modes", help: "What a broken policy does.", defaults: ["warn", "block"] },
  { key: "allocationBases", label: "Cost allocation bases", help: "How shared cost is split.", defaults: ["usage", "requests", "even split"] }
] as const;

export type MasterKey = (typeof MASTER_CATEGORIES)[number]["key"];

const DEFAULTS = Object.fromEntries(MASTER_CATEGORIES.map((c) => [c.key, [...c.defaults]])) as Record<MasterKey, string[]>;

// shortcut: saved in this browser only, move to a backend table and API when a team must share it.
export function useMasterData() {
  const [saved, setSaved, reset] = useLocalStorage<Partial<Record<MasterKey, string[]>>>({ key: "idp-master-data", defaultValue: {} });
  const values: Record<MasterKey, string[]> = { ...DEFAULTS, ...saved };
  return { values, set: (key: MasterKey, list: string[]) => setSaved({ ...saved, [key]: list }), reset };
}
