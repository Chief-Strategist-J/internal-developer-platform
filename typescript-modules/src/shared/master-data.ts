"use client";

import { useLocalStorage } from "@mantine/hooks";

export const MASTER_CATEGORIES = [
  { key: "approverRoles", label: "Approver roles", help: "Roles that can approve risky actions.", defaults: [] },
  { key: "segments", label: "SLO segments", help: "Ways to split an error budget.", defaults: [] },
  { key: "regions", label: "Regions", help: "Allowed cloud regions.", defaults: [] },
  { key: "awsRegions", label: "AWS regions", help: "Choices in AWS region fields.", defaults: ["us-east-1", "us-east-2", "us-west-1", "us-west-2", "ca-central-1", "sa-east-1", "eu-west-1", "eu-west-2", "eu-west-3", "eu-central-1", "eu-north-1", "eu-south-1", "me-central-1", "me-south-1", "af-south-1", "ap-south-1", "ap-south-2", "ap-southeast-1", "ap-southeast-2", "ap-northeast-1", "ap-northeast-2", "ap-northeast-3", "ap-east-1"] },
  { key: "gcpRegions", label: "Google Cloud regions", help: "Choices in Google Cloud region fields.", defaults: ["us-central1", "us-east1", "us-east4", "us-west1", "us-west2", "northamerica-northeast1", "southamerica-east1", "europe-west1", "europe-west2", "europe-west3", "europe-west4", "europe-north1", "me-central1", "africa-south1", "asia-south1", "asia-south2", "asia-southeast1", "asia-east1", "asia-northeast1", "australia-southeast1"] },
  { key: "traefikImages", label: "Traefik images", help: "Choices for the Traefik image setting, such as traefik:v3.8.3.", defaults: [] },
  { key: "acmeDirectories", label: "ACME directory URLs", help: "Certificate authorities your servers may use.", defaults: [] },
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
