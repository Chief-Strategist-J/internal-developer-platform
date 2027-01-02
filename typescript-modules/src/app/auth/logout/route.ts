/**
 * Role: OIDC sign-out route revoking backend session and returning provider end-session URL.
 * Blueprint: IF-02 / OB-03 / OB-60 (wrapped in `withServerRequestSpan`; no silent catch blocks).
 * Invariants: A failed backend revoke never prevents clearing cookies or returning the provider logout URL.
 */

import { NextResponse, type NextRequest } from "next/server";
import {
  fromExternal,
  log,
  withServerRequestSpan,
} from "../../../infra/observability/instrument/server";
import { OIDC_CONSTANTS } from "../../../shared/constants/system.constants";
import { oidcSettings, publicOrigin, SESSION_COOKIE, HINT_COOKIE, REFRESH_COOKIE, TOKEN_COOKIE, NO_STORE, discover, traceHeaders } from "../oidc";

export const dynamic = "force-dynamic";

export async function POST(req: NextRequest): Promise<NextResponse> {
  return withServerRequestSpan(
    { method: req.method, path: "/auth/logout", headers: req.headers },
    async () => {
      const settings = oidcSettings();
      // WHY: the header only proves the portal page sent this; the token comes from the cookie.
      const sent = req.headers.get("authorization");
      const token = req.cookies.get(TOKEN_COOKIE)?.value;
      const authorization = sent && token ? `Bearer ${token}` : sent;
      type Held = { sessionId: string; clientId: string; issuer: string } | null;
      let held: Held = null;
      try {
        held = JSON.parse(req.cookies.get(SESSION_COOKIE)?.value ?? "null") as Held;
      } catch (err) {
        const wrapped = fromExternal(err, "validation", "oidc session cookie parse failed");
        log("WARN", "oidc_session_cookie_parse_failed", {
          error_type: wrapped.errorKind,
          error_fingerprint: wrapped.fingerprint,
        });
        held = null;
      }
      let url: string | undefined;
      let revoked = false;
      if (settings && held && authorization) {
        // WHY: A failed backend revoke must not keep the user signed in at the identity provider.
        let answer: Response | null = null;
        try {
          answer = await fetch(`${settings.backend}${OIDC_CONSTANTS.LOGOUT_PATH}`, {
            method: "POST",
            cache: "no-store",
            headers: {
              authorization,
              "content-type": "application/json",
              [OIDC_CONSTANTS.TENANT_HEADER]: settings.tenant,
              "idempotency-key": crypto.randomUUID(),
              ...traceHeaders(req),
            },
            body: JSON.stringify({ tenantId: settings.tenant, sessionId: held.sessionId }),
          });
        } catch (err) {
          const wrapped = fromExternal(err, "unavailable", "oidc backend logout failed");
          log("WARN", "oidc_backend_logout_failed", {
            error_type: wrapped.errorKind,
            error_fingerprint: wrapped.fingerprint,
          });
          answer = null;
        }
        revoked = answer?.ok === true;
        if (answer && !answer.ok) {
          log("WARN", "oidc_backend_logout_rejected", { status: answer.status });
        }
        try {
          const discovery = await discover<{ end_session_endpoint?: string }>(held.issuer);
          if (discovery.end_session_endpoint) {
            const target = new URL(discovery.end_session_endpoint);
            target.searchParams.set("client_id", held.clientId);
            target.searchParams.set("post_logout_redirect_uri", `${publicOrigin(req).origin}/`);
            const hint = req.cookies.get(HINT_COOKIE)?.value;
            if (hint) {
              target.searchParams.set("id_token_hint", hint);
            }
            url = target.toString();
          }
        } catch (err) {
          const wrapped = fromExternal(err, "unavailable", "oidc logout discovery failed");
          log("WARN", "oidc_logout_discovery_failed", {
            error_type: wrapped.errorKind,
            error_fingerprint: wrapped.fingerprint,
          });
          url = undefined;
        }
      }
      const res = NextResponse.json({ url, revoked }, { headers: NO_STORE });
      res.cookies.set(TOKEN_COOKIE, "", { path: "/", maxAge: 0 });
      res.cookies.set(REFRESH_COOKIE, "", { path: "/auth", maxAge: 0 });
      res.cookies.set(HINT_COOKIE, "", { path: "/auth", maxAge: 0 });
      res.cookies.set(SESSION_COOKIE, "", { path: "/auth", maxAge: 0 });
      return res;
    },
  );
}
