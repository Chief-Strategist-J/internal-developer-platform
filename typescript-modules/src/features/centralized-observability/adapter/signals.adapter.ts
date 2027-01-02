/**
 * Blueprint: typed adapter for observability reads (log fields, tail, metrics catalog/labels/rules/targets/coverage, traces, network) and log source CRUD.
 * Invariants: mutations carry Idempotency-Key; PATCH/DELETE log source require numeric If-Match version.
 */
import {
  buildLogFieldsQuery,
  buildLogSourcePatchBody,
  buildLogSourcePath,
  buildLogTailQuery,
  buildMetricTargetPath,
  buildTraceSearchQuery,
  buildWindowQuery,
  SIGNALS_ROUTES,
  type CoverageReport,
  type LogFieldsParams,
  type LogLineEvent,
  type LogSourcePatch,
  type LogSourceSpec,
  type MonitoringTarget,
  type OpsResource,
  type PageParams,
  type TimeWindowParams,
  type TraceSearchParams
} from "../models/signals.model";
import { buildUrl, requestData, requestList, streamLogTail } from "./http";

export const getLogFields = (base: string, token: string, params: LogFieldsParams, fetcher?: typeof fetch) =>
  requestList<unknown>(buildUrl(base, SIGNALS_ROUTES.logFields, buildLogFieldsQuery(params)), token, fetcher);

export const tailLogs = (
  base: string,
  token: string,
  query: string,
  handlers: Readonly<{ onLine: (event: LogLineEvent) => void; onError?: (detail: string) => void }>,
  signal?: AbortSignal,
  fetcher?: typeof fetch
) => streamLogTail(buildUrl(base, SIGNALS_ROUTES.logTail, buildLogTailQuery(query)), token, handlers, signal, fetcher);

export const listLogSources = (base: string, token: string, params: PageParams = {}, fetcher?: typeof fetch) =>
  requestList<OpsResource<LogSourceSpec>>(buildUrl(base, SIGNALS_ROUTES.logSources, buildWindowQuery(params)), token, fetcher);

export const createLogSource = (base: string, token: string, spec: LogSourceSpec, fetcher?: typeof fetch) =>
  requestData<OpsResource<LogSourceSpec>>(buildUrl(base, SIGNALS_ROUTES.logSources), token, { method: "POST", body: spec, fetcher });

export const getLogSource = (base: string, token: string, id: string, fetcher?: typeof fetch) =>
  requestData<OpsResource<LogSourceSpec>>(buildUrl(base, buildLogSourcePath(id)), token, { fetcher });

export const patchLogSource = (base: string, token: string, id: string, version: number, patch: LogSourcePatch, fetcher?: typeof fetch) =>
  requestData<OpsResource<LogSourceSpec>>(buildUrl(base, buildLogSourcePath(id)), token, {
    method: "PATCH",
    body: buildLogSourcePatchBody(patch),
    ifMatch: version,
    fetcher
  });

export const deleteLogSource = (base: string, token: string, id: string, version: number, fetcher?: typeof fetch) =>
  requestData<void>(buildUrl(base, buildLogSourcePath(id)), token, { method: "DELETE", ifMatch: version, fetcher });

export const getMetricsCatalog = (base: string, token: string, params: TimeWindowParams & PageParams = {}, fetcher?: typeof fetch) =>
  requestList<string>(buildUrl(base, SIGNALS_ROUTES.metricsCatalog, buildWindowQuery(params)), token, fetcher);

export const getMetricAvailableLabels = (base: string, token: string, params: TimeWindowParams & PageParams = {}, fetcher?: typeof fetch) =>
  requestList<string>(buildUrl(base, SIGNALS_ROUTES.metricsLabels, buildWindowQuery(params)), token, fetcher);

export const getRecordingRules = (base: string, token: string, params: PageParams = {}, fetcher?: typeof fetch) =>
  requestList<unknown>(buildUrl(base, SIGNALS_ROUTES.recordingRules, buildWindowQuery(params)), token, fetcher);

export const getMetricTarget = (base: string, token: string, targetId: string, fetcher?: typeof fetch) =>
  requestData<MonitoringTarget>(buildUrl(base, buildMetricTargetPath(targetId)), token, { fetcher });

export const getMetricCoverage = (base: string, token: string, fetcher?: typeof fetch) =>
  requestData<CoverageReport>(buildUrl(base, SIGNALS_ROUTES.metricsCoverage), token, { fetcher });

export const searchTraces = (base: string, token: string, params: TraceSearchParams = {}, fetcher?: typeof fetch) =>
  requestList<unknown>(buildUrl(base, SIGNALS_ROUTES.traces, buildTraceSearchQuery(params)), token, fetcher);

export const getTraceServices = (base: string, token: string, params: TimeWindowParams & PageParams = {}, fetcher?: typeof fetch) =>
  requestList<string>(buildUrl(base, SIGNALS_ROUTES.traceServices, buildWindowQuery(params)), token, fetcher);

export const getNetworkLatency = (base: string, token: string, params: PageParams = {}, fetcher?: typeof fetch) =>
  requestList<unknown>(buildUrl(base, SIGNALS_ROUTES.networkLatency, buildWindowQuery(params)), token, fetcher);

export const getNetworkProbes = (base: string, token: string, params: PageParams = {}, fetcher?: typeof fetch) =>
  requestList<unknown>(buildUrl(base, SIGNALS_ROUTES.networkProbes, buildWindowQuery(params)), token, fetcher);

export const getNetworkDns = (base: string, token: string, params: PageParams = {}, fetcher?: typeof fetch) =>
  requestList<unknown>(buildUrl(base, SIGNALS_ROUTES.networkDns, buildWindowQuery(params)), token, fetcher);

export const getNetworkErrors = (base: string, token: string, params: PageParams = {}, fetcher?: typeof fetch) =>
  requestList<unknown>(buildUrl(base, SIGNALS_ROUTES.networkErrors, buildWindowQuery(params)), token, fetcher);
