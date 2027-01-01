/**
 * Wire shapes of the cluster management API (`/api/v1/clusters/{clusterId}/...`), field for field from
 * openapi/kubernetes-workload-provisioning/v1/openapi.yaml and json-schema/kubernetes-workload-provisioning/v1/*.json.
 * A field with `?` is optional in the contract; every other field is required.
 */
export const MANAGED_CLUSTERS_BASE = "/api/v1/clusters";
export const IF_MATCH_HEADER = "If-Match";
/** Response headers carrying the ids shown beside a problem, and the validator a later If-Match needs. */
export const TRACE_HEADER = "X-Trace-Id";
export const REQUEST_HEADER = "X-Request-Id";
export const CORRELATION_HEADER = "X-Correlation-Id";
export const ETAG_HEADER = "ETag";
export const WORKLOAD_MANAGED_KINDS = ["Deployment", "StatefulSet", "DaemonSet", "Job", "CronJob"] as const;
export type WorkloadManagedKind = (typeof WORKLOAD_MANAGED_KINDS)[number];
export const SERVICE_TYPES = ["ClusterIP", "NodePort", "LoadBalancer"] as const;
export type ServiceType = (typeof SERVICE_TYPES)[number];

export type StringMap = Record<string, string>;

// ---- Requests
export interface UpdateClusterMetadataRequest { displayName?: string; description?: string; environment?: string; labels?: StringMap; annotations?: StringMap }
export interface CreateClusterNamespaceRequest { name: string; quotaPreset?: string; labels?: StringMap; annotations?: StringMap }
export interface UpdateNamespaceRequest { labels?: StringMap; annotations?: StringMap }
export interface EnvVarRef { name: string; value?: string; configMapRef?: string; secretRef?: string; key?: string }
export interface CreateClusterWorkloadRequest {
  kind?: WorkloadManagedKind; namespace: string; name: string; image: string; replicas?: number; port?: number; containerName?: string;
  command?: string[]; args?: string[]; env?: EnvVarRef[]; cpuRequest?: string; cpuLimit?: string; memoryRequest?: string; memoryLimit?: string;
  schedule?: string; labels?: StringMap; annotations?: StringMap;
}
export interface UpdateClusterWorkloadRequest {
  image?: string; replicas?: number; cpuRequest?: string; cpuLimit?: string; memoryRequest?: string; memoryLimit?: string;
  paused?: boolean; suspend?: boolean; labels?: StringMap; annotations?: StringMap;
  /** Pins a Deployment or StatefulSet to this node. */
  nodeName?: string;
}
/** replicas 0..1000. */
export interface ScaleWorkloadRequest { replicas: number }
/** `revision` null or absent rolls back to the previous revision. */
export interface RollbackWorkloadRequest { revision?: number | null }
export interface DrainNodeRequest { gracePeriodSeconds?: number | null; ignoreDaemonSets?: boolean | null; deleteEmptyDirData?: boolean; force?: boolean; dryRun?: boolean }
export interface PodExecRequest { container?: string; command?: string[]; tty?: boolean }
/** port 1..65535; targetPort and nodePort 0..65535. */
export interface ServicePortSpec { name?: string; port: number; targetPort?: number; protocol?: string; nodePort?: number }
export interface CreateServiceRequest { namespace: string; name: string; type?: ServiceType; selector?: StringMap; ports: ServicePortSpec[]; labels?: StringMap }
export interface UpdateServiceRequest { type?: ServiceType; selector?: StringMap; ports?: ServicePortSpec[]; labels?: StringMap }
export interface CreateClusterClaimRequest { namespace: string; name: string; size: string; storageClass: string; accessMode: string }
export interface CreateConfigMapRequest { namespace: string; name: string; data?: StringMap; labels?: StringMap }
export interface UpdateConfigMapRequest { data?: StringMap; labels?: StringMap }
/** Write only: the API returns secret metadata, never values. */
export interface CreateSecretRequest { namespace: string; name: string; type?: string; data?: StringMap; stringData?: StringMap; labels?: StringMap; upsert?: boolean }

