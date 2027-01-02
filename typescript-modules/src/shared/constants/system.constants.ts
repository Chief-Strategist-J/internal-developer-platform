export const SYSTEM_CONSTANTS = {
  DEFAULT_PORT: 8080,
  DEFAULT_ADMIN_PORT: 9090,
  DEFAULT_HOST: "0.0.0.0",
  DEFAULT_ADMIN_HOST: "127.0.0.1",
  SERVICE_NAME: "idp-typescript-service",
  SERVER_IDLE_TIMEOUT_MS: 75000,
  SERVER_DRAIN_TIMEOUT_MS: 5000
} as const;

export const CLUSTER_SELECT = {
  path: "/api/v1/clusters",
  label: "Cluster",
  hint: "Deployments go to the platform's own cluster.",
  noTarget: "The platform reports no cluster it can deploy to.",
  empty: "No cluster found",
  failed: "Clusters could not be loaded.",
  create: "Create new cluster (Google Cloud)"
} as const;

export const OIDC_CONSTANTS = {
  TENANT_HEADER: "x-tenant-id",
  DISCOVERY_PATH: "/.well-known/openid-configuration",
  AUTHORIZE_PATH: "/api/v1/identity/oidc/authorize",
  CALLBACK_PATH: "/api/v1/identity/oidc/callback",
  LOGOUT_PATH: "/api/v1/identity/sessions:logout",
  SCOPE: "openid email profile",
  FLOW_TTL_SECONDS: 600,
  /** Replaces the signature in the page's copy of the access token: claims stay readable, the copy authenticates nothing. */
  PAGE_TOKEN_MARK: "cookie"
} as const;
