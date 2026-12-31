/**
 * Blueprint: models and request builders for health monitoring checks, entity health, diagnostics investigations, and root cause analysis.
 * Invariants: mutations use exact backend JSON keys; checks require numeric `If-Match` version on PATCH.
 */
import type { Recommendation } from "./monitoring-ops.model";
import type { OpsResource } from "./signals.model";

export const HEALTH_DIAGNOSTICS_ROUTES = {
  checks: "/api/v1/health-monitoring/checks",
  servers: "/api/v1/health-monitoring/servers",
  services: "/api/v1/health-monitoring/services",
  dependencies: "/api/v1/health-monitoring/dependencies",
  investigate: "/api/v1/diagnostics/investigate",
  investigations: "/api/v1/diagnostics/investigations",
  rootCauses: "/api/v1/diagnostics/root-causes",
  diagnosticDependencies: "/api/v1/diagnostics/dependencies"
} as const;

export const CHECK_TYPES = ["http", "tcp"] as const;

export interface HealthCheckSpec {
  readonly name: string;
  readonly type: string;
  readonly target: string;
  readonly module: string;
  readonly serviceName: string;
  readonly serverId: string;
  readonly periodSeconds: number;
  readonly timeoutSeconds: number;
  readonly failureThreshold: number;
  readonly successThreshold: number;
  readonly externalId?: string;
}

export interface HealthCheckPatch {
  readonly name?: string;
  readonly target?: string;
  readonly module?: string;
  readonly periodSeconds?: number;
  readonly timeoutSeconds?: number;
  readonly failureThreshold?: number;
  readonly successThreshold?: number;
}

export interface CheckStatus {
  readonly state: string;
  readonly consecutiveSuccesses: number;
  readonly consecutiveFailures: number;
  readonly lastCheckedAt: string | null;
}

export interface CheckResult {
  readonly id: string;
  readonly checkedAt: string;
  readonly success: boolean;
  readonly durationSeconds: number;
}

export interface HealthSignal {
  readonly source: string;
  readonly name: string;
  readonly state: string;
}

export interface HealthReport {
  readonly id: string;
  readonly state: string;
  readonly signals: readonly HealthSignal[];
}

export interface Feedback {
  readonly helpful: boolean;
  readonly comment: string;
  readonly actorId: string;
  readonly createdAt: string;
}

export interface FeedbackRequest {
  readonly helpful: boolean;
  readonly comment: string;
}

export interface InvestigationSpec {
  readonly serviceName: string;
  readonly serverId: string;
  readonly from: string;
  readonly to: string;
  readonly feedback?: readonly Feedback[];
}

export interface Evidence {
  readonly id: string;
  readonly kind: string;
  readonly available: boolean;
  readonly detail: string;
  readonly value: number;
  readonly baseline: number;
  readonly occurredAt: string;
}

export interface Finding {
  readonly code: string;
  readonly summary: string;
  readonly evidenceIds: readonly string[];
}

export interface InvestigationStatus {
  readonly state: string;
  readonly findings: readonly Finding[];
  readonly evidence: readonly Evidence[];
  readonly recommendations: readonly Recommendation[];
}

export interface RootCause {
  readonly investigationId: string;
  readonly serviceName: string;
  readonly findings: readonly Finding[];
}

export interface Impact {
  readonly service: string;
  readonly callers: readonly HealthReport[];
}

export type HealthCheckResource = OpsResource<HealthCheckSpec, CheckStatus>;
export type InvestigationResource = OpsResource<InvestigationSpec, InvestigationStatus>;

export const buildCheckPath = (id: string) => `${HEALTH_DIAGNOSTICS_ROUTES.checks}/${encodeURIComponent(id)}`;
export const buildCheckResultsPath = (id: string) => `${buildCheckPath(id)}/results`;
export const buildServerHealthPath = (id: string) => `${HEALTH_DIAGNOSTICS_ROUTES.servers}/${encodeURIComponent(id)}`;
export const buildServiceHealthPath = (id: string) => `${HEALTH_DIAGNOSTICS_ROUTES.services}/${encodeURIComponent(id)}`;
export const buildDependencyHealthPath = (id: string) => `${HEALTH_DIAGNOSTICS_ROUTES.dependencies}/${encodeURIComponent(id)}`;
export const buildInvestigationPath = (id: string) => `${HEALTH_DIAGNOSTICS_ROUTES.investigations}/${encodeURIComponent(id)}`;
export const buildEvidencePath = (id: string) => `${buildInvestigationPath(id)}/evidence`;
export const buildTimelinePath = (id: string) => `${buildInvestigationPath(id)}/timeline`;
export const buildAdvicePath = (id: string) => `${buildInvestigationPath(id)}/recommendations`;
export const buildFeedbackPath = (id: string) => `${buildInvestigationPath(id)}/feedback`;
export const buildRecheckPath = (id: string) => `${buildInvestigationPath(id)}/recheck`;
export const buildDependencyImpactPath = (id: string) => `${HEALTH_DIAGNOSTICS_ROUTES.diagnosticDependencies}/${encodeURIComponent(id)}/impact`;

export function validateHealthCheckSpec(spec: HealthCheckSpec): string | null {
  if (!spec.name.trim()) return "Check name is required.";
  if (!spec.type.trim()) return "Check type is required.";
  if (!spec.target.trim()) return "Target is required.";
  if (spec.periodSeconds <= 0 || spec.timeoutSeconds <= 0) return "Period and timeout must be positive.";
  if (spec.failureThreshold <= 0 || spec.successThreshold <= 0) return "Failure and success thresholds must be positive.";
  return null;
}

export function validateInvestigationSpec(spec: InvestigationSpec): string | null {
  if (!spec.serviceName.trim() && !spec.serverId.trim()) return "Provide a service name or server ID.";
  if (!spec.from.trim() || !spec.to.trim()) return "From and To RFC3339 timestamps are required.";
  if (Number.isNaN(Date.parse(spec.from)) || Number.isNaN(Date.parse(spec.to))) return "From and To must be valid RFC3339 timestamps.";
  if (Date.parse(spec.to) <= Date.parse(spec.from)) return "To must be after From.";
  return null;
}
