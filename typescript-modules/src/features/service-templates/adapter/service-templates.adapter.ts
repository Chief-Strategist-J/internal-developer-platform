/**
 * Blueprint: reads template versions and lineage, and sends the template commands the OpenAPI publishes.
 * Invariants: a refused command surfaces the server's detail; nothing is defaulted for the user.
 */
import { parseProblemPayload } from "../../../shared/errors/problem";
import { authHeaders } from "../../../shared/utils.live";
import { newIdempotencyKey } from "../../../shared/utils.keys";
import { fetchAllPages } from "../../../shared/utils.pages";
import { problem } from "../../../shared/utils.plain";

const BASE = "/api/v1/service-templates";

export type TemplateStatus = "DRAFT" | "ACTIVE" | "DEPRECATED" | "YANKED";

export interface TemplateVersion {
  readonly id: string;
  readonly templateId: string;
  readonly name: string;
  readonly runtime: string;
  readonly variant: string;
  readonly semver: string;
  readonly ownerGroup: string;
  readonly status: TemplateStatus;
  readonly version: number;
}

export interface ServiceLineage {
  readonly id: string;
  readonly serviceName: string;
  readonly namespace: string;
  readonly templateId: string;
  readonly templateVersion: string;
  readonly offPath: boolean;
}

async function check(response: Response, body: unknown): Promise<void> {
  if (response.ok) return;
  const parsed = parseProblemPayload(response.status, body, problem(response.status));
  throw Object.assign(new Error(parsed.detail), { problem: parsed });
}

async function list<T>(url: string, token: string): Promise<T[]> {
  const { response, body } = await fetchAllPages(url, { headers: authHeaders(token), cache: "no-store" });
  await check(response, body);
  return body?.data ?? [];
}

export const listTemplates = (base: string, token: string) => list<TemplateVersion>(`${base}${BASE}`, token);
export const listLineage = (base: string, token: string) => list<ServiceLineage>(`${base}${BASE}/lineage`, token);

/** Sends one command on a template version; the tenant comes from the verified token claims. */
export async function templateCommand(base: string, token: string, templateVersionId: string, command: "instantiate" | "lifecycle" | "upgrade-fleet", body: Record<string, unknown>, version?: number): Promise<void> {
  const headers = authHeaders(token) as Record<string, string>;
  const response = await fetch(`${base}${BASE}/${encodeURIComponent(templateVersionId)}:${command}`, {
    method: "POST",
    headers: { ...headers, "Content-Type": "application/json", "Idempotency-Key": newIdempotencyKey(), ...(version ? { "If-Match": `"${version}"` } : {}) },
    body: JSON.stringify(command === "lifecycle" ? body : { tenantId: headers["X-Tenant-ID"], ...body })
  });
  await check(response, await response.json().catch(() => null));
}
