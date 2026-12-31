/**
 * Blueprint: typed adapter for Grafana dashboards and alert rules with validation, ETag/`If-Match`, and two-step delete-plan flows.
 * Invariants: PATCH sends exact ETag/version via If-Match; DELETE requires a freshly planned `?planId=`.
 */
import {
  buildAlertRuleDeletePath,
  buildAlertRuleDeletePlanPath,
  buildAlertRulePath,
  buildDashboardDeletePath,
  buildDashboardDeletePlanPath,
  buildDashboardDuplicatePath,
  buildDashboardPath,
  DASHBOARDS_ALERTS_ROUTES,
  extractDashboardETag,
  type AlertRuleRequest,
  type DeletePlanResource,
  type DuplicateRequest,
  type ETagged,
  type GrafanaDashboardRequest,
  type ValidationResult
} from "../models/dashboards-alerts.model";
import { buildPageQuery, type SourceResponse } from "../models/monitoring-ops.model";
import type { PageParams } from "../models/signals.model";
import { buildUrl, requestData, requestList, requestWithETag } from "./http";

export const createDashboard = (base: string, token: string, req: GrafanaDashboardRequest, fetcher?: typeof fetch) =>
  requestData<unknown>(buildUrl(base, DASHBOARDS_ALERTS_ROUTES.dashboards), token, { method: "POST", body: req, fetcher });

export const validateDashboard = (base: string, token: string, req: GrafanaDashboardRequest, fetcher?: typeof fetch) =>
  requestData<ValidationResult>(buildUrl(base, DASHBOARDS_ALERTS_ROUTES.dashboardsValidate), token, { method: "POST", body: req, fetcher });

export async function getDashboard(base: string, token: string, id: string, fetcher?: typeof fetch): Promise<ETagged<SourceResponse>> {
  const { data, etag } = await requestWithETag<SourceResponse>(buildUrl(base, buildDashboardPath(id)), token, { fetcher });
  return { data, etag: etag ?? extractDashboardETag(data) };
}

export const patchDashboard = (base: string, token: string, id: string, ifMatch: string, req: GrafanaDashboardRequest, fetcher?: typeof fetch) =>
  requestData<unknown>(buildUrl(base, buildDashboardPath(id)), token, { method: "PATCH", body: req, ifMatch, fetcher });

export const planDashboardDelete = (base: string, token: string, id: string, fetcher?: typeof fetch) =>
  requestData<DeletePlanResource>(buildUrl(base, buildDashboardDeletePlanPath(id)), token, { method: "POST", fetcher });

export const deleteDashboard = (base: string, token: string, id: string, planId: string, fetcher?: typeof fetch) =>
  requestData<void>(buildUrl(base, buildDashboardDeletePath(id, planId)), token, { method: "DELETE", fetcher });

export const duplicateDashboard = (base: string, token: string, id: string, req: DuplicateRequest, fetcher?: typeof fetch) =>
  requestData<unknown>(buildUrl(base, buildDashboardDuplicatePath(id)), token, { method: "POST", body: req, fetcher });

export const listAlertRules = (base: string, token: string, params: PageParams = {}, fetcher?: typeof fetch) =>
  requestList<Record<string, unknown>>(buildUrl(base, DASHBOARDS_ALERTS_ROUTES.alertRules, buildPageQuery(params)), token, fetcher);

export const createAlertRule = (base: string, token: string, req: AlertRuleRequest, fetcher?: typeof fetch) =>
  requestData<unknown>(buildUrl(base, DASHBOARDS_ALERTS_ROUTES.alertRules), token, { method: "POST", body: req, fetcher });

export const validateAlertRule = (base: string, token: string, req: AlertRuleRequest, fetcher?: typeof fetch) =>
  requestData<ValidationResult>(buildUrl(base, DASHBOARDS_ALERTS_ROUTES.alertRulesValidate), token, { method: "POST", body: req, fetcher });

export const getAlertRule = (base: string, token: string, id: string, fetcher?: typeof fetch): Promise<ETagged<Record<string, unknown>>> =>
  requestWithETag<Record<string, unknown>>(buildUrl(base, buildAlertRulePath(id)), token, { fetcher });

export const patchAlertRule = (base: string, token: string, id: string, ifMatch: string, req: AlertRuleRequest, fetcher?: typeof fetch) =>
  requestData<unknown>(buildUrl(base, buildAlertRulePath(id)), token, { method: "PATCH", body: req, ifMatch, fetcher });

export const planAlertRuleDelete = (base: string, token: string, id: string, fetcher?: typeof fetch) =>
  requestData<DeletePlanResource>(buildUrl(base, buildAlertRuleDeletePlanPath(id)), token, { method: "POST", fetcher });

export const deleteAlertRule = (base: string, token: string, id: string, planId: string, fetcher?: typeof fetch) =>
  requestData<void>(buildUrl(base, buildAlertRuleDeletePath(id, planId)), token, { method: "DELETE", fetcher });
