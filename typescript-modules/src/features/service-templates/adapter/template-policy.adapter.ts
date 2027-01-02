/**
 * Blueprint: reads and saves the tenant's service template policy.
 * Invariants: nothing is defaulted; a save sends the version read as If-Match; refused fields are reported by name.
 */
import { FieldProblem, fieldErrorsOf, parseProblemPayload } from "../../../shared/errors/problem";
import { authHeaders } from "../../../shared/utils.live";
import { problem } from "../../../shared/utils.plain";

export type PolicyValues = Record<string, number | string | readonly string[] | null>;

export interface TemplatePolicy {
  readonly configured: boolean;
  readonly version: number;
  readonly settings: PolicyValues | null;
}

const PATH = "/api/v1/service-templates/settings";

async function answer(response: Response): Promise<TemplatePolicy> {
  const body = await response.json().catch(() => null);
  if (response.ok) return body.data as TemplatePolicy;
  const parsed = parseProblemPayload(response.status, body, problem(response.status));
  throw Object.assign(new FieldProblem(parsed.detail, fieldErrorsOf(body)), { problem: parsed });
}

export const getTemplatePolicy = async (base: string, token: string) =>
  answer(await fetch(`${base}${PATH}`, { headers: authHeaders(token), cache: "no-store" }));

export async function saveTemplatePolicy(base: string, token: string, values: PolicyValues, version: number): Promise<TemplatePolicy> {
  const headers = { ...(authHeaders(token) as Record<string, string>), "Content-Type": "application/json", ...(version > 0 ? { "If-Match": `"${version}"` } : {}) };
  return answer(await fetch(`${base}${PATH}`, { method: "PUT", headers, body: JSON.stringify(values) }));
}
