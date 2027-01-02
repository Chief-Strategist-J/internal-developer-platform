/**
 * Blueprint: typed adapter for health monitoring checks, entity health, diagnostics investigations, and root cause impact.
 * Invariants: mutations carry Idempotency-Key; PATCH health check requires numeric If-Match version.
 */
import {
  buildAdvicePath,
  buildCheckPath,
  buildCheckResultsPath,
  buildDependencyHealthPath,
  buildDependencyImpactPath,
  buildEvidencePath,
  buildFeedbackPath,
  buildInvestigationPath,
  buildRecheckPath,
  buildServerHealthPath,
  buildServiceHealthPath,
  buildTimelinePath,
  HEALTH_DIAGNOSTICS_ROUTES,
  type CheckResult,
  type Evidence,
  type FeedbackRequest,
  type HealthCheckPatch,
  type HealthCheckResource,
  type HealthCheckSpec,
  type HealthReport,
  type Impact,
  type InvestigationResource,
  type InvestigationSpec,
  type RootCause
} from "../models/health-diagnostics.model";
import { buildPageQuery, type Recommendation } from "../models/monitoring-ops.model";
import type { PageParams } from "../models/signals.model";
import { buildUrl, requestData, requestList } from "./http";

export const listHealthChecks = (base: string, token: string, params: PageParams = {}, fetcher?: typeof fetch) =>
  requestList<HealthCheckResource>(buildUrl(base, HEALTH_DIAGNOSTICS_ROUTES.checks, buildPageQuery(params)), token, fetcher);

export const createHealthCheck = (base: string, token: string, spec: HealthCheckSpec, fetcher?: typeof fetch) =>
  requestData<HealthCheckResource>(buildUrl(base, HEALTH_DIAGNOSTICS_ROUTES.checks), token, { method: "POST", body: spec, fetcher });

export const getHealthCheck = (base: string, token: string, id: string, fetcher?: typeof fetch) =>
  requestData<HealthCheckResource>(buildUrl(base, buildCheckPath(id)), token, { fetcher });

export const patchHealthCheck = (base: string, token: string, id: string, version: number, patch: HealthCheckPatch, fetcher?: typeof fetch) =>
  requestData<HealthCheckResource>(buildUrl(base, buildCheckPath(id)), token, { method: "PATCH", body: patch, ifMatch: version, fetcher });

export const listHealthCheckResults = (base: string, token: string, id: string, params: PageParams = {}, fetcher?: typeof fetch) =>
  requestList<CheckResult>(buildUrl(base, buildCheckResultsPath(id), buildPageQuery(params)), token, fetcher);

export const getServerHealth = (base: string, token: string, id: string, fetcher?: typeof fetch) =>
  requestData<HealthReport>(buildUrl(base, buildServerHealthPath(id)), token, { fetcher });

export const getServiceHealth = (base: string, token: string, id: string, fetcher?: typeof fetch) =>
  requestData<HealthReport>(buildUrl(base, buildServiceHealthPath(id)), token, { fetcher });

export const getDependencyHealth = (base: string, token: string, id: string, fetcher?: typeof fetch) =>
  requestData<HealthReport>(buildUrl(base, buildDependencyHealthPath(id)), token, { fetcher });

export const startInvestigation = (base: string, token: string, spec: InvestigationSpec, fetcher?: typeof fetch) =>
  requestData<InvestigationResource>(buildUrl(base, HEALTH_DIAGNOSTICS_ROUTES.investigate), token, { method: "POST", body: spec, fetcher });

export const listInvestigations = (base: string, token: string, params: PageParams = {}, fetcher?: typeof fetch) =>
  requestList<InvestigationResource>(buildUrl(base, HEALTH_DIAGNOSTICS_ROUTES.investigations, buildPageQuery(params)), token, fetcher);

export const getInvestigation = (base: string, token: string, id: string, fetcher?: typeof fetch) =>
  requestData<InvestigationResource>(buildUrl(base, buildInvestigationPath(id)), token, { fetcher });

export const listInvestigationEvidence = (base: string, token: string, id: string, params: PageParams = {}, fetcher?: typeof fetch) =>
  requestList<Evidence>(buildUrl(base, buildEvidencePath(id), buildPageQuery(params)), token, fetcher);

export const listInvestigationTimeline = (base: string, token: string, id: string, params: PageParams = {}, fetcher?: typeof fetch) =>
  requestList<Evidence>(buildUrl(base, buildTimelinePath(id), buildPageQuery(params)), token, fetcher);

export const listInvestigationRecommendations = (base: string, token: string, id: string, params: PageParams = {}, fetcher?: typeof fetch) =>
  requestList<Recommendation>(buildUrl(base, buildAdvicePath(id), buildPageQuery(params)), token, fetcher);

export const submitInvestigationFeedback = (base: string, token: string, id: string, req: FeedbackRequest, fetcher?: typeof fetch) =>
  requestData<InvestigationResource>(buildUrl(base, buildFeedbackPath(id)), token, { method: "POST", body: req, fetcher });

export const recheckInvestigation = (base: string, token: string, id: string, fetcher?: typeof fetch) =>
  requestData<InvestigationResource>(buildUrl(base, buildRecheckPath(id)), token, { method: "POST", fetcher });

export const listRootCauses = (base: string, token: string, params: PageParams = {}, fetcher?: typeof fetch) =>
  requestList<RootCause>(buildUrl(base, HEALTH_DIAGNOSTICS_ROUTES.rootCauses, buildPageQuery(params)), token, fetcher);

export const getDependencyImpact = (base: string, token: string, id: string, fetcher?: typeof fetch) =>
  requestData<Impact>(buildUrl(base, buildDependencyImpactPath(id)), token, { fetcher });
