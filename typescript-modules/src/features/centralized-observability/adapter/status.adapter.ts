/**
 * Blueprint: reads and writes of probe regions and status pages under /api/v1/observability.
 */
import { parseProblemPayload, httpError } from "../../../shared/errors/problem";
import { problem } from "../../../shared/utils.plain";
import type { ProbeRegion, RegionInput, RegionReport, ShareLink, StatusPage, StatusView } from "../models/status.model";
import { requestData, requestList, requestWithETag } from "./http";

const at = (base: string, path: string) => `${base}/api/v1/observability/${path}`;
const pagePath = (id: string) => `status-pages/${encodeURIComponent(id)}`;

export const getRegionReport = (base: string, token: string) => requestData<RegionReport>(at(base, "overview/regions"), token);
export const listRegions = (base: string, token: string) => requestList<ProbeRegion>(at(base, "probe-regions"), token);
export const createRegion = (base: string, token: string, body: RegionInput) => requestData<ProbeRegion>(at(base, "probe-regions"), token, { method: "POST", body });
export const deleteRegion = (base: string, token: string, region: ProbeRegion) =>
  requestWithETag<void>(at(base, `probe-regions/${encodeURIComponent(region.id)}`), token, { method: "DELETE", ifMatch: region.version });

export const listPages = (base: string, token: string) => requestList<StatusPage>(at(base, "status-pages"), token);
export const savePage = (base: string, token: string, page: Pick<StatusPage, "name" | "components">, current?: StatusPage) =>
  requestData<StatusPage>(at(base, current ? pagePath(current.id) : "status-pages"), token,
    current ? { method: "PUT", body: page, ifMatch: current.version } : { method: "POST", body: page });
export const deletePage = (base: string, token: string, page: StatusPage) =>
  requestWithETag<void>(at(base, pagePath(page.id)), token, { method: "DELETE", ifMatch: page.version });
export const getPageView = (base: string, token: string, id: string) => requestData<StatusView>(at(base, `${pagePath(id)}/view`), token);
export const listLinks = (base: string, token: string, pageId: string) => requestList<ShareLink>(at(base, `${pagePath(pageId)}/links`), token);
export const createLink = (base: string, token: string, pageId: string, body: { expiresAt: string; token: string }) =>
  requestData<ShareLink>(at(base, `${pagePath(pageId)}/links`), token, { method: "POST", body });
export const revokeLink = (base: string, token: string, pageId: string, linkId: string) =>
  requestData<void>(at(base, `${pagePath(pageId)}/links/${encodeURIComponent(linkId)}`), token, { method: "DELETE" });

/** The one read without sign in: the link token is its only credential. */
export async function getSharedStatus(base: string, shareToken: string): Promise<StatusView> {
  const response = await fetch(at(base, "shared-status"), { headers: { "X-Share-Token": shareToken }, cache: "no-store" });
  const body = await response.json().catch(() => null);
  if (!response.ok) throw httpError(response.status, body, parseProblemPayload(response.status, body, problem(response.status)).detail);
  return body.data as StatusView;
}
