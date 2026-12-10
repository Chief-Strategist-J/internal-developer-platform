import { FlowNode, FlowStep, NodeIcon, SettingSpec } from "../shared/types/flow.types";
import { FEATURE_DETAILS } from "./details";

// [icon, label]
type N = [NodeIcon, string];
// [name, title, body, index of the box in focus, setting keys, is a failure]
type S = [string, string, string, number, string[]?, boolean?];
// [group, key, label, help, platform value from config/default.yaml ("" = not decided)]
type C = [string, string, string, string, string];

export interface FeatureDef {
  id: string;
  name: string;
  category: string;
  summary: string;
  planned?: boolean;
  nodes: N[];
  steps: S[];
  settings: C[];
}

const POS: ReadonlyArray<[number, number]> = [[0, 60], [190, 240], [380, 60], [570, 240], [760, 60]];

export function buildFlow(def: FeatureDef): { nodes: FlowNode[]; steps: FlowStep[]; specs: SettingSpec[] } {
  const nodes = def.nodes.map(([icon, label], i): FlowNode => ({ id: `n${i}`, icon, label, x: POS[i]![0], y: POS[i]![1], tone: "gray" }));
  const steps = def.steps.map(([name, title, body, focus, keys, bad], i): FlowStep => ({
    name, title, body,
    details: FEATURE_DETAILS[def.id]?.[i] ?? [],
    settings: keys ?? [],
    tones: { [`n${focus}`]: bad ? "red" : "grape" },
    tags: { [`n${focus}`]: name.toLowerCase() },
    edges: nodes.slice(1).map((_, i) => ({ from: `n${i}`, to: `n${i + 1}`, tone: i + 1 === focus ? (bad ? "red" : "grape") : i + 1 < focus ? "olive" : "gray" }))
  }));
  const specs = def.settings.map(([group, key, label, help, fallback]): SettingSpec => ({ group, key, label, help, fallback, kind: /^[0-9.]+$/.test(fallback) || /(_seconds|_usd|_days|_minutes|_ratio|replicas)/.test(key) ? "number" : "text" }));
  return { nodes, steps, specs };
}

