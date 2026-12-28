export const SYSTEM_CONSTANTS = {
  DEFAULT_PORT: 8080,
  DEFAULT_ADMIN_PORT: 9090,
  DEFAULT_HOST: "0.0.0.0",
  DEFAULT_ADMIN_HOST: "127.0.0.1",
  SERVICE_NAME: "idp-typescript-service",
  SERVER_IDLE_TIMEOUT_MS: 75000,
  SERVER_DRAIN_TIMEOUT_MS: 5000
} as const;

export const OIDC_CONSTANTS = {
  TENANT_HEADER: "x-tenant-id",
  DISCOVERY_PATH: "/.well-known/openid-configuration",
  AUTHORIZE_PATH: "/api/v1/identity/oidc/authorize",
  CALLBACK_PATH: "/api/v1/identity/oidc/callback",
  LOGOUT_PATH: "/api/v1/identity/sessions:logout",
  SCOPE: "openid email profile",
  FLOW_TTL_SECONDS: 600,
  TOKEN_HANDOFF_TTL_SECONDS: 60
} as const;
