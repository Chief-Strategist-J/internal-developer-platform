export type ComponentKind = "agent" | "collector";
export type PlanAction = "INSTALL" | "REPLACE" | "REMOVE" | "RESTART";
export type PlanItemState = "PENDING" | "DONE" | "FAILED";
export type PlanStatus = "DRAFT" | "APPROVED" | "REJECTED" | "EXECUTING" | "EXECUTED" | "FAILED" | "ROLLING_BACK" | "ROLLED_BACK";
export type HealthCheckType = "http" | "tcp";

export interface Mount {
  source: string;
  target: string;
}

export interface ComponentSpec {
  image: string;
  containerPort?: number;
  hostPort?: number;
  arguments?: string[];
  mounts?: Mount[];
  container?: string;
}

export interface SaveIntegrationRequest {
  kind: ComponentKind;
  monitors: string;
  spec: ComponentSpec;
}

export interface Integration {
  name: string;
  kind: ComponentKind;
  monitors: string;
  spec: ComponentSpec;
  version: number;
}

export interface PlanItem {
  action: PlanAction;
  name: string;
  kind: ComponentKind;
  monitors: string;
  spec: ComponentSpec;
  previous?: ComponentSpec;
  state: PlanItemState;
}

export interface Plan {
  id: string;
  serverId: string;
  discoveryId: string;
  status: PlanStatus;
  items: PlanItem[];
  warnings: string[];
  failure?: string;
  approvedBy?: string;
  version: number;
  createdAt: string;
}

export interface GeneratePlanRequest {
  serverId: string;
}

export interface ModifyPlanRequest {
  items: string[];
}

export interface Application {
  id: string;
  name: string;
  source: string;
  technology: string;
  status: string;
  ports?: string;
  logSources: string[];
  processes: string[];
}

export interface LogActivity { source: string; lines: number; errors: number; hourly: number[] }
export interface LogErrorGroup { source: string; pattern: string; count: number; firstSeen: string; lastSeen: string }
export interface LogSummary { since: string; sources: LogActivity[]; topErrors: LogErrorGroup[]; errorGroups: number }

/** The longest part of a grouped error line that has no replaced number, for the substring search. */
export function errorSearchText(pattern: string): string {
  return pattern.split("#").reduce((best, part) => (part.length > best.length ? part : best), "").trim();
}

/** Docker reports "Up 2 hours" or "Exited (1) …"; systemd services report their sub state. */
export function applicationState(status: string): "Running" | "Stopped" | "Other" {
  if (/^(up|running)\b/i.test(status) && !/paused|unhealthy/i.test(status)) return "Running";
  return /^(exited|dead)\b/i.test(status) ? "Stopped" : "Other";
}

export interface ApplicationPorts {
  ports: string;
}

export interface ApplicationTechnology {
  technology: string;
}

export interface SaveCheckRequest {
  type: HealthCheckType;
  target: string;
  periodSeconds: number;
  timeoutSeconds: number;
  failureThreshold: number;
  successThreshold: number;
}

export interface HealthCheck extends SaveCheckRequest {
  id: string;
  serverId: string;
  applicationId: string;
  createdAt: string;
}

export interface IntegrationForm {
  name: string;
  kind: ComponentKind;
  monitors: string;
  image: string;
  containerPort: string;
  hostPort: string;
  argumentsCsv: string;
  mountsJson: string;
  container: string;
}

export const EMPTY_INTEGRATION_FORM: IntegrationForm = {
  name: "",
  kind: "collector",
  monitors: "host",
  image: "",
  containerPort: "",
  hostPort: "",
  argumentsCsv: "",
  mountsJson: "",
  container: ""
};

export interface HealthCheckForm {
  type: HealthCheckType;
  target: string;
  periodSeconds: string;
  timeoutSeconds: string;
  failureThreshold: string;
  successThreshold: string;
}

export const EMPTY_HEALTH_CHECK_FORM: HealthCheckForm = {
  type: "http",
  target: "",
  periodSeconds: "",
  timeoutSeconds: "",
  failureThreshold: "",
  successThreshold: ""
};

const enc = encodeURIComponent;
const API_BASE = "/api/v1/server-deployment";

