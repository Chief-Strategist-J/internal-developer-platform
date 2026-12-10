import { DataSource } from "../../../shared/ui/live-data";
import { FlowEdge, FlowNode, FlowStep, Tone } from "../../../shared/types/flow.types";

export const ROLLBACK_NODES: readonly FlowNode[] = [
  { id: "users", icon: "users", label: "users", x: 0, y: 160, tone: "gray" },
  { id: "router", icon: "router", label: "traffic router", x: 220, y: 160, tone: "grape" },
  { id: "stable", icon: "pods", label: "v1 stable", x: 470, y: 20, tone: "olive" },
  { id: "canary", icon: "pods", label: "v2 canary", x: 470, y: 220, tone: "blue" },
  { id: "monitor", icon: "monitor", label: "monitor", x: 220, y: 380, tone: "orange" },
  { id: "git", icon: "git", label: "git + Argo CD", x: 720, y: 60, tone: "gray" },
  { id: "forensics", icon: "store", label: "forensics", x: 720, y: 330, tone: "gray" },
  { id: "pager", icon: "pager", label: "on-call", x: 0, y: 380, tone: "gray" }
];

const e = (from: string, to: string, tone: Tone, label?: string): FlowEdge => ({ from, to, tone, ...(label ? { label } : {}) });
const m = (errors: string, latency: string, share: string, tone?: Tone) => [
  { label: "Error rate", value: errors, ...(tone ? { tone } : {}) },
  { label: "Latency p99", value: latency, ...(tone ? { tone } : {}) },
  { label: "Traffic to v2", value: share }
];
const split = [e("users", "router", "orange"), e("router", "stable", "olive", "90%"), e("router", "canary", "blue", "10%")];
const allStable = [e("users", "router", "orange"), e("router", "stable", "olive", "100%")];

