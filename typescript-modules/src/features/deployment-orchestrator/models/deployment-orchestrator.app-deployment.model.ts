export interface AppDeploymentWire {
  readonly id: string;
  readonly appId: string;
  readonly environment: string;
  readonly status: string;
  readonly image: { readonly repository: string };
  readonly target: { readonly type: string };
  readonly failure?: { readonly phase: string; readonly message: string };
  readonly createdAt: string;
  readonly phases?: readonly { readonly name: string; readonly message?: string }[];
  readonly version?: number;
  readonly requestedBy?: { readonly id: string };
}

export interface AppDeploymentRow extends AppDeploymentWire {
  readonly appName: string;
}

export interface AppSummary {
  readonly id: string;
  readonly name: string;
  readonly ownerTeam?: string;
  readonly source?: { readonly imageRepository?: string };
}

export interface AppEnvironmentRow {
  readonly name: string;
  readonly target: { readonly type: string; readonly clusterId?: string };
  readonly requiresApproval?: boolean;
}

export const deploymentNote = (row: AppDeploymentWire): string =>
  row.failure?.message ?? row.phases?.find((p) => p.name === "NETWORK")?.message ?? "";

export type FormValues = Readonly<Record<string, string>>;

const clean = (value: Record<string, unknown>): Record<string, unknown> =>
  Object.fromEntries(Object.entries(value).filter(([, v]) => v !== undefined && v !== "" && !(Array.isArray(v) && v.length === 0)));

const text = (form: FormValues, key: string): string => (form[key] ?? "").trim();
const num = (form: FormValues, key: string): number | undefined => (text(form, key) === "" ? undefined : Number(text(form, key)));
const lines = (form: FormValues, key: string): string[] => text(form, key).split("\n").map((l) => l.trim()).filter(Boolean);

export function applicationBody(form: FormValues): Record<string, unknown> {
  const source = clean({ repositoryId: text(form, "repositoryId"), branch: text(form, "branch"), dockerfilePath: text(form, "dockerfilePath"), contextDir: text(form, "contextDir"), imageRepository: text(form, "imageRepository"), registryId: text(form, "registryId") });
  return clean({ name: text(form, "name"), displayName: text(form, "displayName"), description: text(form, "description"), ownerTeam: text(form, "ownerTeam"), source: Object.keys(source).length ? source : undefined });
}

export function environmentBody(form: FormValues): Record<string, unknown> {
  const type = text(form, "targetType");
  const target = type === "DOCKER" ? { type, hostId: text(form, "hostId") } : { type, clusterId: text(form, "clusterId"), namespace: text(form, "namespace") };
  return { name: text(form, "name"), target, requiresApproval: form.requiresApproval === "true" };
}

/** One port per line: `8080`, `8080/UDP` or `web:8080/TCP`. */
export function parsePorts(value: string): Record<string, unknown>[] {
  return value.split("\n").map((l) => l.trim()).filter(Boolean).map((line) => {
    const [address = "", protocol = "TCP"] = line.split("/");
    const parts = address.split(":");
    return clean({ name: parts.length > 1 ? parts[0] : undefined, containerPort: Number(parts[parts.length - 1]), protocol: protocol.toUpperCase() });
  });
}

function healthCheck(form: FormValues): Record<string, unknown> | undefined {
  const type = text(form, "healthType");
  if (!type) return undefined;
  return clean({ type, path: text(form, "healthPath"), port: num(form, "healthPort"), command: lines(form, "healthCommand"), intervalSeconds: num(form, "intervalSeconds"), timeoutSeconds: num(form, "timeoutSeconds"), retries: num(form, "retries"), startPeriodSeconds: num(form, "startPeriodSeconds") });
}

function networkBody(form: FormValues): Record<string, unknown> | undefined {
  const fields = clean({ domainId: text(form, "domainId"), path: text(form, "path"), gatewayId: text(form, "gatewayId") });
  const meshEnabled = form.meshEnabled === "true";
  return meshEnabled || Object.keys(fields).length ? { meshEnabled, ...fields } : undefined;
}

export function deploymentBody(form: FormValues): Record<string, unknown> {
  const resources = clean({ cpu: text(form, "cpu"), memory: text(form, "memory") });
  return clean({
    environment: text(form, "environment"),
    image: clean({ repository: text(form, "repository"), tag: text(form, "tag"), digest: text(form, "digest") }),
    runtime: clean({ replicas: num(form, "replicas") ?? 0, ports: parsePorts(text(form, "ports")), resources: Object.keys(resources).length ? resources : undefined, healthCheck: healthCheck(form), command: lines(form, "command"), args: lines(form, "args") }),
    strategy: { type: text(form, "strategy") },
    buildId: text(form, "buildId"),
    reason: text(form, "reason"),
    approvalId: text(form, "approvalId"),
    network: networkBody(form)
  });
}

export const CLUSTER_RUNTIME_PATHS = {
  clusters: "/api/v1/clusters",
  footprint: "/api/v1/cluster/apps/footprint",
  restart: (clusterId: string, kind: string, namespace: string, name: string) =>
    `/api/v1/clusters/${[clusterId, "workloads", kind, namespace, name].map(encodeURIComponent).join("/")}/restart`
} as const;

export interface ClusterOption {
  readonly id: string;
  readonly name: string;
}

export interface AppFootprintView {
  readonly workloads: readonly { readonly kind: string; readonly namespace: string; readonly name: string; readonly ready: number; readonly desired: number }[] | null;
  readonly services: readonly {
    readonly name: string; readonly dnsName: string; readonly externalIps: readonly string[] | null; readonly loadBalancerIngress: readonly string[] | null;
    readonly ports: readonly { readonly port: number; readonly nodePort: number }[] | null;
  }[] | null;
  readonly ingresses: readonly { readonly urls: readonly string[] | null }[] | null;
}
