/**
 * Blueprint: reads the overview's incident summary and timeline, and posts an operator update.
 * Invariants: a refused field keeps its server message (FieldProblem).
 */
import { FieldProblem, fieldErrorsOf, parseProblemPayload } from "../../../shared/errors/problem";
import { newIdempotencyKey } from "../../../shared/utils.keys";
import { authHeaders } from "../../../shared/utils.live";
import { fetchAllPages } from "../../../shared/utils.pages";
import { problem } from "../../../shared/utils.plain";
import type { IncidentOverview, TimelineItem } from "../models/overview-incidents.model";

const BASE = "/api/v1/incidents";

async function read<T>(url: string, token: string): Promise<T> {
  const { response, body } = await fetchAllPages(url, { headers: authHeaders(token), cache: "no-store" });
  if (!response.ok) {
    const parsed = parseProblemPayload(response.status, body, problem(response.status));
    throw Object.assign(new Error(parsed.detail), { problem: parsed });
  }
  return (body?.data ?? body) as T;
}

export const getIncidentOverview = (base: string, token: string) => read<IncidentOverview>(`${base}${BASE}/overview`, token);

export const getTimeline = (base: string, token: string, incidentId: string) =>
  read<TimelineItem[]>(`${base}${BASE}/${encodeURIComponent(incidentId)}/timeline`, token);

export async function postUpdate(base: string, token: string, incidentId: string, message: string): Promise<void> {
  const response = await fetch(`${base}${BASE}/${encodeURIComponent(incidentId)}/timeline`, {
    method: "POST",
    headers: { ...authHeaders(token), "Content-Type": "application/json", "Idempotency-Key": newIdempotencyKey() },
    body: JSON.stringify({ message })
  });
  if (!response.ok) {
    const body = await response.json().catch(() => null);
    throw new FieldProblem(parseProblemPayload(response.status, body, problem(response.status)).detail, fieldErrorsOf(body));
  }
}