export const ROLLBACK_STEPS: readonly FlowStep[] = [
  {
    name: "Preflight", details: ["The API checks your role and the Idempotency-Key header.", "The service reads Postgres: is this service frozen, or is its breaker open?", "Rules check for a breaking database migration, removed config keys, missing canary analysis and an unhealthy old version.", "Answer: 200 allowed, or 422 blocked with the reasons."], title: "Is this release safe to undo?",
    body: "Before v2 gets any traffic the platform checks that it can be rolled back: no destructive database migration, no removed config keys, every canary step has analysis, and v1 is healthy.",
    keyIdea: "A release that cannot be undone is stopped before it starts.",
    settings: ["first_deploy_approver_role", "first_deploy_approval_timeout_seconds"],
    api: "POST /preflight:evaluate",
    metrics: m("0.1%", "120 ms", "0%"), tones: { stable: "olive" }, tags: { stable: "healthy", canary: "waiting" }, edges: allStable
  },
  {
    name: "Canary", details: ["Argo Rollouts sends a small share of traffic to the new version.", "Metrics for old and new are read from Prometheus.", "No verdict is given until enough requests have been seen (minimum samples)."], title: "v2 gets a little traffic",
    body: "A small share of real users reach v2 while everyone else stays on v1. The monitor compares the two side by side.",
    keyIdea: "Only a few users are exposed while the new version proves itself.",
    settings: ["soak_seconds", "min_sample"],
    metrics: m("0.1%", "122 ms", "10%"), tones: { canary: "blue" }, tags: { canary: "being watched" },
    edges: [...split, e("canary", "monitor", "orange", "signals")]
  },
  {
    name: "Detect", details: ["The caller sends both versions' error rate and latency.", "The service asks whether shared dependencies are failing too.", "If they are, it says pause: the release is probably not the cause.", "Otherwise it compares new against old and says abort when a limit is crossed.", "Missing or errored signals fail closed, never pass."], title: "v2 starts failing",
    body: "v2 returns far more errors than v1 and is much slower. Once enough requests have been seen, the difference crosses your limits.",
    keyIdea: "The verdict compares new against old, so a bad day for both does not blame the release.",
    settings: ["err_delta", "lat_ratio", "min_sample", "saturation_max", "probe_success_threshold"],
    api: "POST /signals:evaluate",
    metrics: m("6.4%", "480 ms", "10%", "red"), tones: { canary: "red", monitor: "red" }, tags: { canary: "errors rising", monitor: "limit crossed" },
    edges: [...split.slice(0, 2), e("router", "canary", "red", "10%"), e("canary", "monitor", "red", "bad signals")]
  },
  {
    name: "Abort", details: ["The request is validated. After full release it is allowed only if old code can read the new data.", "One database transaction saves the rollback (status ABORTING), freezes the bad commit, counts it on the breaker and writes an outbox event.", "The API answers 202 at once; the rest runs in the background.", "New version traffic weight is set to zero.", "It waits the drain time and checks the new version gets no more requests.", "It confirms the old version has enough capacity."], title: "All traffic goes back to v1",
    body: "The rollout is aborted. The router stops sending anyone to v2. The bad commit is frozen so it cannot be deployed again.",
    keyIdea: "Restore users first, investigate second.",
    settings: ["drain_seconds", "abort_scale_down_delay_seconds"],
    api: "POST /rollbacks",
    metrics: m("1.2%", "170 ms", "0%", "orange"), tones: { router: "orange", canary: "gray" }, tags: { router: "switching", canary: "draining" },
    edges: allStable
  },
  {
    name: "Evidence", details: ["Logs, traces and a CPU profile are saved to your tenant's object storage.", "One bad pod is cut off from the network, removed from routing and labelled quarantined.", "Listed feature flags are switched off.", "These steps are best effort: a failure is logged and the rollback continues.", "A reaper deletes the pod when its quarantine time expires."], title: "Keep the evidence",
    body: "A bad pod is set aside instead of deleted, and logs, metrics and traces are saved so the cause can be found later.",
    keyIdea: "You can only debug what you did not throw away.",
    settings: ["quarantine_seconds"],
    metrics: m("0.2%", "125 ms", "0%"), tones: { forensics: "grape", canary: "orange" }, tags: { canary: "quarantined", forensics: "saving bundle" },
    edges: [...allStable, e("canary", "forensics", "grape", "logs + traces")]
  },
  {
    name: "Notify", details: ["A page goes to PagerDuty or a webhook, only if a routing key is configured.", "If enough services fail within the correlation window, one platform incident is recorded."], title: "Tell the on-call person",
    body: "The on-call engineer is paged with the rule that fired. If several services fail together it is raised once, as a platform incident.",
    keyIdea: "One clear page beats twenty noisy ones.",
    settings: ["correlation_window_seconds", "correlation_min_services"],
    metrics: m("0.1%", "121 ms", "0%"), tones: { pager: "red" }, tags: { pager: "paged" },
    edges: [...allStable, e("monitor", "pager", "red", "alert")]
  },
  {
    name: "Revert", details: ["The bad version is scaled down and the status becomes ABORTED.", "A signed revert pull request is opened on GitHub or GitLab (status REVERT_PR_OPENED).", "You report the merged commit with reconcile-git.", "If it matches what Argo CD synced and the rollout is healthy, status becomes ROLLED_BACK.", "If this takes longer than the Git sync deadline, someone is paged."], title: "Make Git match reality",
    body: "A revert pull request is opened. When it is merged and Argo CD has synced the same commit with a healthy rollout, the rollback is marked complete.",
    keyIdea: "If Git still says v2, the next sync would bring the bug back.",
    settings: ["git_sync_seconds"],
    api: "POST /rollbacks/{id}:reconcile-git",
    metrics: m("0.1%", "119 ms", "0%"), tones: { git: "grape" }, tags: { git: "revert PR open" },
    edges: [...allStable, e("stable", "git", "grape", "sync")]
  },
  {
    name: "Guard", details: ["The bad commit stays on the service's freeze record, so preflight blocks it.", "More rollbacks than allowed inside the window opens the breaker.", "While open, new deployments of that service are refused.", "A person resets it with their name and the root cause."], title: "Stop the loop",
    body: "If the same service keeps rolling back, the breaker opens and blocks further deploys until a person records the root cause and resets it.",
    keyIdea: "Automation should not retry a broken release forever.",
    settings: ["max_per_window", "breaker_window_seconds"],
    api: "POST /freezes/{service}/breaker:reset",
    metrics: m("0.1%", "118 ms", "0%"), tones: { router: "olive", stable: "olive" }, tags: { router: "guarded", stable: "serving everyone", canary: "frozen" },
    edges: allStable
  }
];

const ROLLBACKS = "/api/v1/automated-rollback/rollbacks";
const from = (label: string, columns: string[]): DataSource[] => [{ label, path: ROLLBACKS, columns }];

// What each box can show, taken from real rollback records. No API records end-user traffic.
export const ROLLBACK_NODE_DATA: Readonly<Record<string, readonly DataSource[]>> = {
  users: [],
  router: from("Traffic switched back", ["serviceName", "status", "mode", "createdAt"]),
  stable: from("Versions restored", ["serviceName", "targetSha", "stableAt"]),
  canary: from("Versions removed", ["serviceName", "abortedSha", "reason", "quarantinedPod"]),
  monitor: [{ label: "Thresholds in force", path: "/api/v1/automated-rollback/settings", columns: ["setting", "value", "source"] }],
  git: from("Revert pull requests", ["serviceName", "revertPrUrl", "argocdSyncedSha", "gitSyncedAt"]),
  forensics: from("Saved evidence", ["serviceName", "forensicBundleRef", "quarantinedPod"]),
  pager: from("Pages sent", ["serviceName", "pageOutcome", "correlationId", "createdAt"])
};
