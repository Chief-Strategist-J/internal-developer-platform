/**
 * Role: OIDC renewal route spending the HttpOnly refresh token for a new portal access token.
 * Blueprint: IF-02 / OB-03 / OB-60 (wrapped in `withServerRequestSpan`; never logs token values).
 * Invariants: The refresh token never reaches the page; a failed renewal leaves cookies and session as they are.
 */

import { NextResponse, type NextRequest } from "next/server";
import { fromExternal, log, withServerRequestSpan } from "../../../infra/observability/instrument/server";
import { OIDC_CONSTANTS } from "../../../shared/constants/system.constants";
import { HINT_COOKIE, NO_STORE, oidcSettings, publicOrigin, REFRESH_COOKIE, REFRESH_PATH, SESSION_COOKIE, pageToken, setTokenCookie, traceHeaders } from "../oidc";

export const dynamic = "force-dynamic";

export async function POST(req: NextRequest): Promise<NextResponse> {
  return withServerRequestSpan(
    { method: req.method, path: "/auth/renew", headers: req.headers },
    async () => {
      const refused = (status: number) => new NextResponse(null, { status, headers: NO_STORE });
      const settings = oidcSettings();
      const refreshToken = req.cookies.get(REFRESH_COOKIE)?.value;
      if (!settings || !refreshToken) {
        log("WARN", "oidc_renew_unavailable", { has_settings: Boolean(settings), has_refresh_token: Boolean(refreshToken) });
        return refused(404);
      }
      try {
        const held = JSON.parse(req.cookies.get(SESSION_COOKIE)?.value ?? "null") as { sessionId: string } | null;
        if (!held) {
          return refused(404);
        }
        const answer = await fetch(`${settings.backend}${REFRESH_PATH}`, {
          method: "POST",
          cache: "no-store",
          headers: { "content-type": "application/json", [OIDC_CONSTANTS.TENANT_HEADER]: settings.tenant, ...traceHeaders(req) },
          body: JSON.stringify({ tenantId: settings.tenant, sessionId: held.sessionId, refreshToken }),
        });
        if (!answer.ok) {
          log("WARN", "oidc_renew_rejected", { status: answer.status });
          return refused(answer.status);
        }
        const { data } = await answer.json() as {
          data: { accessToken: string; idToken?: string; refreshToken: string; session: { expiresAt: string } };
        };
        const res = NextResponse.json({ data: { accessToken: pageToken(data.accessToken) } }, { headers: NO_STORE });
        setTokenCookie(res, data.accessToken, publicOrigin(req).secure);
        const cookie = {
          httpOnly: true,
          secure: publicOrigin(req).secure,
          sameSite: "strict" as const,
          path: "/auth",
          expires: new Date(data.session.expiresAt),
        };
        res.cookies.set(REFRESH_COOKIE, data.refreshToken, cookie);
        if (data.idToken) {
          res.cookies.set(HINT_COOKIE, data.idToken, cookie);
        }
        return res;
      } catch (err) {
        const wrapped = fromExternal(err, "unavailable", "oidc renew failed");
        log("ERROR", "oidc_renew_failed", {
          error_type: wrapped.errorKind,
          error_fingerprint: wrapped.fingerprint,
        });
        return refused(502);
      }
    },
  );
}
