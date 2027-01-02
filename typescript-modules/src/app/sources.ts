import { DataSource } from "../shared/ui/live-data";
import { DEPLOYMENT_ROWS } from "../features/deployment-orchestrator/ui/deployment-row-detail";

const s = (label: string, path: string): DataSource => ({ label, path });

// Read APIs listed in src/api/contracts/openapi/v1.yaml. A feature missing here has none.
export const FEATURE_SOURCES: Readonly<Record<string, readonly DataSource[]>> = {
  "deployment-orchestrator": [{ ...s("Deployments", "/api/v1/deployments"), ...DEPLOYMENT_ROWS }, s("Clusters", "/api/v1/clusters")],
  "gitops-reconciliation": [s("Reconciliations", "/api/v1/reconciliations")],
  "environment-management": [s("Environments", "/v1/environments"), s("Environment types", "/v1/env-types"), s("Flows", "/v1/flows")],
  "kubernetes-workload-provisioning": [s("Clusters", "/api/v1/clusters")],
  "infrastructure-as-code": [s("Modules", "/api/v1/iac/modules"), s("Runs", "/api/v1/iac/runs"), s("Resources", "/api/v1/iac/resources"), s("Cost", "/api/v1/iac/cost"), s("Savings", "/api/v1/iac/savings")],
  "self-service-provisioning": [s("Clusters", "/api/v1/clusters")],
  "deployment-strategies": [s("Rollouts", "/api/v1/deployment-strategies/rollouts")],
  "source-control-integration": [s("Providers", "/api/v1/source-control/providers"), s("Connections", "/api/v1/source-control/connections"), s("Repositories", "/api/v1/source-control/repositories"), s("Webhook DLQ", "/api/v1/source-control/webhooks/dead-letter")],
  "service-catalog": [s("Services", "/api/v1/services")],
  "cost-allocation": [s("Your published statement lines", "/api/v1/cost-allocation/runs")],
  "disaster-recovery": [s("Recovery plans", "/api/v1/dr/plans")],
  "policy-as-code": [s("Policies", "/api/v1/policies")],
  "image-security": [s("Image inventory", "/api/v1/image-security/inventory"), s("Backends", "/api/v1/image-security/backends")],
  "role-based-access-control": [s("You", "/api/v1/auth/me"), s("Temporary grants", "/api/v1/auth/jit/grants")],
  "identity-integration": [s("Providers", "/api/v1/identity/providers"), s("Issuers", "/api/v1/identity/issuers"), s("Sessions", "/api/v1/identity/sessions"), s("Audit log", "/api/v1/identity/audit-logs")],
  "platform-regime": [s("Active regime", "/api/v1/regimes/active")],
  "platform-audit-trail": [s("Audit events", "/api/v1/audit/events")],
  "slo-management": [s("SLOs", "/api/v1/slo-management/slos"), s("Scorecards", "/api/v1/slo-management/scorecards")],
  "centralized-observability": [{ ...s("Logs", "/api/v1/observability/logs"), firstPageOnly: true }],
  "incident-management": [s("Incidents", "/api/v1/incidents")],
  "service-templates": [s("Templates", "/api/v1/service-templates"), s("Lineage", "/api/v1/service-templates/lineage")],
  "health-checks": [s("Liveness", "/healthz"), s("Readiness", "/readyz")]
};
