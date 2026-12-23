import { SettingSpec } from "../shared/types/flow.types";

type C = [string, string, string, string, string];

export interface FeatureDef {
  id: string;
  name: string;
  category: string;
  summary: string;
  planned?: boolean;
  settings: C[];
}

export function settingSpecs(def: FeatureDef): SettingSpec[] {
  return def.settings.map(([group, key, label, help, fallback]): SettingSpec => ({ group, key, label, help, fallback, kind: /^[0-9.]+$/.test(fallback) || /(_seconds|_usd|_days|_minutes|_ratio|replicas)/.test(key) ? "number" : "text" }));
}

export const FEATURES: readonly FeatureDef[] = [
  {
    id: "cluster-overview", name: "Clusters & Docker", category: "Delivery", summary: "Manage Kubernetes clusters, workloads, networking, storage, and Docker engine hosts.",
    settings: []
  },
  {
    id: "deployment-orchestrator", name: "Deployments", category: "Delivery", summary: "One command turns a container image into a running service.",
    settings: [["Defaults", "strategy", "Rollout strategy", "Used when a request does not pick one.", ""], ["Defaults", "replicas", "Replicas", "Copies of the service to run.", ""]]
  },
  {
    id: "deployment-strategies", name: "Deployment strategies", category: "Delivery", summary: "Release gradually: canary or blue-green, with automatic analysis.",
    settings: [["Rollout", "canary_steps", "Canary steps", "Traffic percentages for each step.", ""], ["Rollout", "error_threshold", "Error threshold", "Error rate that stops a rollout.", ""]]
  },
  {
    id: "gitops-reconciliation", name: "GitOps Reconciliation", category: "Delivery", summary: "Git defines the desired state; Argo CD synchronizes the cluster to match.",
    settings: [["Sync", "auto_sync", "Automatic synchronization", "Automatically apply merged changes to the cluster without manual approval.", ""], ["Sync", "drift_interval", "Drift check interval", "How frequently live cluster resources are compared against Git.", ""]]
  },
  {
    id: "environment-management", name: "Environments", category: "Environments", summary: "Create, promote, and clean up environments safely.",
    settings: [
      ["Limits", "tenant_default_quota", "Environments per tenant", "Maximum number of environments provisioned by default for a tenant.", "20"],
      ["Limits", "jit_max_seconds", "Maximum temporary access duration (seconds)", "Temporary elevated access automatically expires after this duration.", "14400"],
      ["Timing", "promo_soak_seconds", "Promotion soak duration (seconds)", "Required stability wait window before promoting to the next environment.", "300"],
      ["Timing", "env_ready_static_seconds", "Static environment readiness deadline (seconds)", "Maximum allowed time for a static environment to report healthy.", "1800"],
      ["Timing", "env_ready_preview_seconds", "Preview environment readiness deadline (seconds)", "Maximum allowed time for an ephemeral preview environment to report healthy.", "300"],
      ["Timing", "drift_interval_seconds", "Drift check interval (seconds)", "How often environment posture is compared against its declared specification.", "300"]
    ]
  },
  {
    id: "infrastructure-as-code", name: "Infrastructure as code", category: "Infrastructure", summary: "Plan, estimate cost, approve, and apply cloud resources.",
    settings: [
      ["Cost", "change_threshold_usd", "Cost increase requiring approval (United States Dollars)", "Monthly cost increase threshold that requires explicit budget approval.", "500"],
      ["Cost", "default_budget_usd", "Default monthly budget (United States Dollars)", "Default monthly cloud spend limit allocated per tenant.", "5000"],
      ["Cost", "warn_ratio", "Budget warning threshold ratio", "Fraction of allocated monthly budget at which warnings trigger.", "0.8"],
      ["Approval", "data_approver_minimum", "Required approvers for data store changes", "Minimum number of approvals needed before modifying persistent data stores.", "2"],
      ["Plan", "max_age_seconds", "Execution plan expiration window (seconds)", "Generated plans older than this duration cannot be applied.", "14400"],
      ["Drift", "drift_interval_seconds", "Drift check interval (seconds)", "How often provisioned infrastructure resources are compared with state.", "21600"]
    ]
  },
  {
    id: "kubernetes-workload-provisioning", name: "Workloads", category: "Compute & Scaling", summary: "Provision hardened Kubernetes workloads from a structured request.",
    settings: [["Defaults", "replicas_min", "Minimum replicas", "Lowest copy count permitted for provisioned workloads.", ""]]
  },
  {
    id: "autoscaling", name: "Autoscaling", category: "Compute & Scaling", summary: "Maintain Service Level Objectives during traffic peaks while staying within budget.",
    settings: [["Scaling", "signal", "Scaling signal", "Metric source evaluated to scale workload replicas.", ""], ["Scaling", "max_replicas", "Maximum replicas", "Upper replica count limit enforced by autoscaling guardrails.", ""]]
  },
  {
    id: "disaster-recovery", name: "Disaster recovery", category: "Resilience", summary: "Fail over, rehearse recovery drills, and restore workloads with audit evidence.",
    settings: [["Targets", "rto_minutes", "Recovery Time Objective (minutes)", "Maximum permitted outage duration during failover.", ""], ["Targets", "rpo_minutes", "Recovery Point Objective (minutes)", "Maximum acceptable data loss window measured in minutes.", ""], ["Drills", "drill_days", "Recovery drill cadence (days)", "Required interval between scheduled disaster recovery rehearsals.", ""]]
  },
  {
    id: "policy-as-code", name: "Policies", category: "Security", summary: "Rules written once and enforced across admissions and pipelines.",
    settings: [["Enforcement", "mode", "Enforcement mode", "Choose whether policy violations emit warnings or block execution.", ""], ["Evidence", "retention", "Compliance evidence retention", "Duration for keeping signed policy evaluation records according to compliance rules.", ""]]
  },
  {
    id: "image-security", name: "Image security", category: "Security", summary: "Ensure only signed, vulnerability-scanned container images deploy.",
    settings: [["Gate", "block_severity", "Blocking vulnerability severity", "Lowest vulnerability severity level that halts a deployment.", ""]]
  },
  {
    id: "role-based-access-control", name: "Role-Based Access Control", category: "Security", summary: "Evaluate who can perform each action on every request.",
    settings: [
      ["Time rules", "abac_allowed_start_hour_utc", "Access window start hour (Coordinated Universal Time)", "Earliest hour in Coordinated Universal Time when access policies permit entry.", "0"],
      ["Time rules", "abac_allowed_end_hour_utc", "Access window end hour (Coordinated Universal Time)", "Latest hour in Coordinated Universal Time when access policies permit entry.", "24"],
      ["Engine", "sidecar_pdp_timeout_ms", "Policy decision timeout (milliseconds)", "Maximum time allowed for policy evaluation before denying the request fail-closed.", "250"],
      ["Quota", "dev_staging_max_quota", "Development and staging quota", "Maximum concurrent resources permitted across development and staging scopes.", "100"]
    ]
  },
  {
    id: "identity-integration", name: "Identity", category: "Security", summary: "Issue short-lived identities to users, pipelines, and workloads.",
    settings: [
      ["Tokens", "user_token_ttl_seconds", "User token lifetime (seconds)", "Maximum validity duration for interactive user access tokens.", "900"],
      ["Tokens", "ci_token_ttl_seconds", "Continuous Integration token lifetime (seconds)", "Maximum validity duration for automated pipeline workload tokens.", "3600"],
      ["Sessions", "session_idle_seconds", "Session idle timeout (seconds)", "Inactivity period after which a user session automatically expires.", "1800"],
      ["Sessions", "session_max_seconds", "Maximum session duration (seconds)", "Absolute lifetime limit for an authenticated session before re-login.", "28800"],
      ["Sessions", "stepup_max_age_seconds", "Step-up verification window (seconds)", "Time window after strong authentication during which sensitive actions remain authorized.", "300"],
      ["Sync", "recon_interval_seconds", "Directory synchronization interval (seconds)", "Frequency for synchronizing groups and identities from the external directory.", "300"],
      ["Sync", "delegation_max_hops", "Maximum delegation hops", "Maximum number of chained service-to-service identity hops permitted.", "1"]
    ]
  },
  {
    id: "secrets-management", name: "Secrets", category: "Security", summary: "Store, deliver, and rotate cryptographic secrets safely.",
    settings: [["Rotation", "rotation_days", "Rotation cadence (days)", "Recommended interval in days between automatic or scheduled secret rotations.", ""]]
  },
  {
    id: "source-control-integration", name: "Source control", category: "Delivery", summary: "Connect Git hosts, register repositories, and monitor Continuous Integration.",
    settings: []
  },
  {
    id: "self-service-provisioning", name: "Self-service", category: "Developer Experience", summary: "Request platform resources idempotently.",
    settings: [["Approval", "approval_timeout", "Approval timeout", "Maximum time a provisioning request remains pending before expiring.", ""]]
  },
  {
    id: "service-templates", name: "Service templates", category: "Developer Experience", summary: "Bootstrap a new service from an approved architectural template.",
    settings: [["Upgrades", "upgrade_sla", "Template upgrade deadline", "Target duration to review and merge automated template upgrade pull requests.", ""]]
  },
  {
    id: "service-catalog", name: "Service catalog", category: "Developer Experience", summary: "Inventory of every service, its owner, and its runtime dependencies.",
    settings: [["Ownership", "require_owner", "Owner required", "Reject service registrations that do not specify an owning team.", ""]]
  },
  {
    id: "developer-portal", name: "Developer portal", category: "Developer Experience", planned: true, summary: "Unified entry interface with least-privilege delegation.",
    settings: [["Access", "step_up_actions", "Actions requiring re-authentication", "Comma-separated operations that always require a fresh identity confirmation.", ""]]
  },
  {
    id: "cost-allocation", name: "Cost allocation", category: "Financial Operations", summary: "Attribute cloud spend to an owner, budget, and audit trail.",
    settings: [["Model", "allocation_basis", "Allocation basis", "Method used to distribute shared platform infrastructure costs across tenants.", ""], ["Budget", "budget_alert", "Budget alert threshold", "Spend threshold percentage that triggers budget notifications.", ""]]
  },
  {
    id: "platform-regime", name: "Regulatory regime", category: "Governance", summary: "Data residency and cryptographic key custody constraints per tenant.",
    settings: [["Residency", "regions", "Allowed geographic regions", "Permitted cloud regions enforced for tenant data storage and compute.", ""]]
  },
  {
    id: "service-templates", name: "Service templates", category: "Developer Experience", summary: "Create new services from approved templates and keep them upgraded.",
    settings: []
  },
  {
    id: "platform-audit-trail", name: "Audit trail", category: "Governance", summary: "Tamper-evident audit record of platform actions.",
    settings: [["Retention", "retention", "Audit record retention period", "Minimum duration immutable audit records remain queryable.", ""]]
  },
  {
    id: "health-checks", name: "Health checks", category: "Observability", summary: "Route live traffic exclusively to healthy service instances.",
    settings: [["Probes", "interval", "Probe interval", "Frequency in seconds between consecutive readiness and liveness probes.", ""], ["Probes", "failure_threshold", "Failures before unhealthy", "Consecutive failed probe responses required before marking an instance unhealthy.", ""]]
  },
  {
    id: "centralized-observability", name: "Observability", category: "Observability", summary: "Logs, metrics, and distributed traces unified per service.",
    settings: [["Logs", "retention", "Log retention period", "Number of days centralized application logs remain indexed and searchable.", ""], ["Metrics", "scrape_interval", "Metrics scrape interval", "How frequently metrics endpoints are polled by the collector.", ""], ["Tracing", "sample_rate", "Trace sampling rate", "Proportion of requests recorded for distributed trace inspection.", ""]]
  },
  {
    id: "slo-management", name: "Service Level Objectives", category: "Site Reliability Engineering", summary: "Measure service reliability and manage error budgets deliberately.",
    settings: [["Objective", "target", "Service Level Objective target", "Reliability percentage threshold expected over the compliance window.", ""]]
  },
  {
    id: "incident-management", name: "Incidents", category: "Site Reliability Engineering", summary: "Detect, triage, and coordinate incident resolution.",
    settings: [["Paging", "escalation", "Escalation delay", "Wait duration before unacknowledged alerts page the secondary responder.", ""]]
  }
];
