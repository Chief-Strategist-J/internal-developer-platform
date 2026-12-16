// Passes the portal's trace context to the API, so the API's steps appear under the portal's step.
import { context, propagation } from "@opentelemetry/api";
import { NextRequest, NextResponse } from "next/server";

export function middleware(request: NextRequest): NextResponse {
  const headers = new Headers(request.headers);
  propagation.inject(context.active(), headers, { set: (carrier, key, value) => carrier.set(key, value) });
  return NextResponse.next({ request: { headers } });
}

export const config = { matcher: ["/api/:path*", "/v1/:path*"] };
