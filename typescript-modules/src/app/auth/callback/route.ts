/**
 * Role: OIDC callback route exchanging authorization code and PKCE verifier via the platform backend.
 * Blueprint: IF-02 / OB-03 / OB-60 (wrapped in `withServerRequestSpan`; logs failures with constant templates).
 * Invariants: Validates state against the flow cookie; propagates W3C trace context upstream; keeps tokens HttpOnly.
 */

import type { NextRequest, NextResponse } from "next/server";
import {
  fromExternal,
  log,
  withServerRequestSpan,
} from "../../../infra/observability/instrument/server";
import { OIDC_CONSTANTS } from "../../../shared/constants/system.constants";
import { backToPortal, FLOW_COOKIE, HINT_COOKIE, oidcSettings, publicOrigin, REFRESH_COOKIE, SESSION_COOKIE, TOKEN_COOKIE, traceHeaders } from "../oidc";

export const dynamic = "force-dynamic";

export async function GET(req: NextRequest): Promise<NextResponse> {
  return withServerRequestSpan(
    { method: req.method, path: "/auth/callback", headers: req.headers },
    async () => {
      const settings = oidcSettings();
      if (!settings) {
        log("WARN", "oidc_settings_unconfigured", { route: "/auth/callback" });
        return backToPortal(req, "unconfigured");
      }
      const code = req.nextUrl.searchParams.get("code");
      const state = req.nextUrl.searchParams.get("state");
      try {
        const flow = JSON.parse(req.cookies.get(FLOW_COOKIE)?.value ?? "null") as {
          state: string;
          verifier: string;
          redirectUri: string;
          clientId: string;
          issuer: string;
        } | null;
        if (!code || !flow || state !== flow.state) {
          log("WARN", "oidc_callback_state_mismatch", { has_code: Boolean(code), has_flow: Boolean(flow) });
          return backToPortal(req, "failed");
        }
        const finished = await fetch(`${settings.backend}${OIDC_CONSTANTS.CALLBACK_PATH}`, {
          method: "POST",
          cache: "no-store",
          headers: { "content-type": "application/json", [OIDC_CONSTANTS.TENANT_HEADER]: settings.tenant, ...traceHeaders(req) },
          body: JSON.stringify({
            tenantId: settings.tenant,
            issuerUrl: flow.issuer,
            code,
            state,
            redirectUri: flow.redirectUri,
            pkceVerifier: flow.verifier,
          }),
        });
        if (!finished.ok) {
          log("WARN", "oidc_callback_exchange_failed", { status: finished.status });
          return backToPortal(req, "failed");
        }
        const { data } = await finished.json() as {
          data: { accessToken?: string; idToken?: string; refreshToken?: string; session: { id: string; expiresAt: string } };
        };
        if (!data.accessToken) {
          return backToPortal(req, "pending");
        }
        const res = backToPortal(req, "ok");
        const secure = publicOrigin(req).secure;
        res.cookies.set(TOKEN_COOKIE, data.accessToken, {
          httpOnly: true,
          secure,
          sameSite: "strict",
          path: "/auth",
          maxAge: OIDC_CONSTANTS.TOKEN_HANDOFF_TTL_SECONDS,
        });
        res.cookies.set(
          SESSION_COOKIE,
          JSON.stringify({ sessionId: data.session.id, clientId: flow.clientId, issuer: flow.issuer }),
          { httpOnly: true, secure, sameSite: "strict", path: "/auth", expires: new Date(data.session.expiresAt) },
        );
        // WHY: set even when empty, so an earlier user's refresh token never outlives this sign-in.
        res.cookies.set(REFRESH_COOKIE, data.refreshToken ?? "", {
          httpOnly: true,
          secure,
          sameSite: "strict",
          path: "/auth",
          ...(data.refreshToken ? { expires: new Date(data.session.expiresAt) } : { maxAge: 0 }),
        });
        if (data.idToken) {
          res.cookies.set(HINT_COOKIE, data.idToken, {
            httpOnly: true,
            secure,
            sameSite: "strict",
            path: "/auth",
            expires: new Date(data.session.expiresAt),
          });
        }
        return res;
      } catch (err) {
        const wrapped = fromExternal(err, "unavailable", "oidc callback failed");
        log("ERROR", "oidc_callback_failed", {
          error_type: wrapped.errorKind,
          error_fingerprint: wrapped.fingerprint,
        });
        return backToPortal(req, "failed");
      }
    },
  );
}
