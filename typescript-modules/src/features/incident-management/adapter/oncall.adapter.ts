/**
 * Blueprint: on-call reads and writes: who is on call, the tenant's provider settings and native shifts.
 * Invariants: the PagerDuty token is sent, never read back; a refused field keeps its server message.
 */
import { fetchAllPages } from "../../../shared/utils.pages";
import { FieldProblem, fieldErrorsOf, parseProblemPayload } from "../../../shared/errors/problem";
import { newIdempotencyKey } from "../../../shared/utils.keys";
import { authHeaders } from "../../../shared/utils.live";
import { problem } from "../../../shared/utils.plain";

export type OncallProvider = "PAGERDUTY_SYNC" | "NATIVE";
export type ShiftRole = "primary" | "secondary" | "lead";

export interface Responder {
  readonly userId?: string;
  readonly name?: string;
  readonly until: string | null;
}

export interface OncallNow {
  readonly asOf: string;
  readonly configured: boolean;
  readonly provider?: OncallProvider;
  readonly covered: boolean;
  readonly primary: Responder | null;
  readonly secondary: Responder | null;
  readonly escalationLead: Responder | null;
  readonly secondaryDelayMinutes: number | null;
  readonly nextShiftStart: string | null;
  readonly pagesLast7Days: number | null;
  readonly pagesAtNight: number | null;
  readonly quietStart?: string;
  readonly quietEnd?: string;
  readonly timeZone?: string;
}

export interface OncallSettings {
  readonly provider: OncallProvider | "";
  readonly quietStart: string;
  readonly quietEnd: string;
  readonly timeZone: string;
  readonly secondaryDelayMinutes: number | null;
  readonly pagerDutyPolicyId: string;
  readonly pagerDutyApiUrl: string;
  readonly hasPagerDutyToken: boolean;
  readonly version: number;
}

export type SaveOncallSettings = Omit<OncallSettings, "hasPagerDutyToken" | "version"> & { readonly pagerDutyToken: string };

export interface OncallShift {
  readonly shiftId: string;
  readonly userId: string;
  readonly role: ShiftRole;
  readonly startsAt: string;
  readonly endsAt: string;
}

const PATH = "/api/v1/incidents/oncall";

async function call<T>(base: string, token: string, path: string, method = "GET", body?: unknown, headers: Record<string, string> = {}): Promise<T> {
  const { response, body: payload } = await fetchAllPages(`${base}${PATH}${path}`, {
    method,
    cache: "no-store",
    headers: { ...authHeaders(token), ...(body === undefined ? {} : { "Content-Type": "application/json" }), ...headers },
    body: body === undefined ? undefined : JSON.stringify(body)
  });
  if (!response.ok) throw new FieldProblem(parseProblemPayload(response.status, payload, problem(response.status)).detail, fieldErrorsOf(payload));
  return (payload?.data ?? payload) as T;
}

export const getOncallNow = (base: string, token: string) => call<OncallNow>(base, token, "/current");
export const getOncallSettings = (base: string, token: string) => call<OncallSettings>(base, token, "/settings");
export const saveOncallSettings = (base: string, token: string, version: number, next: SaveOncallSettings) =>
  call<OncallSettings>(base, token, "/settings", "PUT", next, { "If-Match": `"${version}"`, "Idempotency-Key": newIdempotencyKey() });
export const listShifts = (base: string, token: string) => call<OncallShift[]>(base, token, "/shifts");
export const addShift = (base: string, token: string, shift: Omit<OncallShift, "shiftId">) =>
  call<OncallShift>(base, token, "/shifts", "POST", shift, { "Idempotency-Key": newIdempotencyKey() });
export const removeShift = (base: string, token: string, shiftId: string) => call<null>(base, token, `/shifts/${encodeURIComponent(shiftId)}`, "DELETE");
