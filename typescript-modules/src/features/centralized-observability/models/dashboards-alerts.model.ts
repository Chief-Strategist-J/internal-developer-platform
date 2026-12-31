/**
 * Blueprint: models, validators, ETag helpers, and delete-plan request builders for Grafana dashboards and alert rules.
 * Invariants: alert rule creation requires all 9 Grafana fields; dashboard & alert rule deletion requires two-step delete-plan + `?planId=`.
 */
import type { OpsResource } from "./signals.model";

export const DASHBOARDS_ALERTS_ROUTES = {
  dashboards: "/api/v1/dashboards",
  dashboardsValidate: "/api/v1/dashboards:validate",
  alertRules: "/api/v1/alerts/rules",
  alertRulesValidate: "/api/v1/alerts/rules:validate"
} as const;

export const REQUIRED_ALERT_RULE_FIELDS = [
  "title",
  "ruleGroup",
  "folderUID",
  "condition",
  "data",
  "noDataState",
  "execErrState",
  "for",
  "orgID"
] as const;

export interface GrafanaDashboardRequest {
  readonly dashboard: Record<string, unknown>;
  readonly folderUid: string;
  readonly message: string;
}

export interface DuplicateRequest {
  readonly title: string;
}

export interface AlertRuleRequest {
  readonly rule: Record<string, unknown>;
}

export interface ValidationResult {
  readonly valid: boolean;
}

export interface DeletePlan {
  readonly target: string;
  readonly etag: string;
}

export type DeletePlanResource = OpsResource<DeletePlan, Record<string, unknown>>;

export interface ETagged<T> {
  readonly data: T;
  readonly etag: string | null;
}

export const buildDashboardPath = (id: string) => `${DASHBOARDS_ALERTS_ROUTES.dashboards}/${encodeURIComponent(id)}`;
export const buildDashboardDeletePlanPath = (id: string) => `${buildDashboardPath(id)}/delete-plan`;
export const buildDashboardDuplicatePath = (id: string) => `${buildDashboardPath(id)}/duplicate`;
export const buildDashboardDeletePath = (id: string, planId: string) =>
  `${buildDashboardPath(id)}?planId=${encodeURIComponent(planId)}`;

export const buildAlertRulePath = (id: string) => `${DASHBOARDS_ALERTS_ROUTES.alertRules}/${encodeURIComponent(id)}`;
export const buildAlertRuleDeletePlanPath = (id: string) => `${buildAlertRulePath(id)}/delete-plan`;
export const buildAlertRuleDeletePath = (id: string, planId: string) =>
  `${buildAlertRulePath(id)}?planId=${encodeURIComponent(planId)}`;

export function quoteETag(value: string | number): string {
  const raw = String(value).trim();
  if (!raw) return "";
  if (raw.startsWith('"') && raw.endsWith('"')) return raw;
  return `"${raw}"`;
}

export function extractDashboardETag(payload: unknown): string | null {
  if (!payload || typeof payload !== "object") return null;
  const root = payload as { body?: unknown; meta?: { version?: unknown } };
  const candidate = (root.body && typeof root.body === "object" ? root.body : root) as { meta?: { version?: unknown } };
  const version = candidate?.meta?.version;
  if (typeof version === "number" || typeof version === "string") return quoteETag(version);
  return null;
}

export function validateDashboardRequest(req: GrafanaDashboardRequest): string | null {
  const title = req.dashboard["title"];
  if (typeof title !== "string" || !title.trim()) return "dashboard.title is required.";
  return null;
}

export function missingAlertRuleFields(rule: Readonly<Record<string, unknown>>): string[] {
  return REQUIRED_ALERT_RULE_FIELDS.filter((field) => !(field in rule));
}

export function validateAlertRuleRequest(req: AlertRuleRequest): string | null {
  const missing = missingAlertRuleFields(req.rule);
  if (missing.length > 0) return `Rule is missing required fields: ${missing.join(", ")}.`;
  return null;
}

export function parseJsonObject(text: string): { ok: true; value: Record<string, unknown> } | { ok: false; error: string } {
  try {
    const parsed = JSON.parse(text) as unknown;
    if (!parsed || typeof parsed !== "object" || Array.isArray(parsed)) {
      return { ok: false, error: "Input must be a JSON object." };
    }
    return { ok: true, value: parsed as Record<string, unknown> };
  } catch (e) {
    return { ok: false, error: e instanceof Error ? e.message : "Invalid JSON." };
  }
}
