export interface ClusterApp {
  namespace: string; name: string; image: string; desired: number; ready: number; managed: boolean;
  repositoryId: string; ref: string; commitSha: string;
}
export interface ClusterSnapshot { cluster: string; namespaces: string[]; apps: ClusterApp[]; truncated: boolean; scannedAt: string }

export interface InventoryWire {
  cluster: string; truncated: boolean; scanned_at: string;
  workloads: { namespace: string; name: string; image: string; desired: number; ready: number; managed: boolean; repository_id?: string; ref?: string; commit_sha?: string }[];
}

export function toSnapshot(wire: InventoryWire): ClusterSnapshot {
  const apps = wire.workloads.map(({ repository_id = "", ref = "", commit_sha = "", ...rest }): ClusterApp => ({ ...rest, repositoryId: repository_id, ref, commitSha: commit_sha }));
  return { cluster: wire.cluster, truncated: wire.truncated, scannedAt: wire.scanned_at, apps, namespaces: [...new Set(apps.map((a) => a.namespace))].sort() };
}
