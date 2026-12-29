/**
 * Role: OIDC authorization start route initiating PKCE flow with the platform backend.
 * Blueprint: IF-02 / OB-03 / OB-60 (wrapped in `withServerRequestSpan`; logs failures with constant templates).
 * Invariants: Passwords, signup, and reset stay on the identity provider; propagates W3C trace context upstream.
 */

import { NextResponse, type NextRequest } from "next/server";
import {
  fromExternal,
  log,
  withServerRequestSpan,
} from "../../../infra/observability/instrument/server";
import { OIDC_CONSTANTS } from "../../../shared/constants/system.constants";
import { backToPortal, CALLBACK_PATH, FLOW_COOKIE, oidcSettings, publicOrigin, discover, traceHeaders } from "../oidc";

export const dynamic = "force-dynamic";

interface Authorize {
  clientId: string;
  state: string;
  nonce: string;
  codeChallenge: string;
  codeChallengeMethod: string;
  codeVerifier: string;
  issuerUrl: string;
}

export async function GET(req: NextRequest): Promise<NextResponse> {
  return withServerRequestSpan(
    { method: req.method, path: "/auth/start", headers: req.headers },
    async () => {
      const settings = oidcSettings();
      if (!settings) {
        log("WARN", "oidc_settings_unconfigured", { route: "/auth/start" });
        return backToPortal(req, "unconfigured");
      }
      const { origin, secure } = publicOrigin(req);
      const redirectUri = `${origin}${CALLBACK_PATH}`;
      try {
        const query = new URLSearchParams({
          redirect_uri: redirectUri,
          ...(settings.issuer ? { issuer_url: settings.issuer } : {}),
        });
        const started = await fetch(`${settings.backend}${OIDC_CONSTANTS.AUTHORIZE_PATH}?${query}`, {
          headers: { [OIDC_CONSTANTS.TENANT_HEADER]: settings.tenant, ...traceHeaders(req) },
          cache: "no-store",
        });
        if (!started.ok) {
          log("WARN", "oidc_authorize_request_failed", { status: started.status });
          return backToPortal(req, "failed");
        }
        const { data } = await started.json() as { data: Authorize };
        const discovery = await discover<{ authorization_endpoint: string }>(data.issuerUrl);
        const target = new URL(discovery.authorization_endpoint);
        const params = {
          response_type: "code",
          scope: OIDC_CONSTANTS.SCOPE,
          client_id: data.clientId,
          redirect_uri: redirectUri,
          state: data.state,
          nonce: data.nonce,
          code_challenge: data.codeChallenge,
          code_challenge_method: data.codeChallengeMethod,
          prompt: ({ signup: "create", renew: "none" } as Record<string, string>)[req.nextUrl.searchParams.get("mode") ?? ""] ?? "login",
        };
        for (const [key, value] of Object.entries(params)) {
          target.searchParams.set(key, value);
        }
        const res = NextResponse.redirect(target, 303);
        res.cookies.set(
          FLOW_COOKIE,
          JSON.stringify({
            state: data.state,
            verifier: data.codeVerifier,
            redirectUri,
            clientId: data.clientId,
            issuer: data.issuerUrl,
          }),
          {
            httpOnly: true,
            secure,
            sameSite: "lax",
            path: "/auth",
            maxAge: OIDC_CONSTANTS.FLOW_TTL_SECONDS,
          },
        );
        return res;
      } catch (err) {
        const wrapped = fromExternal(err, "unavailable", "oidc start failed");
        log("ERROR", "oidc_start_failed", {
          error_type: wrapped.errorKind,
          error_fingerprint: wrapped.fingerprint,
        });
        return backToPortal(req, "failed");
      }
    },
  );
}