// ---- Query shapes
export interface PodLogQuery { container?: string; tailLines?: number; sinceSeconds?: number; timestamps?: boolean; previous?: boolean }
export interface ScopeQuery { namespace?: string | null }
export interface PodQuery extends ScopeQuery { node?: string | null; phase?: string | null }
export interface EventQuery extends ScopeQuery { type?: string | null }
export interface EndpointQuery extends ScopeQuery { service?: string | null }
export interface WorkloadRef { kind: string; namespace: string; name: string }
export interface NamespacedRef { namespace: string; name: string }
export interface PodRef { namespace: string; podName: string }

// ---- Envelope and paging (ResponseMeta, PageMeta, <Item>Page)
export interface ListPageWire<R> { items: R[]; truncated: boolean; partial: boolean; hasMore?: boolean; nextCursor?: string; warnings?: string[] }

// ---- Data contract rows
export interface ClusterWire {
  id: string; name: string; displayName: string; description: string; environment: string; location: string; provider: string; serverVersion: string;
  platform: string; reachable: boolean; status: string; labels: StringMap; annotations: StringMap; version: number; createdAt: string; updatedAt: string;
}
export interface AmountsWire { cpuMillis: number; memoryBytes: number; pods: number; ephemeralStorageBytes: number }
export interface NodeWire {
  name: string; roles: string[]; ready: boolean; schedulable: boolean; conditions: { type: string; status: string; reason: string }[]; kubeletVersion: string; os: string; architecture: string;
  zone: string; region: string; capacity: AmountsWire; allocatable: AmountsWire; taints: { key: string; value: string; effect: string }[];
}
export interface NodeAggregateWire { nodesReady: number; nodesNotReady: number; allocatable: AmountsWire; truncated: boolean; partial: boolean }
export interface QuotaWire { name: string; resource: string; hard: string; used: string }
export interface LimitRangeWire { name: string; limits: { type: string; max: StringMap; min: StringMap; default: StringMap; defaultRequest: StringMap }[] }
export interface NamespaceWire { name: string; status: string; labels: StringMap; quotas: QuotaWire[]; limitRanges: LimitRangeWire[]; createdAt: string }
export interface WorkloadWire {
  kind: WorkloadManagedKind; namespace: string; name: string; desired: number; ready: number; images: string[]; volumes: { kind: string; name: string }[]; labels: StringMap;
  deployRunId: string; commitSha: string; createdAt: string;
}
export interface PodWire {
  namespace: string; name: string; phase: string; node: string; ready: boolean; restarts: number; images: string[]; lastTerminationReason: string; requests: StringMap; limits: StringMap; owner: string;
}
export interface ContainerWire { name: string; image: string; init: boolean; ready: boolean; restartCount: number; state: string; stateReason: string; lastTerminationReason: string; requests: StringMap; limits: StringMap; volumeMounts: string[] }
export interface ServiceWire {
  namespace: string; name: string; type: string; clusterIp: string; externalIps: string[]; loadBalancerIngress: string[];
  ports: { name: string; port: number; targetPort: string; protocol: string; nodePort: number }[]; selector: StringMap; endpointsReady: number; endpointsNotReady: number; dnsName: string;
}
export interface IngressWire {
  namespace: string; name: string; class: string; address: string[]; rules: { host: string; path: string; pathType: string; service: string; port: string }[];
  tls: { hosts: string[]; secretName: string }[]; urls: string[];
}
export interface NetworkPolicyWire { namespace: string; name: string; podSelector: StringMap; policyTypes: string[]; selectsAllPods: boolean; ingressRules: number; egressRules: number }
export interface NamespaceIsolationWire { namespace: string; defaultDenyIngress: boolean; defaultDenyEgress: boolean }
export interface NetworkPolicyReportWire { policies: NetworkPolicyWire[]; namespaces: NamespaceIsolationWire[] }
export interface EndpointsWire {
  namespace: string; name: string; serviceName: string; addressType: string; readyAddresses: string[]; notReadyAddresses: string[]; ports: { name: string; port: number; protocol: string }[];
}
export interface StorageClassWire { name: string; provisioner: string; reclaimPolicy: string; volumeBindingMode: string; allowVolumeExpansion: boolean; isDefault: boolean }
export interface VolumeWire {
  name: string; capacity: string; accessModes: string[]; reclaimPolicy: string; phase: string; claimNamespace: string; claimName: string; storageClass: string; sourceType: string; volumeMode: string;
}
export interface ClaimWire {
  namespace: string; name: string; phase: string; requested: string; capacity: string; accessModes: string[]; storageClass: string; volumeName: string; volumeMode: string; usedByPods: string[]; createdAt: string;
}
export interface ConfigMapWire { namespace: string; name: string; keys: string[]; binaryKeys: string[]; labels: StringMap; resourceVersion: string; createdAt: string }
/** Metadata only: the contract has no value field. */
export interface SecretMetaWire { namespace: string; name: string; type: string; keys: string[]; labels: StringMap; resourceVersion: string; createdAt: string }
export interface EventWire { namespace: string; type: string; reason: string; message: string; objectKind: string; objectName: string; count: number; lastSeen: string }
export interface WorkloadRevisionWire { revision: number; name: string; images: string[]; replicas: number; current: boolean; createdAt: string }

