/**
 * Blueprint: models and request builders for monitoring overview, alerts, metrics, cloud reads, coverage, and retention.
 * Invariants: repeatable `dimension` is supported on cloud queries; all other query params match declared backend allow-lists.
 */
import type { Capability, CoverageReport, MonitoringTarget, PageParams } from "./signals.model";

export const MONITORING_OPS_ROUTES = {
  overview: "/api/v1/monitoring/overview",
  integrations: "/api/v1/monitoring/integrations",
  alerts: "/api/v1/monitoring/alerts",
  query: "/api/v1/monitoring/query",
  dashboards: "/api/v1/monitoring/dashboards",
  targets: "/api/v1/monitoring/targets",
  networks: "/api/v1/monitoring/networks",
  hosts: "/api/v1/monitoring/hosts",
  cloud: "/api/v1/monitoring/cloud",
  dataRetention: "/api/v1/monitoring/data-retention",
  coverage: "/api/v1/monitoring/coverage",
  recommendations: "/api/v1/monitoring/recommendations"
} as const;

export const CLOUD_KINDS = [
  "metrics",
  "logs",
  "alarms",
  "instances",
  "target-health",
  "databases",
  "networks",
  "dashboards"
] as const;

export type CloudKind = (typeof CLOUD_KINDS)[number];

export interface SourceStatus {
  readonly source: string;
  readonly configured: boolean;
}

export interface SourceHealth {
  readonly source: string;
  readonly configured: boolean;
  readonly status: string;
}

export interface MonitoringOverview {
  readonly integrations: readonly SourceStatus[];
  readonly activeAlerts: number | null;
  readonly targetsUp: number | null;
  readonly targetsDown: number | null;
}

export interface AlertAcknowledgement {
  readonly acknowledgedBy: string;
  readonly comment: string;
  readonly acknowledgedAt: string;
}

export interface MonitoringAlert {
  readonly id: string;
  readonly name: string;
  readonly severity: string;
  readonly state: string;
  readonly startsAt: string;
  readonly labels: Readonly<Record<string, string>>;
  readonly annotations: Readonly<Record<string, string>>;
  readonly acknowledgement?: AlertAcknowledgement;
}

export interface AcknowledgeRequest {
  readonly comment: string;
}

export interface SilenceRequest {
  readonly endsAt: string;
  readonly comment: string;
}

export interface SilenceResult {
  readonly silenceId: string;
}

export interface MonitoringDashboard {
  readonly uid: string;
  readonly title: string;
  readonly url: string;
  readonly folderTitle: string;
  readonly tags: readonly string[];
}

export interface MonitoringNetwork {
  readonly id: string;
  readonly instances: readonly string[];
}

export interface MetricWindow {
  readonly from: string;
  readonly to: string;
  readonly stepSeconds: number;
}

export interface MetricPoint {
  readonly timestamp: string;
  readonly value: number;
}

export interface MetricSeries {
  readonly name: string;
  readonly unit: string;
  readonly points: readonly MetricPoint[];
}

export interface HostMetrics {
  readonly hostId: string;
  readonly window: MetricWindow;
  readonly series: readonly MetricSeries[];
}

export interface NetworkMetrics {
  readonly networkId: string;
  readonly window: MetricWindow;
  readonly series: readonly MetricSeries[];
}

export interface MetricNameQuery {
  readonly metric: string;
  readonly from?: string | null;
  readonly to?: string | null;
  readonly stepSeconds?: number;
}

export interface MetricWindowParams {
  readonly from?: string;
  readonly to?: string;
  readonly stepSeconds?: number;
}

export interface CloudQueryParams extends MetricWindowParams {
  readonly region?: string;
  readonly namespace?: string;
  readonly metric?: string;
  readonly dimensions?: readonly string[];
  readonly filter?: string;
  readonly logGroup?: string;
  readonly targetGroupArn?: string;
  readonly pageToken?: string;
}

export interface CloudResult {
  readonly provider: string;
  readonly kind: string;
  readonly items: unknown;
  readonly nextPageToken?: string;
}

