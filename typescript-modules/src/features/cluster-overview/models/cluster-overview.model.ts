/** Wire shapes of the cluster read endpoints (camelCase JSON). Paths live here so a backend rename is a one-line fix. */
export const CLUSTER_API_BASE = "/api/v1/cluster";
export const CLUSTER_PATHS = {
  overview: "/overview",
  nodes: "/nodes",
  namespaces: "/namespaces",
  services: "/network/services",
  ingresses: "/network/ingresses",
  networkPolicies: "/network/policies",
  claims: "/volumes/claims",
  volumes: "/volumes/persistent-volumes",
  storageClasses: "/volumes/storage-classes",
  workloads: "/workloads",
  pods: "/pods",
  autoscalers: "/autoscalers",
  events: "/events",
  footprint: "/apps/footprint"
} as const;
export const DRY_RUN_QUERY = "dryRun=true";
export const IDEMPOTENCY_HEADER = "Idempotency-Key";
export const WORKLOAD_KINDS = ["Deployment", "StatefulSet", "DaemonSet", "Job", "CronJob"] as const;
export type WorkloadKind = (typeof WORKLOAD_KINDS)[number];
export const STATUS_NOT_FOUND = 404;
export const STATUS_BAD_REQUEST = 400;

/** Page size sent as `limit`. Mirrors the API cap (api.page.max_limit, 200): a bigger value is rejected with 400. */
export const CLUSTER_PAGE_LIMIT = 200;
export const LIMIT_PARAM = "limit";
export const CURSOR_PARAM = "cursor";
/** `meta.page` of the response envelope. */
export interface PageMetaWire { nextCursor?: string; hasMore?: boolean }
export interface ListWire<T> { items: T[]; truncated?: boolean; partial?: boolean; nextCursor?: string; hasMore?: boolean }
export interface ProblemDetail { title?: string; detail?: string; status?: number }

export interface ResourceAmounts { cpuMillis: number; memoryBytes: number; pods?: number; ephemeralStorageBytes?: number }
export interface OverviewWire {
  identity: { name: string; serverVersion: string; platform: string; provider: string; reachable: boolean };
  health: { nodesReady: number; nodesNotReady: number; podsByPhase: Record<string, number>; warningEvents: number; namespacesShown: number };
  partial?: boolean;
}
export interface NodeWire {
  name: string; roles: string[]; ready: boolean; schedulable: boolean; conditions: { type: string; status: string; reason?: string }[];
  kubeletVersion: string; os: string; architecture: string; zone?: string; region?: string;
  capacity: ResourceAmounts; allocatable: ResourceAmounts; taints: { key: string; value?: string; effect: string }[];
}
export interface QuotaWire { name: string; resource: string; hard: string; used: string }
export interface LimitRangeWire { name: string; limits: { type: string; max?: Record<string, string>; min?: Record<string, string>; default?: Record<string, string>; defaultRequest?: Record<string, string> }[] }
export interface NamespaceWire { name: string; status: string; labels?: Record<string, string>; quotas?: QuotaWire[]; limitRanges?: LimitRangeWire[]; createdAt?: string }

export interface ServiceWire {
  namespace: string; name: string; type: string; clusterIp: string; externalIps: string[]; loadBalancerIngress: string[];
  ports: { name?: string; port: number; targetPort: string | number; protocol: string; nodePort?: number }[];
  selector: Record<string, string>; endpointsReady: number; endpointsNotReady: number; dnsName: string;
}
export interface IngressWire {
  namespace: string; name: string; class?: string; address: string[];
  rules: { host: string; path: string; pathType?: string; service: string; port: string | number }[];
  tls: { hosts: string[]; secretName: string }[]; urls: string[];
}
export interface NetworkPolicyWire {
  namespace: string; name: string; podSelector: Record<string, string>; policyTypes: string[]; selectsAllPods: boolean;
  ingressRules: number | unknown[]; egressRules: number | unknown[];
}
export interface PolicyNamespaceWire { namespace: string; defaultDenyIngress: boolean; defaultDenyEgress: boolean }
/** The policies endpoint is not a list page. */
export interface NetworkPoliciesWire { policies: NetworkPolicyWire[]; namespaces: PolicyNamespaceWire[]; partial?: boolean }

export interface ClaimWire {
  namespace: string; name: string; phase: string; requested: string; capacity?: string; accessModes: string[];
  storageClass?: string; volumeName?: string; volumeMode?: string; usedByPods: string[]; createdAt?: string;
}
export interface VolumeWire {
  name: string; capacity: string; accessModes: string[]; reclaimPolicy: string; phase: string;
  claimNamespace?: string; claimName?: string; storageClass?: string; sourceType: string; volumeMode?: string;
}
export interface StorageClassWire { name: string; provisioner: string; reclaimPolicy: string; volumeBindingMode: string; allowVolumeExpansion: boolean; isDefault: boolean }

export interface WorkloadWire {
  kind: string; namespace: string; name: string; desired: number; ready: number; images: string[];
  volumes: { kind: string; name: string }[]; labels?: Record<string, string>; deployRunId?: string; commitSha?: string; createdAt?: string;
}
export interface PodWire {
  namespace: string; name: string; phase: string; node?: string; ready: boolean; restarts: number; images: string[];
  lastTerminationReason?: string; requests?: Record<string, string>; limits?: Record<string, string>; owner?: string;
}
export interface AutoscalerWire { namespace: string; name: string; targetKind: string; targetName: string; minReplicas: number; maxReplicas: number; currentReplicas: number; desiredReplicas: number }
export interface EventWire { namespace: string; type: string; reason: string; message: string; objectKind: string; objectName: string; count: number; lastSeen: string }

export interface FootprintWire {
  namespace: string; service?: string; resolvedBy?: string; deployRunId?: string; commitSha?: string;
  workloads: WorkloadWire[]; pods: PodWire[]; services: ServiceWire[]; ingresses: IngressWire[]; claims: ClaimWire[];
  autoscalers: AutoscalerWire[]; warningEvents: EventWire[];
}
export interface FootprintQuery { runId?: string; service?: string; namespace?: string }

export interface NamespaceCreateInput { name: string }
export interface ClaimCreateInput { namespace: string; name: string; size: string; storageClass: string; accessMode: string }
/** Returned by both the dry run (200) and the real create (201). */
export interface CreateResultWire { kind: string; namespace?: string; name: string; dryRun: boolean; created: boolean }

/** Where a user arrives from a deploy run or from a search. */
export interface ClusterFocus { runId?: string; service?: string; namespace?: string }
