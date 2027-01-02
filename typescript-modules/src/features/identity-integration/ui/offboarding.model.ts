import type { OffboardingTransfer, OwnershipCategory } from "../adapter/identity-integration.adapter";

export interface OwnedRow {
  readonly key: string;
  readonly category: string;
  readonly assetId: string;
  readonly name: string;
}

export const CATEGORY_NOUN: Readonly<Record<string, string>> = {
  services: "Service",
  repositories: "Repo",
  servers: "Server",
  connectors: "Connector",
  secrets: "Secret",
  clusters: "Cluster",
  applications: "Application",
  infraProjects: "Infrastructure project",
  slos: "SLO",
  templates: "Template"
};

export function ownedRows(categories: readonly OwnershipCategory[]): readonly OwnedRow[] {
  return categories.flatMap((c) => (c.items ?? []).map((item) => ({ key: `${c.key}/${item.id}`, category: c.key, assetId: item.id, name: item.name })));
}

export function chosenTransfers(rows: readonly OwnedRow[], receivers: Readonly<Record<string, string>>): readonly OffboardingTransfer[] {
  return rows.filter((r) => receivers[r.key]).map((r) => ({ category: r.category, assetId: r.assetId, receiverId: receivers[r.key]! }));
}

export function unassigned(rows: readonly OwnedRow[], receivers: Readonly<Record<string, string>>): readonly OwnedRow[] {
  return rows.filter((r) => !receivers[r.key]);
}

export function blockerSummary(open: readonly OwnedRow[]): string {
  if (!open.length) return "No blockers";
  return `${open.length} ${open.length === 1 ? "blocker" : "blockers"} left`;
}
