import { OIDC_CONSTANTS } from "../../../shared/constants/system.constants";
import type { NextRequest, NextResponse } from "next/server";
import { backToPortal, FLOW_COOKIE, HINT_COOKIE, oidcSettings, publicOrigin, SESSION_COOKIE, TOKEN_COOKIE, traceHeaders } from "../oidc";

export const dynamic = "force-dynamic";

export async function GET(req: NextRequest): Promise<NextResponse> {
  const settings = oidcSettings();
  if (!settings) return backToPortal(req, "unconfigured");
  const code = req.nextUrl.searchParams.get("code");
  const state = req.nextUrl.searchParams.get("state");
  try {
    const flow = JSON.parse(req.cookies.get(FLOW_COOKIE)?.value ?? "null") as { state: string; verifier: string; redirectUri: string; clientId: string; issuer: string } | null;
    // The state must be the one this browser started with.
    if (!code || !flow || state !== flow.state) return backToPortal(req, "failed");
    const finished = await fetch(`${settings.backend}${OIDC_CONSTANTS.CALLBACK_PATH}`, {
      method: "POST", cache: "no-store",
      headers: { "content-type": "application/json", [OIDC_CONSTANTS.TENANT_HEADER]: settings.tenant, ...traceHeaders(req) },
      body: JSON.stringify({ tenantId: settings.tenant, issuerUrl: flow.issuer, code, state, redirectUri: flow.redirectUri, pkceVerifier: flow.verifier })
    });
    if (!finished.ok) return backToPortal(req, "failed");
    const { data } = await finished.json() as { data: { accessToken?: string; idToken?: string; session: { id: string; expiresAt: string } } };
    if (!data.accessToken) return backToPortal(req, "pending");
    const res = backToPortal(req, "ok");
    res.cookies.set(TOKEN_COOKIE, data.accessToken, { httpOnly: true, secure: publicOrigin(req).secure, sameSite: "strict", path: "/auth", maxAge: OIDC_CONSTANTS.TOKEN_HANDOFF_TTL_SECONDS });
    // Kept for sign-out: which backend session to revoke and which client to end at the provider.
    res.cookies.set(SESSION_COOKIE, JSON.stringify({ sessionId: data.session.id, clientId: flow.clientId, issuer: flow.issuer }),
      { httpOnly: true, secure: publicOrigin(req).secure, sameSite: "strict", path: "/auth", expires: new Date(data.session.expiresAt) });
    if (data.idToken) {
      res.cookies.set(HINT_COOKIE, data.idToken, { httpOnly: true, secure: publicOrigin(req).secure, sameSite: "strict", path: "/auth", expires: new Date(data.session.expiresAt) });
    }
    return res;
  } catch {
    return backToPortal(req, "failed");
  }
}
