/**
 * Role: Local-development-only token bootstrap route keeping the dev bootstrap secret server-side.
 * Blueprint: IF-02 / OB-03 / OB-60 (wrapped in `withServerRequestSpan`; propagates W3C trace context upstream).
 * Invariants: Disabled in production and whenever OIDC is configured; never exposes `DEV_BOOTSTRAP_SECRET`.
 */

import { NextResponse, type NextRequest } from "next/server";
import {
  fromExternal,
  injectHeaders,
  log,
  withServerRequestSpan,
} from "../../infra/observability/instrument/server";
import { NO_STORE, oidcSettings, pageToken, publicOrigin, setTokenCookie } from "../auth/oidc";

export async function POST(req: NextRequest): Promise<NextResponse> {
  return withServerRequestSpan(
    { method: req.method, path: "/dev-login", headers: req.headers },
    async () => {
      if (oidcSettings()) {
        return new NextResponse(null, { status: 409, headers: NO_STORE });
      }
      const secret = process.env["DEV_BOOTSTRAP_SECRET"];
      if (!secret || process.env.NODE_ENV === "production") {
        return new NextResponse(null, { status: 404, headers: NO_STORE });
      }
      const upstreamHeaders: Record<string, string> = {
        "Content-Type": "application/json",
        "X-Bootstrap-Secret": secret,
      };
      injectHeaders(upstreamHeaders);
      try {
        const res = await fetch(`${process.env["BACKEND_URL"]}/api/v1/auth/token`, {
          method: "POST",
          headers: upstreamHeaders,
          body: JSON.stringify({
            subjectId: "local-dev",
            tenantId: process.env["DEV_TENANT_ID"] ?? "tenant-fintech",
            roles: ["PlatformAdmin"],
            ttlSeconds: 3600,
          }),
        });
        if (!res.ok) {
          log(res.status >= 500 ? "ERROR" : "WARN", "dev_login_upstream_failed", { status: res.status });
        }
        const body = await res.json() as { data?: { accessToken?: string; token?: string } };
        const issued = body.data?.accessToken ?? body.data?.token;
        if (!res.ok || !issued) {
          return NextResponse.json(body, { status: res.status, headers: NO_STORE });
        }
        const held = pageToken(issued);
        const answer = NextResponse.json(
          { ...body, data: { ...body.data, ...(body.data?.accessToken ? { accessToken: held } : { token: held }) } },
          { status: res.status, headers: NO_STORE },
        );
        setTokenCookie(answer, issued, publicOrigin(req).secure);
        return answer;
      } catch (err) {
        const wrapped = fromExternal(err, "unavailable", "dev login upstream failed");
        log("ERROR", "dev_login_upstream_error", {
          error_type: wrapped.errorKind,
          error_fingerprint: wrapped.fingerprint,
        });
        return NextResponse.json(
          { error: { code: "UPSTREAM_UNAVAILABLE", message: "dev login backend unavailable" } },
          { status: 502, headers: NO_STORE },
        );
      }
    },
  );
}
