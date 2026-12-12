// Types and named constants for source-control-integration. Provider names, auth schemes,
// capabilities and CI systems are never listed here: they come from the providers catalogue.

export const API_BASE = "/api/v1/source-control";

export const CONNECTION_STATES = ["ACTIVE", "DEGRADED", "SUSPENDED", "REVOKED"] as const;
export type ConnectionState = (typeof CONNECTION_STATES)[number];

export const RUN_STATES = ["QUEUED", "RUNNING", "SUCCEEDED", "FAILED", "CANCELLED"] as const;
export type RunState = (typeof RUN_STATES)[number];
export const TERMINAL_RUN_STATES: readonly RunState[] = ["SUCCEEDED", "FAILED", "CANCELLED"];

export type ConnectionAction = "verify" | "suspend" | "resume" | "revoke";

/** Table-driven mirror of the server state machine; the server stays the authority. */
export const ACTIONS_BY_STATE: Readonly<Record<ConnectionState, readonly ConnectionAction[]>> = {
  ACTIVE: ["verify", "suspend", "revoke"],
  DEGRADED: ["verify", "suspend", "revoke"],
  SUSPENDED: ["resume", "revoke"],
  REVOKED: []
};

/** Visible text for every state, so status never depends on colour alone. */
export const STATE_LABEL: Readonly<Record<ConnectionState | RunState, string>> = {
  ACTIVE: "Active", DEGRADED: "Degraded", SUSPENDED: "Suspended", REVOKED: "Revoked",
  QUEUED: "Queued", RUNNING: "Running", SUCCEEDED: "Succeeded", FAILED: "Failed", CANCELLED: "Cancelled"
};
export const STATE_GLYPH: Readonly<Record<ConnectionState | RunState, string>> = {
  ACTIVE: "✓", DEGRADED: "!", SUSPENDED: "‖", REVOKED: "✕",
  QUEUED: "…", RUNNING: "▶", SUCCEEDED: "✓", FAILED: "✕", CANCELLED: "⊘"
};
export const STATE_COLOR: Readonly<Record<ConnectionState | RunState, string>> = {
  ACTIVE: "green", DEGRADED: "yellow", SUSPENDED: "gray", REVOKED: "red",
  QUEUED: "gray", RUNNING: "olive", SUCCEEDED: "green", FAILED: "red", CANCELLED: "gray"
};

export const ACTION_LABEL: Readonly<Record<ConnectionAction, string>> = {
  verify: "Verify", suspend: "Suspend", resume: "Resume", revoke: "Revoke"
};
export const ACTION_WARNING: Readonly<Record<ConnectionAction, string>> = {
  verify: "Checks the stored credential against the provider now.",
  suspend: "Blocks every call to this provider until you resume it. Stored records stay readable.",
  resume: "Allows calls to this provider again after a fresh verification.",
  revoke: "Permanently disconnects this host. This cannot be undone."
};

/** Client-side mirror of the server URL rules (https, no userinfo, no query). */
export const BASE_URL_SCHEME = "https:";

export interface Provider {
  type: string;
  displayName: string;
  authSchemes: readonly string[];
  capabilities: readonly string[];
  ciSystems: readonly string[];
  /** Host pattern pre-filled in the wizard; empty when the host is always entered by the user. */
  baseUrlTemplate: string;
  /** Hosts that need a user-entered base URL (self-hosted). */
  selfHosted: boolean;
}

export interface Connection {
  publicId: string;
  name: string;
  providerType: string;
  baseUrl: string;
  authScheme: string;
  state: ConnectionState;
  scopes: readonly string[];
  lastVerifiedAt: string;
  version: string;
}

export interface Repository {
  publicId: string;
  connectionId: string;
  owner: string;
  name: string;
  purposes: readonly string[];
  capabilities: readonly string[];
  webhookStatus: string;
  state: string;
  version: string;
}

export interface CiBinding {
  publicId: string;
  repositoryId: string;
  ciSystem: string;
  pipelineRef: string;
  version: string;
}

export interface Branch { name: string; headSha: string; protected: boolean; isDefault: boolean }

/** One commit of a repository branch; deployedTo lists environments currently running it (rollback targets). */
export interface Commit { sha: string; message: string; author: string; committedAt: string; deployedTo: readonly string[] }

export interface CommitPage { items: readonly Commit[]; nextCursor: string }

