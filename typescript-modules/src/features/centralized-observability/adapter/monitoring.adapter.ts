/**
 * Blueprint: the only place the portal calls /api/v1/monitoring.
 * Invariants: a saved token is sent once and never read back; mutations carry an Idempotency-Key, and a change to a saved connection carries its version as If-Match.
 */
import { parseProblemPayload, type ProblemDetails } from "../../../shared/errors/problem";
import { newIdempotencyKey } from "../../../shared/utils.keys";
import { authHeaders } from "../../../shared/utils.live";
import { fetchAllPages } from "../../../shared/utils.pages";
import { problem } from "../../../shared/utils.plain";
import { buildRequest, isNotConfigured, resultOf, type Connection, type Operation } from "../models/monitoring.model";

const ROOT = "/api/v1/monitoring";

export class MonitoringError extends Error {
  constructor(readonly problem: ProblemDetails, readonly notConfigured: boolean) {
    super(problem.detail);
  }
}

export const problemOf = (e: unknown): ProblemDetails => (e instanceof MonitoringError ? e.problem : { title: "Request failed", detail: e instanceof Error ? e.message : String(e) });

async function call(url: string, token: string, method = "GET", body?: string, version?: number): Promise<unknown> {
  const headers: Record<string, string> = {
    ...authHeaders(token),
    ...(body ? { "Content-Type": "application/json" } : {}),
    ...(method === "GET" ? {} : { "Idempotency-Key": newIdempotencyKey() }),
    ...(version === undefined ? {} : { "If-Match": `"${version}"` })
  };
  const { response, body: answer } = await fetchAllPages(url, { method, headers, ...(body ? { body } : {}) });
  if (!response.ok) throw new MonitoringError(parseProblemPayload(response.status, answer, problem(response.status)), isNotConfigured(answer));
  return answer?.data ?? answer;
}

const listOf = <T>(data: unknown): T[] => (Array.isArray(data) ? (data as T[]) : []);
const connectionUrl = (base: string, source: string) => `${base}${ROOT}/connections/${encodeURIComponent(source)}`;

export const listConnections = async (base: string, token: string) => listOf<Connection>(await call(`${base}${ROOT}/connections`, token));

export const saveConnection = (base: string, token: string, source: string, baseUrl: string, secret: string, version?: number) =>
  call(connectionUrl(base, source), token, "PUT", JSON.stringify({ baseUrl, ...(secret ? { token: secret } : {}) }), version);

export const deleteConnection = (base: string, token: string, source: string, version: number) =>
  call(connectionUrl(base, source), token, "DELETE", undefined, version);

export const getCatalog = async (base: string, token: string) => listOf<Operation>(await call(`${base}${ROOT}/catalog`, token));

export async function runOperation(base: string, token: string, op: Operation, values: Readonly<Record<string, string>>): Promise<unknown> {
  const { path, method, body } = buildRequest(op, values);
  return resultOf(await call(`${base}${path}`, token, method, body));
}
