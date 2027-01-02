/**
 * Role: Shared OIDC helper utilities for Next.js App Router auth endpoints.
 * Blueprint: IF-02 / OB-03 / OB-110 (propagates active server trace context via `server.ts` `injectHeaders`).
 * Invariants: Never generates non-W3C/random trace IDs when an active span exists; keeps issuer comparison exact.
 */

import { NextResponse, type NextRequest } from "next/server";
import {
  HEADERS,
  formatTraceparent,
  parseTraceparent,
} from "../../infra/observability/instrument/index";
import { injectHeaders } from "../../infra/observability/instrument/inject";
import { OIDC_CONSTANTS } from "../../shared/constants/system.constants";
import { jwtExpiryMs } from "../session";

export const FLOW_COOKIE = "oidc_flow";
export const TOKEN_COOKIE = "oidc_token";
export const SESSION_COOKIE = "oidc_session";
// WHY: Kept separate from the session cookie so an oversized ID token drops only the hint, not revocation.
export const HINT_COOKIE = "oidc_id_token";
export const REFRESH_COOKIE = "oidc_refresh";
export const REFRESH_PATH = "/api/v1/identity/sessions:refresh";
export const NO_STORE = { "cache-control": "no-store" };
export const CALLBACK_PATH = "/auth/callback";

export function oidcSettings(): { issuer: string | undefined; tenant: string; backend: string } | null {
  const issuer = process.env["OIDC_ISSUER_URL"];
  const tenant = process.env["OIDC_TENANT_ID"];
  const backend = process.env["BACKEND_URL"];
  return tenant && backend ? { issuer, tenant, backend } : null;
}

function firstHop(req: NextRequest, name: string): string | undefined {
  return req.headers.get(name)?.split(",")[0]?.trim() || undefined;
}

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

export function backToPortal(req: NextRequest, outcome: "ok" | "pending" | "failed" | "unconfigured"): NextResponse {
  const res = NextResponse.redirect(`${publicOrigin(req).origin}/?auth=${outcome}`, 303);
  res.cookies.delete({ name: FLOW_COOKIE, path: "/auth" });
  return res;
}

/** The page's copy of an access token: header and claims, without the signature. */
export function pageToken(token: string): string {
  return [...token.split(".").slice(0, 2), OIDC_CONSTANTS.PAGE_TOKEN_MARK].join(".");
}

export function setTokenCookie(res: NextResponse, token: string, secure: boolean): void {
  const expiry = jwtExpiryMs(token, Infinity);
  res.cookies.set(TOKEN_COOKIE, token, {
    httpOnly: true,
    secure,
    sameSite: "strict",
    path: "/",
    ...(Number.isFinite(expiry) ? { expires: new Date(expiry) } : {}),
  });
}

export function traceHeaders(req: NextRequest): Record<string, string> {
  const headers: Record<string, string> = {};
  injectHeaders(headers);
  if (!headers[HEADERS.TRACEPARENT]) {
    const parsed = parseTraceparent(req.headers.get(HEADERS.TRACEPARENT));
    if (parsed) {
      const formatted = formatTraceparent(parsed.traceId, parsed.spanId, parsed.traceFlags);
      if (formatted) {
        headers[HEADERS.TRACEPARENT] = formatted;
      }
    }
  }
  return headers;
}

export async function discover<T>(issuer: string): Promise<T> {
  const headers: Record<string, string> = {};
  injectHeaders(headers);
  const res = await fetch(`${issuer.replace(/\/+$/, "")}${OIDC_CONSTANTS.DISCOVERY_PATH}`, {
    headers,
    cache: "no-store",
  });
  return await res.json() as T;
}
