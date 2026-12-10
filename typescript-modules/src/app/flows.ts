import { SettingSpec } from "../shared/types/flow.types";

// [group, key, label, help, platform value from config/default.yaml ("" = not decided)]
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
    id: "deployment-orchestrator", name: "Deployments", category: "Delivery", summary: "One command turns a container image into a running service.",
    settings: [["Defaults", "strategy", "Rollout strategy", "Used when a request does not pick one.", ""], ["Defaults", "replicas", "Replicas", "Copies of the service to run.", ""]]
  },
  {
    id: "deployment-strategies", name: "Deployment strategies", category: "Delivery", summary: "Release gradually: canary or blue-green, with automatic analysis.",
    settings: [["Rollout", "canary_steps", "Canary steps", "Traffic percentages for each step.", ""], ["Rollout", "error_threshold", "Error threshold", "Error rate that stops a rollout.", ""]]
  },
  {
    id: "gitops-reconciliation", name: "GitOps", category: "Delivery", summary: "Git says what should run; Argo CD makes the cluster match.",
    settings: [["Sync", "auto_sync", "Automatic sync", "Apply merged changes without a click.", ""], ["Sync", "drift_interval", "Drift check interval", "How often the cluster is compared with Git.", ""]]
  },
  {
    id: "environment-management", name: "Environments", category: "Environments", summary: "Create, promote and clean up environments safely.",
    settings: [
      ["Limits", "tenant_default_quota", "Environments per tenant", "Default quota.", "20"],
      ["Limits", "jit_max_seconds", "Longest temporary access (s)", "Access expires after this.", "14400"],
      ["Timing", "promo_soak_seconds", "Promotion soak (s)", "Wait before the next stage.", "300"],
      ["Timing", "env_ready_static_seconds", "Static environment deadline (s)", "Expected time to be ready.", "1800"],
      ["Timing", "env_ready_preview_seconds", "Preview environment deadline (s)", "Expected time to be ready.", "300"],
      ["Timing", "drift_interval_seconds", "Drift check (s)", "How often posture is compared.", "300"]
    ]
  },
  {
    id: "infrastructure-as-code", name: "Infrastructure as code", category: "Infrastructure", summary: "Plan, price, approve and apply cloud resources.",
    settings: [
      ["Cost", "change_threshold_usd", "Cost change needing approval (USD)", "Monthly increase that asks for a budget approver.", "500"],
      ["Cost", "default_budget_usd", "Default budget (USD)", "Per tenant per month.", "5000"],
      ["Cost", "warn_ratio", "Budget warning at", "Share of budget used.", "0.8"],
      ["Approval", "data_approver_minimum", "Approvers for data changes", "Minimum number of people.", "2"],
      ["Plan", "max_age_seconds", "Plan expires after (s)", "Old plans cannot be applied.", "14400"],
      ["Drift", "drift_interval_seconds", "Drift check (s)", "How often resources are compared.", "21600"]
    ]
  },
  {
    id: "kubernetes-workload-provisioning", name: "Workloads", category: "Compute & Scaling", summary: "Provision hardened Kubernetes workloads from a short request.",
    settings: [["Defaults", "replicas_min", "Minimum replicas", "Lowest copy count allowed.", ""]]
  },
  {
    id: "autoscaling", name: "Autoscaling", category: "Compute & Scaling", summary: "Stay inside the SLO at peak while staying inside budget.",
    settings: [["Scaling", "signal", "Scaling signal", "What triggers scaling.", ""], ["Scaling", "max_replicas", "Maximum replicas", "Upper limit.", ""]]
  },
  {
    id: "disaster-recovery", name: "Disaster recovery", category: "Resilience", summary: "Fail over, drill and restore, with evidence.",
    settings: [["Targets", "rto_minutes", "Recovery time target (min)", "How long an outage may last.", ""], ["Targets", "rpo_minutes", "Recovery point target (min)", "How much data may be lost.", ""], ["Drills", "drill_days", "Drill every (days)", "How often recovery is rehearsed.", ""]]
  },
  {
    id: "policy-as-code", name: "Policies", category: "Security", summary: "Rules written once, enforced everywhere.",
    settings: [["Enforcement", "mode", "Mode", "Warn only, or block.", ""], ["Evidence", "retention", "Evidence retention", "Set by your jurisdiction.", ""]]
  },
  {
    id: "image-security", name: "Image security", category: "Security", summary: "Only signed, scanned images run.",
    settings: [["Gate", "block_severity", "Block at severity", "Lowest severity that stops a deploy.", ""]]
  },
  {
    id: "role-based-access-control", name: "Access (RBAC)", category: "Security", summary: "Who can do what, decided on every request.",
    settings: [
      ["Time rules", "abac_allowed_start_hour_utc", "Access starts (UTC hour)", "Earliest hour.", "0"],
      ["Time rules", "abac_allowed_end_hour_utc", "Access ends (UTC hour)", "Latest hour.", "24"],
      ["Engine", "sidecar_pdp_timeout_ms", "Decision timeout (ms)", "Then the request is refused.", "250"],
      ["Quota", "dev_staging_max_quota", "Dev/staging quota", "Upper limit.", "100"]
    ]
  },
  {
    id: "identity-integration", name: "Identity", category: "Security", summary: "People, pipelines and workloads get short-lived identities.",
    settings: [
      ["Tokens", "user_token_ttl_seconds", "User token lifetime (s)", "", "900"],
      ["Tokens", "ci_token_ttl_seconds", "CI token lifetime (s)", "", "3600"],
      ["Sessions", "session_idle_seconds", "Idle timeout (s)", "", "1800"],
      ["Sessions", "session_max_seconds", "Maximum session (s)", "", "28800"],
      ["Sessions", "stepup_max_age_seconds", "Re-confirm after (s)", "For sensitive actions.", "300"],
      ["Sync", "recon_interval_seconds", "Directory sync (s)", "", "300"],
      ["Sync", "delegation_max_hops", "Delegation depth", "", "1"]
    ]
  },
  {
    id: "secrets-management", name: "Secrets", category: "Security", planned: true, summary: "Store, deliver and rotate secrets.",
    settings: [["Rotation", "rotation_days", "Rotate every (days)", "", ""]]
  },
  {
    id: "self-service-provisioning", name: "Self-service", category: "Developer Experience", summary: "Ask for a resource and get it exactly once.",
    settings: [["Approval", "approval_timeout", "Approval timeout", "How long a request waits.", ""]]
  },
  {
    id: "service-templates", name: "Service templates", category: "Developer Experience", summary: "Start a new service from an approved template.",
    settings: [["Upgrades", "upgrade_sla", "Upgrade deadline", "Time to merge an upgrade PR.", ""]]
  },
  {
    id: "service-catalog", name: "Service catalog", category: "Developer Experience", summary: "Every service, its owner and what it depends on.",
    settings: [["Ownership", "require_owner", "Owner required", "Reject services without an owner.", ""]]
  },
  {
    id: "developer-portal", name: "Developer portal", category: "Developer Experience", planned: true, summary: "One front door that holds no special privileges.",
    settings: [["Access", "step_up_actions", "Actions needing re-login", "", ""]]
  },
  {
    id: "cost-allocation", name: "Cost", category: "FinOps", summary: "Every cost has an owner, a budget and a trail.",
    settings: [["Model", "allocation_basis", "Allocation basis", "How shared cost is split.", ""], ["Budget", "budget_alert", "Budget alert at", "", ""]]
  },
  {
    id: "platform-regime", name: "Regulatory regime", category: "Governance", summary: "Data residency and key custody rules per tenant.",
    settings: [["Residency", "regions", "Allowed regions", "Set per tenant policy.", ""]]
  },
  {
    id: "platform-audit-trail", name: "Audit trail", category: "Governance", planned: true, summary: "A tamper-resistant record of every action.",
    settings: [["Retention", "retention", "Retention period", "", ""]]
  },
  {
    id: "health-checks", name: "Health checks", category: "Observability", summary: "Only healthy instances receive traffic.",
    settings: [["Probes", "interval", "Probe interval", "", ""], ["Probes", "failure_threshold", "Failures before unhealthy", "", ""]]
  },
  {
    id: "centralized-logs", name: "Logs", category: "Observability", planned: true, summary: "Collect, buffer and search all logs.",
    settings: [["Retention", "retention", "Keep logs for", "", ""]]
  },
  {
    id: "centralized-metrics", name: "Metrics", category: "Observability", planned: true, summary: "Scrape, compact and alert on metrics.",
    settings: [["Collection", "scrape_interval", "Scrape interval", "", ""]]
  },
  {
    id: "distributed-tracing", name: "Tracing", category: "Observability", planned: true, summary: "Follow one request across every service.",
    settings: [["Sampling", "sample_rate", "Sample rate", "", ""]]
  },
  {
    id: "slo-management", name: "SLOs", category: "SRE", planned: true, summary: "Measure reliability and spend the error budget wisely.",
    settings: [["Objective", "target", "SLO target", "", ""]]
  },
  {
    id: "incident-management", name: "Incidents", category: "SRE", planned: true, summary: "Detect, triage and fix incidents.",
    settings: [["Paging", "escalation", "Escalate after", "", ""]]
  }
];
