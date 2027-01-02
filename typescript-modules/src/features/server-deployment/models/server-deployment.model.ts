import type { SettingSpec } from "../../../shared/types/flow.types";

export interface Server { discoverOnTrust?: boolean; setUpOnTrust?: boolean; id: string; name: string; host: string; port: number; user: string; fingerprint: string; trusted: boolean; webServer?: WebServer; activeWebServer?: WebServer; kubernetes?: boolean; collectLogs?: boolean }
export interface LogLine { id: number; source: string; at: string; line: string }
export interface LogPage { items: LogLine[]; nextCursor?: string; sources: string[] }
export interface LogView { open: boolean; source: string; text: string; page: LogPage | null }
export const EMPTY_LOG_VIEW: LogView = { open: false, source: "", text: "", page: null };
export interface Check { name: string; ok: boolean; detail: string }
export interface TestResult { server: Server; ready: boolean; checks: Check[]; refused?: string[] }
export interface App { id: string; serverId: string; name: string; repositoryId: string; containerPort: number; hostname: string; url: string; status: string; liveCommit?: string; runtime?: Runtime; certExpiresAt?: string }
export interface Release { id: string; appId: string; commitSha: string; source?: DeploySource; runId?: string; image?: string; runtime?: Runtime; rollback: boolean; status: string; failure?: string; log?: string; createdAt: string }
export interface Repository { repositoryId: string; owner: string; name: string; defaultBranch?: string }
export interface Commit { sha: string; message: string }

export const WEB_SERVERS = ["none", "apache", "nginx", "traefik", "caddy", "haproxy", "envoy", "lighttpd"] as const;
export type WebServer = (typeof WEB_SERVERS)[number];
export type DeploySource = "commit" | "image";
export type Runtime = "docker" | "kubernetes";
export const RUNTIME_LABELS: Record<Runtime, string> = { docker: "Docker", kubernetes: "Kubernetes (k3s)" };
export const DEPLOY_SOURCES: { value: DeploySource; label: string }[] = [{ value: "commit", label: "Build on server" }, { value: "image", label: "Send my built image" }];
export const DNS_PROVIDERS = [{ value: "ROUTE53", label: "Amazon Route 53" }, { value: "CLOUD_DNS", label: "Google Cloud DNS" }];

export interface SetupRun { id: string; serverId: string; webServer: WebServer; installKubernetes?: boolean; status: "RUNNING" | "SUCCEEDED" | "FAILED"; failure?: string; log?: string; createdAt: string }
export interface Certificate { appId: string; state: "NONE" | "ACTIVE" | "EXPIRING" | "EXPIRED" | "FAILED"; expiresAt?: string; error?: string }
export interface DnsState { appId: string; hostname: string; state: "NOT_CONFIGURED" | "ACTIVE" | "PENDING" | "MISSING" | "CONFLICT"; provider?: string; zoneRef?: string; cloudConnectionId?: string; type?: string; value?: string; detail?: string }
export interface CloudConnection { connectionId: string; name: string; provider: string }

export const POLL_MS = 2000;
export const TRUNCATED = "Only part of the list is shown.";
export interface Page<T> { items: T[]; truncated: boolean }

export const SETTING_SPECS: readonly SettingSpec[] = [
  { key: "acme_directory_url", group: "Certificates", label: "ACME directory URL", help: "The default is Let's Encrypt production. For trial runs use its staging directory. Certificates need a public hostname, so a purely local machine cannot get one.", kind: "text", fallback: "" },
  { key: "acme_email", group: "Certificates", label: "ACME e-mail", help: "Optional. Used by the certificate authority for expiry and account notices.", kind: "text", fallback: "" },
  { key: "acme_http_port", group: "Certificates", label: "ACME challenge port", help: "Local port that answers the certificate challenge.", kind: "number", fallback: "", limit: "1024 to 65535" },
  { key: "cert_alert_window_days", group: "Certificates", label: "Expiry warning (days)", help: "A certificate is shown as expiring this many days before it ends.", kind: "number", fallback: "" },
  { key: "log_retention_hours", group: "Logs", label: "Keep server logs (hours)", help: "Copied server logs older than this are deleted.", kind: "number", fallback: "" },
  { key: "traefik_image", group: "Web server", label: "Traefik image", help: "Image used when a server runs Traefik.", kind: "text", fallback: "" }
];

