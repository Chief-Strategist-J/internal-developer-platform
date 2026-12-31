import { isValidOptionalPort, parseCsvList, parseMountsJson, type ComponentKind, type ComponentSpec, type Mount } from "./server-deployment.monitoring.model";

export interface Component {
  id: string;
  serverId: string;
  planId?: string;
  name: string;
  kind: ComponentKind;
  spec: ComponentSpec;
  createdAt: string;
}

export interface RegisterComponentRequest {
  serverId: string;
  integration: string;
}

export interface AdoptRequest {
  serverId: string;
  name: string;
  container: string;
}

export interface EnrollmentRequest {
  serverId: string;
  ttlSeconds: number;
}

/** Returned once on creation; only its hash is stored server-side. */
export interface Enrollment {
  token: string;
  serverId: string;
  expiresAt: string;
}

export interface EnrollRequest {
  token: string;
  name: string;
  container: string;
}

export interface ChangeComponentRequest {
  image?: string;
  containerPort?: number;
  hostPort?: number;
  arguments?: string[];
  mounts?: Mount[];
}

export interface ComponentState {
  state: string;
  running: boolean;
  restarts: number;
  imageId: string;
}

export interface RuntimeLog {
  log: string;
}

export interface ConnectionRequest {
  serverId: string;
}

export interface HostKeyRequest {
  serverId: string;
  fingerprint: string;
}

export interface Connection {
  id: string;
  type: string;
  host: string;
  port: number;
  user: string;
  fingerprint: string;
  trusted: boolean;
}

export interface ComponentChangeForm {
  image: string;
  containerPort: string;
  hostPort: string;
  argumentsCsv: string;
  mountsJson: string;
}

export const EMPTY_COMPONENT_CHANGE: ComponentChangeForm = {
  image: "",
  containerPort: "",
  hostPort: "",
  argumentsCsv: "",
  mountsJson: ""
};

const enc = encodeURIComponent;
const API_BASE = "/api/v1/server-deployment";

export const OPS_PATHS = {
  disconnect: (serverId: string) => `${API_BASE}/servers/${enc(serverId)}/disconnect`,
  disconnectValidate: (serverId: string) => `${API_BASE}/servers/${enc(serverId)}/disconnect:validate`,
  connections: `${API_BASE}/connections`,
  connection: (id: string) => `${API_BASE}/connections/${enc(id)}`,
  connectionHealth: (id: string) => `${API_BASE}/connections/${enc(id)}/health`,
  connectionPermissions: (id: string) => `${API_BASE}/connections/${enc(id)}/permissions`,
  connectionReconnect: (id: string) => `${API_BASE}/connections/${enc(id)}/reconnect`,
  sshTest: `${API_BASE}/connections/ssh/test`,
  sshValidateHostKey: `${API_BASE}/connections/ssh/validate-host-key`,
  adopt: `${API_BASE}/connections/agents/register`,
  adoptValidate: `${API_BASE}/connections/agents/register:validate`,
  agents: `${API_BASE}/agents`,
  agent: (id: string) => `${API_BASE}/agents/${enc(id)}`,
  agentAudit: (id: string) => `${API_BASE}/agents/${enc(id)}/audit`,
  agentHealth: (id: string) => `${API_BASE}/agents/${enc(id)}/health`,
  agentVersion: (id: string) => `${API_BASE}/agents/${enc(id)}/version`,
  agentConfig: (id: string) => `${API_BASE}/agents/${enc(id)}/config`,
  agentConfigValidate: (id: string) => `${API_BASE}/agents/${enc(id)}/config:validate`,
  agentRestart: (id: string) => `${API_BASE}/agents/${enc(id)}/restart`,
  agentRestartValidate: (id: string) => `${API_BASE}/agents/${enc(id)}/restart:validate`,
  agentUpgrade: (id: string) => `${API_BASE}/agents/${enc(id)}/upgrade`,
  agentUpgradeValidate: (id: string) => `${API_BASE}/agents/${enc(id)}/upgrade:validate`,
  agentUninstall: (id: string) => `${API_BASE}/agents/${enc(id)}/uninstall`,
  agentUninstallValidate: (id: string) => `${API_BASE}/agents/${enc(id)}/uninstall:validate`,
  agentRevoke: (id: string) => `${API_BASE}/agents/${enc(id)}/revoke`,
  agentRevokeValidate: (id: string) => `${API_BASE}/agents/${enc(id)}/revoke:validate`,
  enrollmentTokens: `${API_BASE}/agents/enrollment-tokens`,
  enrollmentTokensValidate: `${API_BASE}/agents/enrollment-tokens:validate`,
  agentRegister: `${API_BASE}/agents/register`,
  agentRegisterValidate: `${API_BASE}/agents/register:validate`,
  collectors: `${API_BASE}/collectors`,
  collectorsValidate: `${API_BASE}/collectors:validate`,
  collector: (id: string) => `${API_BASE}/collectors/${enc(id)}`,
  collectorAudit: (id: string) => `${API_BASE}/collectors/${enc(id)}/audit`,
  collectorStatus: (id: string) => `${API_BASE}/collectors/${enc(id)}/status`,
  collectorConfig: (id: string) => `${API_BASE}/collectors/${enc(id)}/config`,
  collectorTargets: (id: string) => `${API_BASE}/collectors/${enc(id)}/targets`,
  collectorErrors: (id: string) => `${API_BASE}/collectors/${enc(id)}/errors`,
  collectorValidate: (id: string) => `${API_BASE}/collectors/${enc(id)}/validate`,
  collectorConfigure: (id: string) => `${API_BASE}/collectors/${enc(id)}/configure`,
  collectorConfigureValidate: (id: string) => `${API_BASE}/collectors/${enc(id)}/configure:validate`,
  collectorRestart: (id: string) => `${API_BASE}/collectors/${enc(id)}/restart`,
  collectorRestartValidate: (id: string) => `${API_BASE}/collectors/${enc(id)}/restart:validate`
} as const;