export interface SourceResponse {
  readonly contentType: string;
  readonly body: unknown;
}

export interface RetentionRequest {
  readonly store: string;
  readonly componentId: string;
  readonly retentionTime: string;
  readonly planId?: string;
}

export interface Recommendation {
  readonly code: string;
  readonly action: string;
}

export type { Capability, CoverageReport, MonitoringTarget };

export function buildIntegrationHealthPath(id: string): string {
  return `${MONITORING_OPS_ROUTES.integrations}/${encodeURIComponent(id)}/health`;
}

export function buildAlertPath(id: string): string {
  return `${MONITORING_OPS_ROUTES.alerts}/${encodeURIComponent(id)}`;
}

export function buildAlertAcknowledgePath(id: string): string {
  return `${buildAlertPath(id)}/acknowledge`;
}

export function buildAlertSilencePath(id: string): string {
  return `${buildAlertPath(id)}/silence`;
}

export function buildHostMetricsPath(id: string): string {
  return `${MONITORING_OPS_ROUTES.hosts}/${encodeURIComponent(id)}/metrics`;
}

export function buildNetworkMetricsPath(id: string): string {
  return `${MONITORING_OPS_ROUTES.networks}/${encodeURIComponent(id)}/metrics`;
}

export function buildServerCoveragePath(id: string): string {
  return `${MONITORING_OPS_ROUTES.coverage}/${encodeURIComponent(id)}`;
}

export function buildCloudPath(connectionId: string, kind: string): string {
  return `${MONITORING_OPS_ROUTES.cloud}/${encodeURIComponent(connectionId)}/${encodeURIComponent(kind)}`;
}

export function buildPageQuery(p: PageParams = {}): URLSearchParams {
  const params = new URLSearchParams();
  if (p.limit !== undefined && p.limit > 0) params.set("limit", String(p.limit));
  if (p.cursor?.trim()) params.set("cursor", p.cursor.trim());
  return params;
}

export function buildMetricWindowQuery(p: MetricWindowParams = {}): URLSearchParams {
  const params = new URLSearchParams();
  if (p.from?.trim()) params.set("from", p.from.trim());
  if (p.to?.trim()) params.set("to", p.to.trim());
  if (p.stepSeconds !== undefined && p.stepSeconds > 0) params.set("stepSeconds", String(p.stepSeconds));
  return params;
}

export function buildCloudQuery(p: CloudQueryParams = {}): URLSearchParams {
  const params = buildMetricWindowQuery(p);
  const scalars: ReadonlyArray<readonly [string, string | undefined]> = [
    ["region", p.region],
    ["namespace", p.namespace],
    ["metric", p.metric],
    ["filter", p.filter],
    ["logGroup", p.logGroup],
    ["targetGroupArn", p.targetGroupArn],
    ["pageToken", p.pageToken]
  ];
  for (const [key, value] of scalars) {
    if (value?.trim()) params.set(key, value.trim());
  }
  for (const dim of p.dimensions ?? []) {
    if (dim.trim()) params.append("dimension", dim.trim());
  }
  return params;
}

export function buildMetricNameQueryBody(q: MetricNameQuery): MetricNameQuery {
  return {
    metric: q.metric.trim(),
    from: q.from?.trim() ? q.from.trim() : null,
    to: q.to?.trim() ? q.to.trim() : null,
    stepSeconds: q.stepSeconds && q.stepSeconds > 0 ? q.stepSeconds : 0
  };
}

export function validateSilenceRequest(req: SilenceRequest): string | null {
  if (!req.endsAt.trim()) return "End timestamp (RFC3339) is required.";
  if (Number.isNaN(Date.parse(req.endsAt))) return "End timestamp must be valid RFC3339.";
  return null;
}

export function validateRetentionRequest(req: RetentionRequest): string | null {
  if (!req.store.trim() || !req.componentId.trim() || !req.retentionTime.trim()) {
    return "Store, component ID, and retention time are required.";
  }
  return null;
}
