import { SettingSpec } from "../../../shared/types/flow.types";

const s = (group: string, key: string, label: string, help: string, fallback: string, limit?: string, kind: SettingSpec["kind"] = "number"): SettingSpec =>
  ({ group, key, label, help, fallback, kind, ...(limit ? { limit } : {}) });

const DETECT = "When to roll back";
const SLO = "Error budget (SLO)";
const APPROVE = "Who approves";
const SAFETY = "Safety limits";
const CLEANUP = "After the rollback";

// Fallbacks and limits mirror config/default.yaml (rollback.*, rollback.settings_bounds).
export const ROLLBACK_SETTINGS: readonly SettingSpec[] = [
  s(DETECT, "err_delta", "Error rate increase", "Abort when the new version's error ratio exceeds the old one by this much.", "0.01", "at most 0.05"),
  s(DETECT, "lat_ratio", "Latency ratio", "Abort when new p99 latency is this many times the old one.", "1.5", "at most 3"),
  s(DETECT, "min_sample", "Minimum samples", "Requests needed before a verdict is trusted.", "100", "at least 30"),
  s(DETECT, "saturation_max", "Saturation ceiling", "CPU or memory ratio that aborts the canary when sustained.", "0.8", "at most 0.95"),
  s(DETECT, "probe_success_threshold", "Probe success rate", "Share of synthetic probes that must pass.", "0.95", "at least 0.8"),
  s(DETECT, "soak_seconds", "Soak time (s)", "How long a canary is watched before it counts as safe.", "1800", "at least 300"),
  s(DETECT, "inconclusive_max_seconds", "Max inconclusive time (s)", "How long to wait on unclear signals. No platform default yet.", ""),
  s(SLO, "slo_target", "SLO target", "Success ratio the service promises.", "0.999", "at least 0.99"),
  s(SLO, "slo_short_window_seconds", "Short window (s)", "Window used to catch fast burns.", "3600"),
  s(SLO, "slo_long_window_seconds", "Long window (s)", "Window used to catch slow burns.", "21600"),
  s(SLO, "slo_fast_burn", "Fast burn rate", "Burn multiple that aborts quickly.", "14.4"),
  s(SLO, "slo_slow_burn", "Slow burn rate", "Burn multiple that aborts over the long window.", "6"),
  s(SLO, "slo_segments", "Segments", "Check the budget per segment. Comma separated.", "region, tenant_class", undefined, "list"),
  s(APPROVE, "first_deploy_approver_role", "First deploy approver role", "A first deploy has no old version, so a person with this role approves.", "platform-oncall", undefined, "text"),
  s(APPROVE, "first_deploy_approval_timeout_seconds", "Approval timeout (s)", "How long the approval request stays open.", "1800"),
  s(SAFETY, "max_per_window", "Max rollbacks per window", "The breaker opens after this many and a person must reset it.", "3", "at most 10"),
  s(SAFETY, "breaker_window_seconds", "Breaker window (s)", "Period over which rollbacks are counted.", "86400"),
  s(SAFETY, "correlation_window_seconds", "Correlation window (s)", "Failures this close together may share one cause.", "600"),
  s(SAFETY, "correlation_min_services", "Correlated services", "This many failing services is treated as a platform incident.", "3", "at least 2"),
  s(CLEANUP, "drain_seconds", "Drain time (s)", "Time for in-flight requests to finish on the bad version.", "30", "at least 10"),
  s(CLEANUP, "abort_scale_down_delay_seconds", "Scale-down delay (s)", "Wait before removing bad pods. Not less than drain time.", "30"),
  s(CLEANUP, "quarantine_seconds", "Quarantine time (s)", "How long a bad pod is kept for debugging.", "86400"),
  s(CLEANUP, "git_sync_seconds", "Git sync deadline (s)", "The revert must be merged and synced within this time.", "900")
];
