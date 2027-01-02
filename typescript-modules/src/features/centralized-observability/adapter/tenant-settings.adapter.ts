/**
 * Blueprint: reads and saves of the tenant's telemetry addresses and health-check defaults.
 * Invariants: a save sends the version read as If-Match; refused fields are reported by name.
 */
import { FieldProblem, fieldErrorsOf, parseProblemPayload } from "../../../shared/errors/problem";
import { problem } from "../../../shared/utils.plain";
import { buildRequestHeaders, requestData } from "./http";

export type TenantSettings = Record<string, string | number | null> & { version: number };

const at = (base: string, path: string) => `${base}/api/v1/observability/${path}`;

export const getTenantSettings = (base: string, token: string, path: string) => requestData<TenantSettings>(at(base, path), token);

export async function saveTenantSettings(base: string, token: string, path: string, { version, ...values }: TenantSettings): Promise<TenantSettings> {
  const headers = buildRequestHeaders(token, { method: "PUT", body: values, ...(version > 0 ? { ifMatch: version } : {}) });
  const response = await fetch(at(base, path), { method: "PUT", headers, body: JSON.stringify(values) });
  const body = await response.json().catch(() => null);
  if (!response.ok) throw new FieldProblem(parseProblemPayload(response.status, body, problem(response.status)).detail, fieldErrorsOf(body));
  return body.data as TenantSettings;
}
