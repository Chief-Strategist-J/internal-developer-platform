/**
 * Role: Next.js 16.5 request proxy propagating W3C Trace Context across proxied API, v1, and auth routes.
 * Blueprint: OB-03 / OB-110 (replaces deprecated `middleware.ts` without direct `@opentelemetry/*` imports).
 * Invariants: Preserves valid incoming/active trace edges without minting orphan spans; echoes trace headers on responses.
 */

import { NextRequest, NextResponse } from "next/server";
import {
  HEADERS,
  HEADER_CANONICAL_NAMES,
  formatTraceparent,
  generateSpanId,
  generateTraceId,
  parseTraceparent,
} from "./infra/observability/instrument/index";
import { injectHeaders } from "./infra/observability/instrument/server";
import { TOKEN_COOKIE } from "./app/auth/oidc";
import { OIDC_CONSTANTS } from "./shared/constants/system.constants";

export function proxy(request: NextRequest): NextResponse {
  const requestHeaders = new Headers(request.headers);

  // WHY: Check incoming browser traceparent BEFORE injectHeaders, so Next.js's auto-span never overwrites the browser trace ID.
  let parsed = parseTraceparent(request.headers.get(HEADERS.TRACEPARENT));
  if (!parsed) {
    injectHeaders(requestHeaders);
    parsed = parseTraceparent(requestHeaders.get(HEADERS.TRACEPARENT));
  }

  const traceId = parsed ? parsed.traceId : generateTraceId();
  const spanId = parsed ? parsed.spanId : generateSpanId();
  const traceFlags = parsed ? parsed.traceFlags : 1;
  const traceparent = formatTraceparent(traceId, spanId, traceFlags);

  if (traceparent) {
    requestHeaders.set(HEADER_CANONICAL_NAMES.TRACEPARENT, traceparent);
    requestHeaders.set(HEADER_CANONICAL_NAMES.X_TRACE_ID, traceId);
    requestHeaders.set(HEADER_CANONICAL_NAMES.X_SPAN_ID, spanId);
  }

  // WHY: only the page can set this header cross-origin rules allow, so a forged request never gets the cookie token (CSRF).
  const token = request.cookies.get(TOKEN_COOKIE)?.value;
  if (token && !request.nextUrl.pathname.startsWith("/auth/") && request.headers.get("authorization")?.endsWith(`.${OIDC_CONSTANTS.PAGE_TOKEN_MARK}`)) {
    requestHeaders.set("authorization", `Bearer ${token}`);
  }

  const response = NextResponse.next({ request: { headers: requestHeaders } });

  if (traceparent) {
    response.headers.set(HEADER_CANONICAL_NAMES.TRACEPARENT, traceparent);
    response.headers.set(HEADER_CANONICAL_NAMES.X_TRACE_ID, traceId);
    response.headers.set(HEADER_CANONICAL_NAMES.X_SPAN_ID, spanId);
  }

  return response;
}

export const config = {
  matcher: ["/api/:path*", "/v1/:path*", "/auth/:path*", "/healthz", "/readyz"],
};
