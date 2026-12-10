import { DataSource } from "../shared/ui/live-data";

const s = (label: string, path: string): DataSource => ({ label, path });

// Read APIs listed in src/api/contracts/openapi/v1.yaml. A feature missing here has none.
export const FEATURE_SOURCES: Readonly<Record<string, readonly DataSource[]>> = {
  "deployment-orchestrator": [s("Deployments", "/api/v1/deployments"), s("Clusters", "/api/v1/clusters")],
  "gitops-reconciliation": [s("Reconciliations", "/api/v1/reconciliations")],
  "environment-management": [s("Environments", "/v1/environments"), s("Environment types", "/v1/env-types"), s("Flows", "/v1/flows")],
  "kubernetes-workload-provisioning": [s("Clusters", "/api/v1/clusters")],
  "disaster-recovery": [s("Recovery plans", "/api/v1/dr/plans")],
  "policy-as-code": [s("Policies", "/api/v1/policies")],
  "image-security": [s("Image inventory", "/api/v1/image-security/inventory"), s("Backends", "/api/v1/image-security/backends")],
  "role-based-access-control": [s("You", "/api/v1/auth/me"), s("Temporary grants", "/api/v1/auth/jit/grants")],
  "identity-integration": [s("Providers", "/api/v1/identity/providers"), s("Issuers", "/api/v1/identity/issuers"), s("Sessions", "/api/v1/identity/sessions"), s("Audit log", "/api/v1/identity/audit-logs")],
  "platform-regime": [s("Active regime", "/api/v1/regimes/active")],
  "health-checks": [s("Liveness", "/healthz"), s("Readiness", "/readyz")]
};