export interface RunStep { state: RunState; at: string }

export interface CiRun {
  publicId: string;
  bindingId: string;
  ref: string;
  commitSha: string;
  state: RunState;
  history: readonly RunStep[];
  updatedAt: string;
}

export interface Detection { providerType: string; baseUrl: string; owner: string; name: string }

export interface ConnectionDraft {
  name: string;
  providerType: string;
  authScheme: string;
  baseUrl: string;
  /** A secrets-management path. Never a token: the type has no field for one. */
  credentialRef: string;
}

export interface RepositoryDraft {
  connectionId: string;
  owner: string;
  name: string;
  purposes: readonly string[];
}

export interface BindingDraft { ciSystem: string; pipelineRef: string }
export interface TriggerDraft { ref: string; commitSha: string }

export type ErrorKind =
  | "unauthenticated" | "forbidden" | "not_found" | "conflict" | "precondition_failed"
  | "precondition_required" | "unprocessable" | "rate_limited" | "unavailable" | "server" | "network" | "invalid";

export interface FieldProblem { pointer: string; detail: string; rule?: string }

export class ScmError extends Error {
  constructor(
    message: string,
    public readonly kind: ErrorKind,
    public readonly status: number,
    public readonly code: string,
    public readonly retryable: boolean,
    public readonly traceId: string,
    public readonly retryAfterSeconds: number | null,
    public readonly problems: readonly FieldProblem[]
  ) {
    super(message);
    this.name = "ScmError";
  }
}

/** Stable problem codes to plain wording; unknown codes fall back to the server's detail. */
export const PROBLEM_TEXT: Readonly<Record<string, string>> = {
  UNSUPPORTED_PROVIDER: "That provider is not available on this platform.",
  HOST_NOT_ALLOWED: "That host is not on your team's allowed list.",
  UNSUPPORTED_AUTH_SCHEME: "That provider does not support the chosen sign-in method.",
  SECRET_REFERENCE_UNRESOLVED: "The chosen secret could not be found. Pick another or create it in Secrets.",
  CREDENTIAL_REJECTED: "The provider rejected the stored credential.",
  PROVIDER_UNAVAILABLE: "The provider did not answer. Try again shortly.",
  REPOSITORY_NOT_ACCESSIBLE: "The provider says this repository does not exist or the credential cannot read it.",
  INSUFFICIENT_SCOPE: "The credential lacks a capability you asked for.",
  PRECONDITION_FAILED: "Someone else changed this. Reload and try again.",
  THROTTLED: "The provider is rate limiting requests.",
  SCI_UNSUPPORTED_PROVIDER: "That provider is not available on this platform.",
  SCI_UNSUPPORTED_AUTH: "That provider does not support the chosen sign-in method.",
  SCI_UNSUPPORTED_CI: "That CI system is not available for this provider.",
  SCI_HOST_NOT_ALLOWED: "That host is not on your team's allowed list.",
  SCI_SECRET_UNRESOLVED: "The chosen secret could not be found. Pick another or create it in Secrets.",
  SCI_CREDENTIAL_REJECTED: "The provider rejected the stored credential.",
  SCI_PROVIDER_UNAVAILABLE: "The provider did not answer. Try again shortly.",
  SCI_THROTTLED: "The provider is rate limiting requests.",
  SCI_REPOSITORY_NOT_ACCESSIBLE: "The provider says this repository does not exist or the credential cannot read it.",
  SCI_INSUFFICIENT_SCOPE: "The credential lacks a capability you asked for.",
  SCI_STALE_BASE: "The branch moved while the change was being made. Try again.",
  SCI_PROTECTED_BRANCH: "That branch is protected; changes go through a pull request.",
  SCI_LIMIT_REACHED: "A limit for your team has been reached.",
  SCI_CONNECTION_INACTIVE: "This connection is not active.",
  SCI_REPOSITORY_NOT_REGISTERED: "Register the repository first.",
  SCI_PIPELINE_NOT_FOUND: "The provider has no such pipeline or workflow.",
  SCI_KILL_SWITCH: "Calls to providers are switched off right now.",
  SCI_OUTCOME_UNKNOWN: "The provider may have accepted the request. Check before retrying.",
  SCI_VERSION_CONFLICT: "Someone else changed this. Reload and try again.",
  SCI_ILLEGAL_TRANSITION: "That action is not allowed in the current state."
};
