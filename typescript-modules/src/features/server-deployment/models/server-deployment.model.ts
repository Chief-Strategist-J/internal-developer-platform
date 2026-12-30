export interface Server { id: string; name: string; host: string; port: number; user: string; fingerprint: string; trusted: boolean; webServer?: WebServer; activeWebServer?: WebServer }
export interface Check { name: string; ok: boolean; detail: string }
export interface TestResult { server: Server; ready: boolean; checks: Check[] }
export interface App { id: string; serverId: string; name: string; repositoryId: string; containerPort: number; hostname: string; url: string; status: string; liveCommit?: string; certExpiresAt?: string }
export interface Release { id: string; appId: string; commitSha: string; source?: DeploySource; runId?: string; rollback: boolean; status: string; failure?: string; log?: string; createdAt: string }
export interface Repository { repositoryId: string; owner: string; name: string; defaultBranch?: string }
export interface Commit { sha: string; message: string }

export const WEB_SERVERS = ["nginx", "apache", "traefik"] as const;
export type WebServer = (typeof WEB_SERVERS)[number];
export type DeploySource = "commit" | "image";
export const DEPLOY_SOURCES: { value: DeploySource; label: string }[] = [{ value: "commit", label: "Build on server" }, { value: "image", label: "Send my built image" }];
export const DNS_PROVIDERS = [{ value: "ROUTE53", label: "Amazon Route 53" }, { value: "CLOUD_DNS", label: "Google Cloud DNS" }];

export interface SetupRun { id: string; serverId: string; webServer: WebServer; status: "RUNNING" | "SUCCEEDED" | "FAILED"; failure?: string; log?: string; createdAt: string }
export interface Certificate { appId: string; state: "NONE" | "ACTIVE" | "EXPIRING" | "EXPIRED" | "FAILED"; expiresAt?: string; error?: string }
export interface DnsState { appId: string; hostname: string; state: "NOT_CONFIGURED" | "ACTIVE" | "PENDING" | "MISSING" | "CONFLICT"; provider?: string; zoneRef?: string; cloudConnectionId?: string; type?: string; value?: string; detail?: string }
export interface CloudConnection { connectionId: string; name: string; provider: string }

export const POLL_MS = 2000;

export const PATHS = {
  connections: "/api/v1/cloud-connections",
  servers: "/api/v1/server-deployment/servers",
  apps: "/api/v1/server-deployment/apps",
  releases: "/api/v1/server-deployment/releases",
  repositories: "/api/v1/source-control/repositories"
} as const;

export const DEFAULT_SSH_PORT = "22";

export interface ServerForm { name: string; host: string; port: string; user: string; privateKey: string }
export const EMPTY_SERVER: ServerForm = { name: "", host: "", port: DEFAULT_SSH_PORT, user: "", privateKey: "" };

export interface AppForm { serverId: string; name: string; repositoryId: string; branch: string; commitSha: string; containerPort: string; hostname: string; dockerfile: string }
export const EMPTY_APP: AppForm = { serverId: "", name: "", repositoryId: "", branch: "", commitSha: "", containerPort: "", hostname: "", dockerfile: "" };

const NAME = /^[a-z][a-z0-9-]{1,62}$/;
const NAME_HINT = "2-63 lowercase letters, digits or hyphens, starting with a letter";
const HOST = /^[A-Za-z0-9:]([A-Za-z0-9.:-]{0,251}[A-Za-z0-9])?$/;

const port = (value: string) => (/^\d{1,5}$/.test(value) && Number(value) > 0 && Number(value) <= 65535 ? "" : "A port from 1 to 65535");

type Errors<T> = Partial<Record<keyof T, string>>;

const only = <T,>(entries: Errors<T>): Errors<T> => Object.fromEntries(Object.entries(entries).filter(([, v]) => v)) as Errors<T>;

export function serverErrors(f: ServerForm): Errors<ServerForm> {
  return only<ServerForm>({
    name: NAME.test(f.name) ? "" : NAME_HINT,
    host: HOST.test(f.host.trim()) ? "" : "An IP address or hostname",
    port: port(f.port),
    user: /^[a-z_][a-z0-9_-]{0,31}$/.test(f.user) ? "" : "The Linux user name",
    privateKey: f.privateKey.includes("PRIVATE KEY") ? "" : "Paste the whole private key, including the BEGIN and END lines"
  });
}

export function appErrors(f: AppForm): Errors<AppForm> {
  return only<AppForm>({
    serverId: f.serverId ? "" : "Choose a server",
    repositoryId: f.repositoryId ? "" : "Choose a repository",
    commitSha: f.commitSha ? "" : "Choose a commit",
    name: NAME.test(f.name) ? "" : NAME_HINT,
    containerPort: port(f.containerPort),
    hostname: !f.hostname || HOST.test(f.hostname.trim()) ? "" : "An IP address or hostname"
  });
}
