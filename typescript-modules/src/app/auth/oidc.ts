import { NextResponse, type NextRequest } from "next/server";
import { OIDC_CONSTANTS } from "../../shared/constants/system.constants";

export const FLOW_COOKIE = "oidc_flow";
export const TOKEN_COOKIE = "oidc_token";
export const SESSION_COOKIE = "oidc_session";
// Separate from the session cookie: an oversized ID token then loses only the hint, not the revoke.
export const HINT_COOKIE = "oidc_id_token";
export const NO_STORE = { "cache-control": "no-store" };
export const CALLBACK_PATH = "/auth/callback";

export function oidcSettings(): { issuer: string | undefined; tenant: string; backend: string } | null {
  const issuer = process.env["OIDC_ISSUER_URL"];
  const tenant = process.env["OIDC_TENANT_ID"];
  const backend = process.env["BACKEND_URL"];
  // The issuer is matched byte for byte against the token's iss, trailing slash included.
  return tenant && backend ? { issuer, tenant, backend } : null;
}

/** A proxy chain appends to the header; the first value is the one the browser used. */
function firstHop(req: NextRequest, name: string): string | undefined {
  return req.headers.get(name)?.split(",")[0]?.trim() || undefined;
}

/** The origin the browser used; request.url holds the container address behind a proxy. */
export function publicOrigin(req: NextRequest): { origin: string; secure: boolean } {
  const configured = process.env["PORTAL_PUBLIC_URL"];
  if (configured) {
    const url = new URL(configured);
    return { origin: url.origin, secure: url.protocol === "https:" };
  }
  const proto = firstHop(req, "x-forwarded-proto") ?? req.nextUrl.protocol.replace(":", "");
  const host = firstHop(req, "x-forwarded-host") ?? req.headers.get("host") ?? req.nextUrl.host;
  return { origin: `${proto}://${host}`, secure: proto === "https" };
}

/** Sends the browser home with the outcome the portal should report. */
export function backToPortal(req: NextRequest, outcome: "ok" | "pending" | "failed" | "unconfigured"): NextResponse {
  const res = NextResponse.redirect(`${publicOrigin(req).origin}/?auth=${outcome}`, 303);
  res.cookies.delete({ name: FLOW_COOKIE, path: "/auth" });
  return res;
}

/** Continues the caller's W3C trace, or starts one, on calls to the backend. */
export function traceHeaders(req: NextRequest): { traceparent: string } {
  const hex = () => crypto.randomUUID().replaceAll("-", "");
  return { traceparent: req.headers.get("traceparent") ?? `00-${hex()}-${hex().slice(16)}-01` };
}

export async function discover<T>(issuer: string): Promise<T> {
  return await (await fetch(`${issuer.replace(/\/+$/, "")}${OIDC_CONSTANTS.DISCOVERY_PATH}`, { cache: "no-store" })).json() as T;
}