export interface SetupDraft { webServer?: WebServer; installKubernetes: boolean }
export interface SetupHistory { open: boolean; runs: readonly SetupRun[]; truncated: boolean; run: SetupRun | null }
export const EMPTY_SETUP_HISTORY: SetupHistory = { open: false, runs: [], truncated: false, run: null };
export interface AppCardModel { open: boolean; releases: readonly Release[]; truncated: boolean; release: Release | null; commits: readonly Commit[]; commit: string; source: DeploySource; runId: string; image: string; runtime: string | null }
export const EMPTY_CARD: AppCardModel = { open: false, releases: [], truncated: false, release: null, commits: [], commit: "", source: "commit", runId: "", image: "", runtime: null };
export interface DnsForm { provider: string; zoneRef: string; cloudConnectionId: string; ttl: number | string }
export interface DomainModel { certificate: Certificate | null; dns: DnsState | null; connections: readonly CloudConnection[]; form: DnsForm }
export const EMPTY_DOMAIN: DomainModel = { certificate: null, dns: null, connections: [], form: { provider: "", zoneRef: "", cloudConnectionId: "", ttl: "" } };

/** What a setup run installed; it says nothing about how a given deployment runs. */
export const setupRuntime = (run: SetupRun) => (run.installKubernetes ? "with Kubernetes (k3s)" : "with Docker, without k3s");

export const PATHS = {
  connections: "/api/v1/cloud-connections",
  settings: "/api/v1/server-deployment/settings",
  servers: "/api/v1/server-deployment/servers",
  apps: "/api/v1/server-deployment/apps",
  releases: "/api/v1/server-deployment/releases",
  repositories: "/api/v1/source-control/repositories"
} as const;

export const DEFAULT_SSH_PORT = "22";

export interface ServerForm { name: string; host: string; port: string; user: string; privateKey: string; discover: boolean; collectLogs: boolean; setUp: boolean }
export const EMPTY_SERVER: ServerForm = { name: "", host: "", port: DEFAULT_SSH_PORT, user: "", privateKey: "", discover: false, collectLogs: false, setUp: false };
/** What was ticked when the server was added and waits for the fingerprint to be confirmed. */

export interface AppForm { source: DeploySource; image: string; runId: string; serverId: string; name: string; repositoryId: string; branch: string; commitSha: string; containerPort: string; hostname: string; dockerfile: string }
export const EMPTY_APP: AppForm = { source: "commit", image: "", runId: "", serverId: "", name: "", repositoryId: "", branch: "", commitSha: "", containerPort: "", hostname: "", dockerfile: "" };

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

/** An image deploy names exactly one of an image reference or a built deployment. */
export const oneImage = (image: string, runId: string) => Boolean(image.trim()) !== Boolean(runId.trim());

export function appErrors(f: AppForm): Errors<AppForm> {
  const built = f.source === "commit";
  return only<AppForm>({
    image: built || oneImage(f.image, f.runId) ? "" : "Give either an image reference or the deployment that built the image",
    serverId: f.serverId ? "" : "Choose a server",
    repositoryId: !built || f.repositoryId ? "" : "Choose a repository",
    commitSha: !built || f.commitSha ? "" : "Choose a commit",
    name: NAME.test(f.name) ? "" : NAME_HINT,
    containerPort: port(f.containerPort),
    hostname: !f.hostname || HOST.test(f.hostname.trim()) ? "" : "An IP address or hostname"
  });
}