export function componentChangeErrors(form: ComponentChangeForm): Partial<Record<keyof ComponentChangeForm, string>> {
  const errors: Partial<Record<keyof ComponentChangeForm, string>> = {};
  if (!isValidOptionalPort(form.containerPort)) errors.containerPort = "Port from 1 to 65535";
  if (!isValidOptionalPort(form.hostPort)) errors.hostPort = "Port from 1 to 65535";
  const mounts = parseMountsJson(form.mountsJson);
  if (mounts.error) errors.mountsJson = mounts.error;
  return errors;
}

export function toChangeComponentRequest(form: ComponentChangeForm): ChangeComponentRequest {
  const req: ChangeComponentRequest = {};
  if (form.image.trim()) req.image = form.image.trim();
  if (form.containerPort.trim()) req.containerPort = Number(form.containerPort.trim());
  if (form.hostPort.trim()) req.hostPort = Number(form.hostPort.trim());
  const args = parseCsvList(form.argumentsCsv);
  if (args.length > 0) req.arguments = args;
  const { mounts } = parseMountsJson(form.mountsJson);
  if (mounts) req.mounts = mounts;
  return req;
}

export function enrollmentFormErrors(serverId: string, ttlSeconds: string): { serverId?: string; ttlSeconds?: string } {
  const errors: { serverId?: string; ttlSeconds?: string } = {};
  if (!serverId.trim()) errors.serverId = "Select a server";
  if (!/^\d+$/.test(ttlSeconds.trim()) || Number(ttlSeconds.trim()) < 1) {
    errors.ttlSeconds = "Enter a TTL in seconds (>= 1)";
  }
  return errors;
}

export function enrollFormErrors(req: EnrollRequest): Partial<Record<keyof EnrollRequest, string>> {
  const errors: Partial<Record<keyof EnrollRequest, string>> = {};
  if (!req.token.trim()) errors.token = "Enrollment token is required";
  if (!req.name.trim()) errors.name = "Agent name is required";
  if (!req.container.trim()) errors.container = "Container name or ID is required";
  return errors;
}

export function adoptFormErrors(req: AdoptRequest): Partial<Record<keyof AdoptRequest, string>> {
  const errors: Partial<Record<keyof AdoptRequest, string>> = {};
  if (!req.serverId.trim()) errors.serverId = "Select a server";
  if (!req.name.trim()) errors.name = "Component name is required";
  if (!req.container.trim()) errors.container = "Container name or ID is required";
  return errors;
}

export function registerCollectorErrors(req: RegisterComponentRequest): Partial<Record<keyof RegisterComponentRequest, string>> {
  const errors: Partial<Record<keyof RegisterComponentRequest, string>> = {};
  if (!req.serverId.trim()) errors.serverId = "Select a server";
  if (!req.integration.trim()) errors.integration = "Select or enter an integration name";
  return errors;
}
