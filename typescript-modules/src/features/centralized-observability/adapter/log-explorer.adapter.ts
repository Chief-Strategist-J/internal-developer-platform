import { httpError } from "../../../shared/errors/problem";
import { LOG_LIMIT, type LogLine, type Run } from "../models/log-explorer.model";

async function read<T>(url: string, token: string): Promise<T[]> {
  const response = await fetch(url, { headers: { "Authorization": `Bearer ${token}` } });
  const body = await response.json().catch(() => ({})) as { data?: T[]; detail?: string; title?: string };
  if (!response.ok) throw httpError(response.status, body, body.detail ?? body.title ?? `HTTP ${response.status}`);
  return body.data ?? [];
}

export function searchLogs(base: string, token: string, query: { from: string; to: string; service?: string; q?: string }): Promise<LogLine[]> {
  const params = new URLSearchParams({ from: query.from, to: query.to, limit: String(LOG_LIMIT) });
  if (query.service) params.set("service", query.service);
  if (query.q) params.set("q", query.q);
  return read<LogLine>(`${base}/api/v1/observability/logs?${params.toString()}`, token);
}

export const listRuns = (base: string, token: string) => read<Run>(`${base}/api/v1/deployments`, token);