export const MONITORING_PATHS = {
  integrations: `${API_BASE}/monitoring-integrations`,
  integration: (name: string) => `${API_BASE}/monitoring-integrations/${enc(name)}`,
  plans: `${API_BASE}/monitoring-plans`,
  planGenerate: `${API_BASE}/monitoring-plans/generate`,
  planGenerateValidate: `${API_BASE}/monitoring-plans/generate:validate`,
  plan: (id: string) => `${API_BASE}/monitoring-plans/${enc(id)}`,
  planExecution: (id: string) => `${API_BASE}/monitoring-plans/${enc(id)}/execution`,
  planValidate: (id: string) => `${API_BASE}/monitoring-plans/${enc(id)}/validate`,
  planApprove: (id: string) => `${API_BASE}/monitoring-plans/${enc(id)}/approve`,
  planApproveValidate: (id: string) => `${API_BASE}/monitoring-plans/${enc(id)}/approve:validate`,
  planReject: (id: string) => `${API_BASE}/monitoring-plans/${enc(id)}/reject`,
  planRejectValidate: (id: string) => `${API_BASE}/monitoring-plans/${enc(id)}/reject:validate`,
  planExecute: (id: string) => `${API_BASE}/monitoring-plans/${enc(id)}/execute`,
  planExecuteValidate: (id: string) => `${API_BASE}/monitoring-plans/${enc(id)}/execute:validate`,
  planRollback: (id: string) => `${API_BASE}/monitoring-plans/${enc(id)}/rollback`,
  planRollbackValidate: (id: string) => `${API_BASE}/monitoring-plans/${enc(id)}/rollback:validate`,
  logSummary: (serverId: string) => `${API_BASE}/servers/${enc(serverId)}/logs/summary`,
  logSearch: (serverId: string, source: string, q: string) => `${API_BASE}/servers/${enc(serverId)}/logs?${new URLSearchParams({ source, q }).toString()}`,
  applications: (serverId: string) => `${API_BASE}/servers/${enc(serverId)}/applications`,
  application: (serverId: string, appId: string) => `${API_BASE}/servers/${enc(serverId)}/applications/${enc(appId)}`,
  applicationProcesses: (serverId: string, appId: string) => `${API_BASE}/servers/${enc(serverId)}/applications/${enc(appId)}/processes`,
  applicationPorts: (serverId: string, appId: string) => `${API_BASE}/servers/${enc(serverId)}/applications/${enc(appId)}/ports`,
  applicationLogSources: (serverId: string, appId: string) => `${API_BASE}/servers/${enc(serverId)}/applications/${enc(appId)}/log-sources`,
  applicationTechnology: (serverId: string, appId: string) => `${API_BASE}/servers/${enc(serverId)}/applications/${enc(appId)}/technology`,
  applicationDependencies: (serverId: string, appId: string) => `${API_BASE}/servers/${enc(serverId)}/applications/${enc(appId)}/dependencies`,
  healthChecks: (serverId: string, appId: string) => `${API_BASE}/servers/${enc(serverId)}/applications/${enc(appId)}/health-checks`,
  healthChecksValidate: (serverId: string, appId: string) => `${API_BASE}/servers/${enc(serverId)}/applications/${enc(appId)}/health-checks:validate`
} as const;

export const COMPONENT_KINDS: readonly ComponentKind[] = ["agent", "collector"];
export const HEALTH_CHECK_TYPES: readonly HealthCheckType[] = ["http", "tcp"];

export function parseCsvList(value: string): string[] {
  return value.split(",").map((part) => part.trim()).filter(Boolean);
}

function parseOptionalPort(value: string): number | undefined {
  const trimmed = value.trim();
  if (!trimmed) return undefined;
  return Number(trimmed);
}

export function isValidOptionalPort(value: string): boolean {
  const trimmed = value.trim();
  if (!trimmed) return true;
  return /^\d{1,5}$/.test(trimmed) && Number(trimmed) > 0 && Number(trimmed) <= 65535;
}

