import { OIDC_CONSTANTS } from "../../../shared/constants/system.constants";
import { NextResponse, type NextRequest } from "next/server";
import { backToPortal, CALLBACK_PATH, FLOW_COOKIE, oidcSettings, publicOrigin, discover, traceHeaders } from "../oidc";

export const dynamic = "force-dynamic";

interface Authorize {
  clientId: string; state: string; nonce: string; codeChallenge: string; codeChallengeMethod: string; codeVerifier: string; issuerUrl: string;
}

// Passwords, signup and password reset stay on the identity provider's pages.
export async function GET(req: NextRequest): Promise<NextResponse> {
  const settings = oidcSettings();
  if (!settings) return backToPortal(req, "unconfigured");
  const { origin, secure } = publicOrigin(req);
  const redirectUri = `${origin}${CALLBACK_PATH}`;
  try {
    const query = new URLSearchParams({ redirect_uri: redirectUri, ...(settings.issuer ? { issuer_url: settings.issuer } : {}) });
    const started = await fetch(`${settings.backend}${OIDC_CONSTANTS.AUTHORIZE_PATH}?${query}`, { headers: { [OIDC_CONSTANTS.TENANT_HEADER]: settings.tenant, ...traceHeaders(req) }, cache: "no-store" });
    if (!started.ok) return backToPortal(req, "failed");
    const { data } = await started.json() as { data: Authorize };
    const discovery = await discover<{ authorization_endpoint: string }>(data.issuerUrl);
    const target = new URL(discovery.authorization_endpoint);
    const params = {
      response_type: "code", scope: OIDC_CONSTANTS.SCOPE, client_id: data.clientId, redirect_uri: redirectUri,
      state: data.state, nonce: data.nonce, code_challenge: data.codeChallenge, code_challenge_method: data.codeChallengeMethod,
      // OpenID "Initiating User Registration": the provider opens its signup form.
      ...(req.nextUrl.searchParams.get("mode") === "signup" ? { prompt: "create" } : {}),
      // Renewal: the provider answers from its own session or returns an error, never a form.
      ...(req.nextUrl.searchParams.get("mode") === "renew" ? { prompt: "none" } : {})
    };
    for (const [key, value] of Object.entries(params)) target.searchParams.set(key, value);
    const res = NextResponse.redirect(target, 303);
    res.cookies.set(FLOW_COOKIE, JSON.stringify({ state: data.state, verifier: data.codeVerifier, redirectUri, clientId: data.clientId, issuer: data.issuerUrl }),
      { httpOnly: true, secure, sameSite: "lax", path: "/auth", maxAge: OIDC_CONSTANTS.FLOW_TTL_SECONDS });
    return res;
  } catch {
    return backToPortal(req, "failed");
  }
}
