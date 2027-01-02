/**
 * Blueprint: reads and writes of the reliability overview under /api/v1/observability.
 */
import { FieldProblem, fieldErrorsOf, parseProblemPayload } from "../../../shared/errors/problem";
import { problem } from "../../../shared/utils.plain";
import type { HotHostSummary, LatencySummary, OverviewSettings, SavedView, ServiceStatusSummary, UptimeSummary, ViewInput } from "../models/overview.model";
import { buildRequestHeaders, requestData, requestList, requestWithETag } from "./http";

const at = (base: string, path: string) => `${base}/api/v1/observability/${path}`;

export const getServiceStatus = (base: string, token: string) => requestData<ServiceStatusSummary>(at(base, "overview/service-status"), token);
export const listViews = (base: string, token: string) => requestList<SavedView>(at(base, "views"), token);

async function send(url: string, token: string, method: "POST" | "PUT", payload: unknown): Promise<void> {
  const response = await fetch(url, { method, headers: buildRequestHeaders(token, { method, body: payload }), body: JSON.stringify(payload) });
  if (!response.ok) {
    const body = await response.json().catch(() => null);
    throw new FieldProblem(parseProblemPayload(response.status, body, problem(response.status)).detail, fieldErrorsOf(body));
  }
}

export const getLatency = (base: string, token: string, range: string, serviceName: string) =>
  requestData<LatencySummary>(at(base, `overview/latency?${new URLSearchParams({ range, ...(serviceName ? { serviceName } : {}) })}`), token);
export const getHotHosts = (base: string, token: string) => requestData<HotHostSummary>(at(base, "overview/hot-hosts"), token);
export const getUptime = (base: string, token: string) => requestData<UptimeSummary>(at(base, "overview/uptime"), token);
export const getSettings = (base: string, token: string) => requestData<OverviewSettings>(at(base, "overview/settings"), token);
export const saveSettings = (base: string, token: string, settings: OverviewSettings) => send(at(base, "overview/settings"), token, "PUT", settings);
export const createView = (base: string, token: string, view: ViewInput) => send(at(base, "views"), token, "POST", view);
export const deleteView = (base: string, token: string, view: SavedView) =>
  requestWithETag<void>(at(base, `views/${encodeURIComponent(view.id)}`), token, { method: "DELETE", ifMatch: view.version });