export const FEATURES: readonly FeatureDef[] = [
  {
    id: "deployment-orchestrator", name: "Deployments", category: "Delivery", summary: "One command turns a container image into a running service.",
    nodes: [["person", "developer"], ["router", "deploy API"], ["shield", "checks"], ["git", "git desired state"], ["pods", "cluster"]],
    steps: [
      ["Request", "Ask for a deployment", "You send the image digest, service name, environment and strategy.", 0, ["strategy"]],
      ["Identify", "Who is asking?", "Tenant and user are taken from your verified login, never from the request body.", 1],
      ["Check", "Is it allowed?", "Image signature, policy and quota are checked before anything changes.", 2, ["replicas"]],
      ["Commit", "Record it in Git", "The desired state is written to Git so there is one auditable source of truth.", 3],
      ["Run", "The cluster catches up", "The new version rolls out and its status is reported back.", 4]
    ],
    settings: [["Defaults", "strategy", "Rollout strategy", "Used when a request does not pick one.", ""], ["Defaults", "replicas", "Replicas", "Copies of the service to run.", ""]]
  },
  {
    id: "deployment-strategies", name: "Deployment strategies", category: "Delivery", summary: "Release gradually: canary or blue-green, with automatic analysis.",
    nodes: [["doc", "rollout plan"], ["pods", "new version"], ["router", "traffic shift"], ["monitor", "analysis"], ["check", "promote"]],
    steps: [
      ["Plan", "Choose how to release", "A plan sets the traffic steps and what must be true to move on.", 0],
      ["Start", "Start the new version", "It runs next to the old one with no user traffic yet.", 1],
      ["Shift", "Move a slice of traffic", "Traffic moves in steps, never all at once.", 2, ["canary_steps"]],
      ["Analyse", "Watch each step", "Error rate and latency are compared against thresholds owned by a named person.", 3, ["error_threshold"]],
      ["Promote", "Finish or abort", "Healthy releases are promoted; unhealthy ones go back.", 4]
    ],
    settings: [["Rollout", "canary_steps", "Canary steps", "Traffic percentages for each step.", ""], ["Rollout", "error_threshold", "Error threshold", "Error rate that stops a rollout.", ""]]
  },
  {
    id: "gitops-reconciliation", name: "GitOps", category: "Delivery", summary: "Git says what should run; Argo CD makes the cluster match.",
    nodes: [["person", "pull request"], ["git", "git repo"], ["router", "Argo CD"], ["pods", "cluster"], ["monitor", "drift watch"]],
    steps: [
      ["Propose", "Change by pull request", "Nobody edits the cluster by hand.", 0],
      ["Merge", "Git becomes the truth", "Once reviewed and merged, the commit is the desired state.", 1],
      ["Sync", "Argo CD applies it", "Argo CD is the only writer to the cluster.", 2, ["auto_sync"]],
      ["Run", "Cluster matches Git", "Health is checked after the sync.", 3],
      ["Drift", "Someone changed the cluster", "Differences from Git are detected and reported or reverted.", 4, ["drift_interval"], true]
    ],
    settings: [["Sync", "auto_sync", "Automatic sync", "Apply merged changes without a click.", ""], ["Sync", "drift_interval", "Drift check interval", "How often the cluster is compared with Git.", ""]]
  },
  {
    id: "environment-management", name: "Environments", category: "Environments", summary: "Create, promote and clean up environments safely.",
    nodes: [["person", "team"], ["router", "request"], ["cloud", "cloud project"], ["key", "temporary access"], ["check", "promotion"]],
    steps: [
      ["Ask", "Ask for an environment", "A team asks for a static or preview environment.", 0, ["tenant_default_quota"]],
      ["Validate", "Check the quota", "The request is checked against the tenant's limit.", 1, ["tenant_default_quota"]],
      ["Provision", "Build it", "Project, network and policies are created.", 2, ["env_ready_static_seconds", "env_ready_preview_seconds"]],
      ["Access", "Grant access for a while", "Elevated access is time-limited and expires by itself.", 3, ["jit_max_seconds"]],
      ["Promote", "Move a release forward", "A release soaks before it can go to the next environment.", 4, ["promo_soak_seconds"]]
    ],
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
    nodes: [["person", "request"], ["doc", "plan"], ["chart", "cost check"], ["shield", "approval"], ["cloud", "apply"]],
    steps: [
      ["Request", "Pick from the catalog", "Databases, buckets, queues, clusters, networks and caches in fixed sizes.", 0],
      ["Plan", "Preview the change", "OpenTofu produces a plan; policy rules are checked against it.", 1, ["max_age_seconds"]],
      ["Price", "What will it cost?", "The monthly cost is compared with the budget.", 2, ["change_threshold_usd", "default_budget_usd", "warn_ratio"]],
      ["Approve", "The right person agrees", "Risky or expensive changes need the matching role.", 3, ["data_approver_minimum"]],
      ["Apply", "Create and watch for drift", "Resources are created, then checked regularly against the plan.", 4, ["drift_interval_seconds"]]
    ],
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
    nodes: [["person", "developer"], ["doc", "workload spec"], ["shield", "baseline floor"], ["git", "manifests"], ["pods", "namespace"]],
    steps: [
      ["Describe", "Say what you need", "Image, size and exposure; not YAML.", 0],
      ["Render", "Build the spec", "The platform fills in the safe defaults.", 1, ["replicas_min"]],
      ["Harden", "Apply the baseline", "CIS and GKE hardening rules are a floor you cannot go below.", 2],
      ["Publish", "Commit manifests", "Manifests go to Git for Argo CD to apply.", 3],
      ["Run", "Workload is live", "Quotas and network policy apply from the first second.", 4]
    ],
    settings: [["Defaults", "replicas_min", "Minimum replicas", "Lowest copy count allowed.", ""]]
  },
  {
    id: "autoscaling", name: "Autoscaling", category: "Compute & Scaling", summary: "Stay inside the SLO at peak while staying inside budget.",
    nodes: [["users", "demand"], ["monitor", "signals"], ["chart", "plan"], ["pods", "pods"], ["server", "nodes"]],
    steps: [
      ["Demand", "Load rises", "More requests or a growing queue.", 0, [], true],
      ["Measure", "Pick the right signal", "CPU, requests or queue depth, depending on the service.", 1, ["signal"]],
      ["Decide", "How many copies?", "The plan respects minimum, maximum, budget and database connections.", 2, ["max_replicas"]],
      ["Scale", "Add pods", "One controller owns the replica count, so two never fight.", 3, ["max_replicas"]],
      ["Capacity", "Add machines if needed", "Nodes are added when pods have nowhere to run.", 4]
    ],
    settings: [["Scaling", "signal", "Scaling signal", "What triggers scaling.", ""], ["Scaling", "max_replicas", "Maximum replicas", "Upper limit.", ""]]
  },
  {
    id: "disaster-recovery", name: "Disaster recovery", category: "Resilience", summary: "Fail over, drill and restore, with evidence.",
    nodes: [["server", "primary region"], ["monitor", "detect"], ["person", "declare"], ["cloud", "standby region"], ["doc", "evidence"]],
    steps: [
      ["Fail", "The primary breaks", "A region or a global dependency stops working.", 0, [], true],
      ["Detect", "Confirm it is real", "Independent signals avoid failing over on a false alarm.", 1],
      ["Declare", "A person declares", "Failover is a deliberate decision, with break-glass access if needed.", 2, ["rto_minutes"]],
      ["Failover", "Move to standby", "Data is checked against the recovery point target.", 3, ["rpo_minutes"]],
      ["Prove", "Record what happened", "Drills and real incidents produce evidence for audit.", 4, ["drill_days"]]
    ],
    settings: [["Targets", "rto_minutes", "Recovery time target (min)", "How long an outage may last.", ""], ["Targets", "rpo_minutes", "Recovery point target (min)", "How much data may be lost.", ""], ["Drills", "drill_days", "Drill every (days)", "How often recovery is rehearsed.", ""]]
  },
  {
    id: "policy-as-code", name: "Policies", category: "Security", summary: "Rules written once, enforced everywhere.",
    nodes: [["doc", "policy"], ["git", "review"], ["check", "CI check"], ["shield", "admission"], ["chart", "violations"]],
    steps: [
      ["Write", "Write the rule", "Policy lives in code with tests.", 0],
      ["Review", "Review like code", "Changes are reviewed and versioned.", 1],
      ["Shift left", "Fail early", "Pull requests are checked before merge.", 2, ["mode"]],
      ["Enforce", "Block at the cluster", "Admission control rejects what slips through.", 3, ["mode"], true],
      ["Report", "See violations", "Violations are recorded per tenant with an owner.", 4, ["retention"]]
    ],
    settings: [["Enforcement", "mode", "Mode", "Warn only, or block.", ""], ["Evidence", "retention", "Evidence retention", "Set by your jurisdiction.", ""]]
  },
  {
    id: "image-security", name: "Image security", category: "Security", summary: "Only signed, scanned images run.",
    nodes: [["box", "build"], ["monitor", "scan"], ["key", "sign"], ["shield", "verify"], ["pods", "run"]],
    steps: [
      ["Build", "Build the image", "Referenced by digest, never a moving tag.", 0],
      ["Scan", "Look for vulnerabilities", "Findings are recorded against the digest.", 1, ["block_severity"]],
      ["Sign", "Sign what passed", "Cosign / Sigstore attests the image.", 2],
      ["Verify", "Check at admission", "Every container slot must match a verified digest.", 3, [], true],
      ["Run", "Admitted", "Only verified images start.", 4]
    ],
    settings: [["Gate", "block_severity", "Block at severity", "Lowest severity that stops a deploy.", ""]]
  },
  {
    id: "role-based-access-control", name: "Access (RBAC)", category: "Security", summary: "Who can do what, decided on every request.",
    nodes: [["person", "you"], ["key", "token"], ["router", "API"], ["shield", "policy engine"], ["check", "allow / deny"]],
    steps: [
      ["Sign in", "Get a token", "Short-lived token naming you and your tenant.", 0],
      ["Present", "Send it with the request", "No token, no access.", 1],
      ["Normalise", "Collect the facts", "Subject, resource, action and context.", 2, ["abac_allowed_start_hour_utc", "abac_allowed_end_hour_utc"]],
      ["Evaluate", "Apply roles and attributes", "RBAC roles plus attribute rules, with a hard timeout.", 3, ["sidecar_pdp_timeout_ms"]],
      ["Answer", "Allow or deny", "Deny is the default and every decision is recorded.", 4]
    ],
    settings: [
      ["Time rules", "abac_allowed_start_hour_utc", "Access starts (UTC hour)", "Earliest hour.", "0"],
      ["Time rules", "abac_allowed_end_hour_utc", "Access ends (UTC hour)", "Latest hour.", "24"],
      ["Engine", "sidecar_pdp_timeout_ms", "Decision timeout (ms)", "Then the request is refused.", "250"],
      ["Quota", "dev_staging_max_quota", "Dev/staging quota", "Upper limit.", "100"]
    ]
  },
  {
    id: "identity-integration", name: "Identity", category: "Security", summary: "People, pipelines and workloads get short-lived identities.",
    nodes: [["users", "directory"], ["key", "sign in"], ["shield", "session"], ["box", "CI pipeline"], ["cloud", "workload identity"]],
    steps: [
      ["Source", "One source of people", "Users and groups come from your identity provider.", 0, ["recon_interval_seconds"]],
      ["Login", "Short-lived user token", "Sensitive actions ask you to sign in again.", 1, ["user_token_ttl_seconds", "stepup_max_age_seconds"]],
      ["Session", "Sessions expire", "Idle and maximum lifetimes are enforced.", 2, ["session_idle_seconds", "session_max_seconds"]],
      ["Pipelines", "CI without stored keys", "Pipelines exchange a signed claim for a token.", 3, ["ci_token_ttl_seconds"]],
      ["Workloads", "Services get their own identity", "No long-lived secrets in the cluster.", 4, ["delegation_max_hops"]]
    ],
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
    nodes: [["person", "owner"], ["key", "encrypt"], ["store", "vault"], ["pods", "inject"], ["monitor", "rotate"]],
    steps: [["Create", "Create a secret", "The owner adds it once.", 0], ["Encrypt", "Encrypt at rest", "Keys are managed separately.", 1], ["Store", "Keep it in the vault", "Never in Git.", 2], ["Deliver", "Inject into the workload", "Only the right service can read it.", 3], ["Rotate", "Replace it regularly", "Old versions are revoked.", 4]],
    settings: [["Rotation", "rotation_days", "Rotate every (days)", "", ""]]
  },
  {
    id: "self-service-provisioning", name: "Self-service", category: "Developer Experience", summary: "Ask for a resource and get it exactly once.",
    nodes: [["person", "intent"], ["doc", "reservation"], ["shield", "approval"], ["router", "workflow"], ["cloud", "resource"]],
    steps: [["Ask", "State your intent", "What you need, not how to build it.", 0], ["Reserve", "Reserve the name", "Prevents two copies of the same resource.", 1], ["Approve", "Approve if required", "Based on risk and cost.", 2, ["approval_timeout"]], ["Execute", "Run the steps", "Steps are safe to retry.", 3], ["Deliver", "Resource is ready", "Its real ID is recorded.", 4]],
    settings: [["Approval", "approval_timeout", "Approval timeout", "How long a request waits.", ""]]
  },
  {
    id: "service-templates", name: "Service templates", category: "Developer Experience", summary: "Start a new service from an approved template.",
    nodes: [["doc", "template"], ["check", "review"], ["person", "scaffold"], ["git", "new repo PR"], ["monitor", "upgrades"]],
    steps: [["Publish", "Publish a signed template", "Platform and security review it first.", 0], ["Approve", "Gate on the golden path", "Secret scan and sandbox build must pass.", 1], ["Scaffold", "Fill in the form", "Inputs are validated against an allow list.", 2], ["Open PR", "Get a pull request", "The scaffolder never provisions anything itself.", 3], ["Upgrade", "Stay current", "New template versions open upgrade PRs.", 4, ["upgrade_sla"]]],
    settings: [["Upgrades", "upgrade_sla", "Upgrade deadline", "Time to merge an upgrade PR.", ""]]
  },
  {
    id: "service-catalog", name: "Service catalog", category: "Developer Experience", summary: "Every service, its owner and what it depends on.",
    nodes: [["git", "metadata"], ["router", "ingest"], ["store", "catalog"], ["pods", "dependencies"], ["person", "discover"]],
    steps: [["Declare", "Describe the service", "Name, owner and lifecycle.", 0], ["Ingest", "Collect it", "Metadata is validated on the way in.", 1], ["Store", "One list of everything", "Scoped to your tenant.", 2], ["Link", "Map dependencies", "See what breaks if a service fails.", 3], ["Find", "Search it", "Find the owner in seconds.", 4]],
    settings: [["Ownership", "require_owner", "Owner required", "Reject services without an owner.", ""]]
  },
  {
    id: "developer-portal", name: "Developer portal", category: "Developer Experience", planned: true, summary: "One front door that holds no special privileges.",
    nodes: [["person", "developer"], ["key", "login"], ["monitor", "portal"], ["router", "owning API"], ["shield", "authorise"]],
    steps: [["Open", "Visit the portal", "A UI over the platform APIs.", 0], ["Login", "Sign in", "Per-service tokens, not one token for everything.", 1], ["Act", "Click an action", "The portal has no cluster credentials of its own.", 2], ["Call", "Call the owning API", "Each action maps to one API operation.", 3], ["Check", "The API decides", "Authorization happens where the data lives.", 4]],
    settings: [["Access", "step_up_actions", "Actions needing re-login", "", ""]]
  },
  {
    id: "cost-allocation", name: "Cost", category: "FinOps", summary: "Every cost has an owner, a budget and a trail.",
    nodes: [["cloud", "cloud bill"], ["router", "collect"], ["chart", "allocate"], ["users", "tenants"], ["shield", "budget"]],
    steps: [["Bill", "Spend happens", "Usage is billed by the cloud.", 0], ["Collect", "Bring in the data", "Billing and usage data are imported.", 1], ["Allocate", "Split it fairly", "Shared costs are divided by an agreed basis.", 2, ["allocation_basis"]], ["Show", "Each tenant sees theirs", "No unowned spend hidden away.", 3], ["Act", "Compare with budget", "Over-budget raises an approval.", 4, ["budget_alert"]]],
    settings: [["Model", "allocation_basis", "Allocation basis", "How shared cost is split.", ""], ["Budget", "budget_alert", "Budget alert at", "", ""]]
  },
  {
    id: "platform-regime", name: "Regulatory regime", category: "Governance", summary: "Data residency and key custody rules per tenant.",
    nodes: [["doc", "regulation"], ["shield", "regime policy"], ["person", "request"], ["router", "check"], ["cloud", "allowed region"]],
    steps: [["Rule", "Start from the law", "Residency and key custody requirements.", 0], ["Register", "Register the policy", "Stored per tenant.", 1], ["Request", "Someone deploys", "A workload asks for a location.", 2], ["Enforce", "Check against the regime", "Violations are refused.", 3, ["regions"], true], ["Place", "Run where allowed", "Data stays in jurisdiction.", 4]],
    settings: [["Residency", "regions", "Allowed regions", "Set per tenant policy.", ""]]
  },
  {
    id: "platform-audit-trail", name: "Audit trail", category: "Governance", planned: true, summary: "A tamper-resistant record of every action.",
    nodes: [["person", "action"], ["router", "emit"], ["check", "verify"], ["store", "immutable store"], ["doc", "auditor"]],
    steps: [["Act", "Something happens", "Any change by a person or system.", 0], ["Emit", "Record it", "In a standard format.", 1], ["Verify", "Check integrity", "Events are chained.", 2], ["Keep", "Store immutably", "No edits, no deletes.", 3, ["retention"]], ["Review", "Answer audit questions", "Who did what, when.", 4]],
    settings: [["Retention", "retention", "Retention period", "", ""]]
  },
  {
    id: "health-checks", name: "Health checks", category: "Observability", summary: "Only healthy instances receive traffic.",
    nodes: [["doc", "probe config"], ["monitor", "probe"], ["pods", "instances"], ["router", "traffic gate"], ["users", "users"]],
    steps: [["Configure", "Define the probes", "Startup, liveness and readiness.", 0, ["interval"]], ["Probe", "Ask each instance", "On a fixed interval.", 1, ["interval"]], ["Judge", "Healthy or not", "Repeated failures count.", 2, ["failure_threshold"], true], ["Gate", "Remove the sick", "Traffic skips unhealthy instances.", 3], ["Serve", "Users stay unaffected", "Instances rejoin when healthy.", 4]],
    settings: [["Probes", "interval", "Probe interval", "", ""], ["Probes", "failure_threshold", "Failures before unhealthy", "", ""]]
  },
  {
    id: "centralized-logs", name: "Logs", category: "Observability", planned: true, summary: "Collect, buffer and search all logs.",
    nodes: [["pods", "services"], ["box", "node agent"], ["router", "buffer"], ["store", "index"], ["person", "search"]],
    steps: [["Write", "Services log", "Structured lines.", 0], ["Capture", "Agent collects", "On every node.", 1], ["Buffer", "Absorb bursts", "Nothing lost when indexing is slow.", 2], ["Index", "Make it searchable", "With retention limits.", 3, ["retention"]], ["Search", "Find the line", "Filtered to your tenant.", 4]],
    settings: [["Retention", "retention", "Keep logs for", "", ""]]
  },
  {
    id: "centralized-metrics", name: "Metrics", category: "Observability", planned: true, summary: "Scrape, compact and alert on metrics.",
    nodes: [["pods", "targets"], ["router", "scrape"], ["store", "time series"], ["monitor", "rules"], ["pager", "alert"]],
    steps: [["Expose", "Services publish metrics", "Discovered automatically.", 0], ["Scrape", "Collect them", "On an interval.", 1, ["scrape_interval"]], ["Store", "Keep and compact", "Older data is downsampled.", 2], ["Evaluate", "Run alert rules", "Continuously.", 3], ["Alert", "Notify", "Only when someone should act.", 4]],
    settings: [["Collection", "scrape_interval", "Scrape interval", "", ""]]
  },
  {
    id: "distributed-tracing", name: "Tracing", category: "Observability", planned: true, summary: "Follow one request across every service.",
    nodes: [["users", "request"], ["router", "gateway"], ["pods", "services"], ["box", "collector"], ["chart", "trace view"]],
    steps: [["Start", "A request arrives", "It gets a trace ID.", 0], ["Propagate", "Pass the ID along", "On every hop.", 1], ["Record", "Each service adds a span", "With timing and errors.", 2], ["Sample", "Keep the useful ones", "Always keep failures.", 3, ["sample_rate"]], ["View", "See where time went", "One timeline.", 4]],
    settings: [["Sampling", "sample_rate", "Sample rate", "", ""]]
  },
  {
    id: "slo-management", name: "SLOs", category: "SRE", planned: true, summary: "Measure reliability and spend the error budget wisely.",
    nodes: [["doc", "objective"], ["monitor", "measure"], ["chart", "error budget"], ["pager", "burn alert"], ["shield", "release gate"]],
    steps: [["Define", "Set the promise", "For example, a success ratio.", 0, ["target"]], ["Measure", "Track the indicator", "Over a rolling window.", 1], ["Budget", "Count what is left", "Failure you can still afford.", 2], ["Burn", "Alert on fast burn", "Before the budget is gone.", 3, [], true], ["Gate", "Slow releases down", "When the budget is spent.", 4]],
    settings: [["Objective", "target", "SLO target", "", ""]]
  },
  {
    id: "incident-management", name: "Incidents", category: "SRE", planned: true, summary: "Detect, triage and fix incidents.",
    nodes: [["monitor", "alerts"], ["router", "correlate"], ["pager", "on-call"], ["check", "mitigate"], ["doc", "review"]],
    steps: [["Alert", "Signals fire", "From metrics and probes.", 0, [], true], ["Group", "One incident, not fifty", "Related alerts are combined.", 1], ["Page", "Wake the right person", "With context.", 2, ["escalation"]], ["Fix", "Stop the damage", "Roll back or fail over.", 3], ["Learn", "Write it up", "So it does not repeat.", 4]],
    settings: [["Paging", "escalation", "Escalate after", "", ""]]
  }
];