// ---- Result bodies
export interface CreateResultWire { kind: string; namespace: string; name: string; dryRun: boolean; created: boolean }
export interface DeleteResultWire { kind: string; namespace?: string; name: string; deleted: boolean }
export interface DrainNodeResultWire { nodeName: string; cordoned: boolean; dryRun: boolean; evictedPods: string[]; skippedPods: string[] }
export interface PodLogsWire { namespace: string; podName: string; container: string; lines: string[]; truncated: boolean }
export interface ExecResultWire { [key: string]: unknown }
export interface ClusterConnectResultWire { clusterId: string; connected: boolean; reachable: boolean; serverVersion: string; platform: string; provider: string; latencyMs: number; reason?: string; checkedAt: string }
export interface ClusterHealthReportWire {
  clusterId: string; status: string; reachable: boolean; nodesReady: number; nodesNotReady: number; podsByPhase: Record<string, number>; warningEvents: number;
  components: { name: string; healthy: boolean; message?: string }[]; partial: boolean; checkedAt: string;
}
export interface ClusterVersionInfoWire { clusterId: string; gitVersion: string; major: string; minor: string; platform: string; provider: string; goVersion: string; compiler: string; buildDate: string }
export interface ClusterCapabilitiesWire { clusterId: string; groups: { groupVersion: string; resources: { name: string; kind: string; namespaced: boolean; verbs: string[] }[] }[]; truncated: boolean; partial: boolean }
export interface InterfaceCountersWire { name: string; rxBytes: number; txBytes: number; rxErrors: number; txErrors: number }
export interface NodeNetworkWire { node: string; observedAt: string; interfaces: InterfaceCountersWire[] }
export interface ClusterNetworkWire { clusterId: string; nodes: NodeNetworkWire[]; partial: boolean }
export interface ClusterRefreshResultWire { clusterId: string; reachable: boolean; serverVersion: string; nodeCount: number; namespaceCount: number; refreshedAt: string }
export interface NodeDetailWire extends NodeWire { labels: StringMap; annotations: StringMap; addresses: { type: string; address: string }[]; podCidr: string; containerRuntime: string; kernelVersion: string; createdAt: string }
export interface NodeMetricsWire { nodeName: string; capacity: AmountsWire; allocatable: AmountsWire; requested: AmountsWire; limits: AmountsWire; cpuUtilizationPct: number; memoryUtilizationPct: number; podCount: number }
export interface WorkloadConditionWire { type: string; status: string; reason: string; message: string }
export interface WorkloadDetailWire extends WorkloadWire {
  available: number; updated: number; strategy: string; selector: StringMap; annotations: StringMap; conditions: WorkloadConditionWire[]; revision: number; resourceVersion: string; paused: boolean;
}
export interface WorkloadStatusWire {
  kind: string; namespace: string; name: string; desired: number; ready: number; updated: number; available: number; observedGeneration: number; healthy: boolean; conditions: WorkloadConditionWire[];
}
export interface PodDetailWire extends PodWire {
  podIp: string; hostIp: string; qosClass: string; serviceAccount: string; labels: StringMap; annotations: StringMap; conditions: { type: string; status: string; reason: string; message: string }[];
  containers: ContainerWire[]; volumes: { kind: string; name: string }[]; resourceVersion: string; createdAt: string;
}
export interface PodMetricsWire { namespace: string; podName: string; phase: string; requests: StringMap; limits: StringMap; containers: ContainerWire[] }
export type ConfigMapDetailWire = ConfigMapWire & { data: StringMap };