export function parseMountsJson(raw: string): { mounts?: Mount[]; error?: string } {
  const trimmed = raw.trim();
  if (!trimmed) return {};
  try {
    const parsed = JSON.parse(trimmed) as unknown;
    if (!Array.isArray(parsed)) return { error: "Mounts must be a JSON array of { source, target } objects" };
    for (const item of parsed) {
      if (!item || typeof item !== "object" || typeof (item as Mount).source !== "string" || typeof (item as Mount).target !== "string") {
        return { error: "Each mount must include string source and target fields" };
      }
    }
    return { mounts: parsed as Mount[] };
  } catch {
    return { error: "Invalid JSON for mounts" };
  }
}

export function integrationFormErrors(form: IntegrationForm): Partial<Record<keyof IntegrationForm, string>> {
  const errors: Partial<Record<keyof IntegrationForm, string>> = {};
  if (!form.name.trim()) errors.name = "Integration name is required";
  if (!form.monitors.trim()) errors.monitors = "Monitors target is required (for example: host)";
  if (!form.image.trim()) errors.image = "Container image is required";
  if (!isValidOptionalPort(form.containerPort)) errors.containerPort = "Port from 1 to 65535";
  if (!isValidOptionalPort(form.hostPort)) errors.hostPort = "Port from 1 to 65535";
  const mounts = parseMountsJson(form.mountsJson);
  if (mounts.error) errors.mountsJson = mounts.error;
  return errors;
}

export function toSaveIntegrationRequest(form: IntegrationForm): SaveIntegrationRequest {
  const args = parseCsvList(form.argumentsCsv);
  const { mounts } = parseMountsJson(form.mountsJson);
  const containerPort = parseOptionalPort(form.containerPort);
  const hostPort = parseOptionalPort(form.hostPort);
  return {
    kind: form.kind,
    monitors: form.monitors.trim(),
    spec: {
      image: form.image.trim(),
      ...(containerPort !== undefined ? { containerPort } : {}),
      ...(hostPort !== undefined ? { hostPort } : {}),
      ...(args.length > 0 ? { arguments: args } : {}),
      ...(mounts && mounts.length > 0 ? { mounts } : {}),
      ...(form.container.trim() ? { container: form.container.trim() } : {})
    }
  };
}

export function toIntegrationForm(item: Integration): IntegrationForm {
  return {
    name: item.name,
    kind: item.kind,
    monitors: item.monitors,
    image: item.spec.image,
    containerPort: item.spec.containerPort ? String(item.spec.containerPort) : "",
    hostPort: item.spec.hostPort ? String(item.spec.hostPort) : "",
    argumentsCsv: item.spec.arguments?.join(", ") ?? "",
    mountsJson: item.spec.mounts?.length ? JSON.stringify(item.spec.mounts, null, 2) : "",
    container: item.spec.container ?? ""
  };
}

const isPositiveInt = (value: string) => /^\d+$/.test(value.trim()) && Number(value.trim()) >= 1;

export function healthCheckFormErrors(form: HealthCheckForm): Partial<Record<keyof HealthCheckForm, string>> {
  const errors: Partial<Record<keyof HealthCheckForm, string>> = {};
  if (!form.target.trim()) errors.target = "Target URL or host:port is required";
  if (!isPositiveInt(form.periodSeconds)) errors.periodSeconds = "Enter a whole number >= 1";
  if (!isPositiveInt(form.timeoutSeconds)) errors.timeoutSeconds = "Enter a whole number >= 1";
  if (!isPositiveInt(form.failureThreshold)) errors.failureThreshold = "Enter a whole number >= 1";
  if (!isPositiveInt(form.successThreshold)) errors.successThreshold = "Enter a whole number >= 1";
  return errors;
}

export function toSaveCheckRequest(form: HealthCheckForm): SaveCheckRequest {
  return {
    type: form.type,
    target: form.target.trim(),
    periodSeconds: Number(form.periodSeconds),
    timeoutSeconds: Number(form.timeoutSeconds),
    failureThreshold: Number(form.failureThreshold),
    successThreshold: Number(form.successThreshold)
  };
}

export interface PlanActionFlags {
  modify: boolean;
  approve: boolean;
  reject: boolean;
  execute: boolean;
  rollback: boolean;
}

export function planAllowedActions(status: PlanStatus): PlanActionFlags {
  return {
    modify: status === "DRAFT",
    approve: status === "DRAFT",
    reject: status === "DRAFT" || status === "APPROVED",
    execute: status === "APPROVED",
    rollback: status === "EXECUTED" || status === "FAILED"
  };
}
