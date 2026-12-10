"use client";

import { useLocalStorage } from "@mantine/hooks";

export const MASTER_CATEGORIES = [
  { key: "services", label: "Services", help: "Services you can pick when rolling back.", defaults: ["payments-api", "checkout-web", "search-svc"] },
  { key: "reasons", label: "Rollback reasons", help: "Why a release was rolled back.", defaults: ["Error rate too high", "Latency too high", "Pods crashing", "Wrong behaviour", "Security issue"] },
  { key: "approverRoles", label: "Approver roles", help: "Roles that can approve risky actions.", defaults: ["platform-oncall", "TenantOwner", "BudgetApprover", "DataOwner", "SecurityApprover"] },
  { key: "segments", label: "SLO segments", help: "Ways to split an error budget.", defaults: ["region", "tenant_class"] },
  { key: "environments", label: "Environments", help: "Where things run.", defaults: ["dev", "preview", "staging", "prod"] },
  { key: "regions", label: "Regions", help: "Allowed cloud regions.", defaults: ["us-central1"] },
  { key: "strategies", label: "Rollout strategies", help: "How a release goes out.", defaults: ["canary", "blue-green", "rolling"] },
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
