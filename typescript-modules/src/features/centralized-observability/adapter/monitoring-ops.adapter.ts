/**
 * Blueprint: typed adapter for monitoring overview, integrations, alerts, metric queries, hosts, networks, cloud reads, coverage, and retention.
 * Invariants: mutations carry Idempotency-Key; cloud dimension params preserve repeated entries.
 */
import {
  buildAlertAcknowledgePath,
  buildAlertPath,
  buildAlertSilencePath,
  buildCloudPath,
  buildCloudQuery,
  buildHostMetricsPath,
  buildIntegrationHealthPath,
  buildMetricNameQueryBody,
  buildMetricWindowQuery,
  buildNetworkMetricsPath,
  buildPageQuery,
  buildServerCoveragePath,
  MONITORING_OPS_ROUTES,
  type AcknowledgeRequest,
  type CloudQueryParams,
  type CloudResult,
  type CoverageReport,
  type HostMetrics,
  type MetricNameQuery,
  type MetricWindowParams,
  type MonitoringAlert,
  type MonitoringDashboard,
  type MonitoringNetwork,
  type MonitoringOverview,
  type MonitoringTarget,
  type NetworkMetrics,
  type Recommendation,
  type RetentionRequest,
  type SilenceRequest,
  type SilenceResult,
  type SourceHealth,
  type SourceResponse,
  type SourceStatus
} from "../models/monitoring-ops.model";
import type { OpsResource, PageParams } from "../models/signals.model";
import { buildUrl, requestData, requestList } from "./http";

export const getMonitoringOverview = (base: string, token: string, fetcher?: typeof fetch) =>
  requestData<MonitoringOverview>(buildUrl(base, MONITORING_OPS_ROUTES.overview), token, { fetcher });

export const listIntegrations = (base: string, token: string, fetcher?: typeof fetch) =>
  requestList<SourceStatus>(buildUrl(base, MONITORING_OPS_ROUTES.integrations), token, fetcher);

export const getIntegrationHealth = (base: string, token: string, id: string, fetcher?: typeof fetch) =>
  requestData<SourceHealth>(buildUrl(base, buildIntegrationHealthPath(id)), token, { fetcher });

export const listAlerts = (base: string, token: string, params: PageParams = {}, fetcher?: typeof fetch) =>
  requestList<MonitoringAlert>(buildUrl(base, MONITORING_OPS_ROUTES.alerts, buildPageQuery(params)), token, fetcher);

export const getAlert = (base: string, token: string, id: string, fetcher?: typeof fetch) =>
  requestData<MonitoringAlert>(buildUrl(base, buildAlertPath(id)), token, { fetcher });

export const acknowledgeAlert = (base: string, token: string, id: string, req: AcknowledgeRequest, fetcher?: typeof fetch) =>
  requestData<MonitoringAlert>(buildUrl(base, buildAlertAcknowledgePath(id)), token, { method: "POST", body: req, fetcher });

export const silenceAlert = (base: string, token: string, id: string, req: SilenceRequest, fetcher?: typeof fetch) =>
  requestData<SilenceResult>(buildUrl(base, buildAlertSilencePath(id)), token, { method: "POST", body: req, fetcher });

export const queryMetric = (base: string, token: string, q: MetricNameQuery, fetcher?: typeof fetch) =>
  requestData<SourceResponse>(buildUrl(base, MONITORING_OPS_ROUTES.query), token, {
    method: "POST",
    body: buildMetricNameQueryBody(q),
    fetcher
  });

export const listMonitoringDashboards = (base: string, token: string, params: PageParams = {}, fetcher?: typeof fetch) =>
  requestList<MonitoringDashboard>(buildUrl(base, MONITORING_OPS_ROUTES.dashboards, buildPageQuery(params)), token, fetcher);

export const listTargets = (base: string, token: string, params: PageParams = {}, fetcher?: typeof fetch) =>
  requestList<MonitoringTarget>(buildUrl(base, MONITORING_OPS_ROUTES.targets, buildPageQuery(params)), token, fetcher);

export const listNetworks = (base: string, token: string, params: PageParams = {}, fetcher?: typeof fetch) =>
  requestList<MonitoringNetwork>(buildUrl(base, MONITORING_OPS_ROUTES.networks, buildPageQuery(params)), token, fetcher);

export const getHostMetrics = (base: string, token: string, id: string, params: MetricWindowParams = {}, fetcher?: typeof fetch) =>
  requestData<HostMetrics>(buildUrl(base, buildHostMetricsPath(id), buildMetricWindowQuery(params)), token, { fetcher });

export const getNetworkMetrics = (base: string, token: string, id: string, params: MetricWindowParams = {}, fetcher?: typeof fetch) =>
  requestData<NetworkMetrics>(buildUrl(base, buildNetworkMetricsPath(id), buildMetricWindowQuery(params)), token, { fetcher });

export const getCloudData = (base: string, token: string, connectionId: string, kind: string, params: CloudQueryParams = {}, fetcher?: typeof fetch) =>
  requestData<CloudResult>(buildUrl(base, buildCloudPath(connectionId, kind), buildCloudQuery(params)), token, { fetcher });

export const getDataRetention = (base: string, token: string, fetcher?: typeof fetch) =>
  requestData<SourceResponse>(buildUrl(base, MONITORING_OPS_ROUTES.dataRetention), token, { fetcher });

export const patchDataRetention = (base: string, token: string, req: RetentionRequest, fetcher?: typeof fetch) =>
  requestData<OpsResource<RetentionRequest>>(buildUrl(base, MONITORING_OPS_ROUTES.dataRetention), token, { method: "PATCH", body: req, fetcher });

export const getMonitoringCoverage = (base: string, token: string, fetcher?: typeof fetch) =>
  requestData<CoverageReport>(buildUrl(base, MONITORING_OPS_ROUTES.coverage), token, { fetcher });

export const getServerCoverage = (base: string, token: string, id: string, fetcher?: typeof fetch) =>
  requestData<CoverageReport>(buildUrl(base, buildServerCoveragePath(id)), token, { fetcher });

export const getMonitoringRecommendations = (base: string, token: string, fetcher?: typeof fetch) =>
  requestList<Recommendation>(buildUrl(base, MONITORING_OPS_ROUTES.recommendations), token, fetcher);
