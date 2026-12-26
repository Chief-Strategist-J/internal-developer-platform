import { OIDC_CONSTANTS } from "../../../shared/constants/system.constants";
import { NextResponse, type NextRequest } from "next/server";
import { oidcSettings, publicOrigin, SESSION_COOKIE, HINT_COOKIE, NO_STORE, discover, traceHeaders } from "../oidc";

export const dynamic = "force-dynamic";

/** Revokes the backend session, then answers with the provider's sign-out address; no url means the provider session stays, revoked false that the backend one does. */
export async function POST(req: NextRequest): Promise<NextResponse> {
  const settings = oidcSettings();
  const authorization = req.headers.get("authorization");
  type Held = { sessionId: string; clientId: string; issuer: string } | null;
  let held: Held = null;
  try {
    held = JSON.parse(req.cookies.get(SESSION_COOKIE)?.value ?? "null") as Held;
  } catch {
    held = null;
  }
  let url: string | undefined;
  let revoked = false;
  if (settings && held && authorization) {
    // A failed revoke must not keep the user signed in at the provider.
    const answer = await fetch(`${settings.backend}${OIDC_CONSTANTS.LOGOUT_PATH}`, {
      method: "POST", cache: "no-store",
      headers: { authorization, "content-type": "application/json", [OIDC_CONSTANTS.TENANT_HEADER]: settings.tenant, "idempotency-key": crypto.randomUUID(), ...traceHeaders(req) },
      body: JSON.stringify({ tenantId: settings.tenant, sessionId: held.sessionId })
    }).catch(() => null);
    revoked = answer?.ok === true;
    try {
      const discovery = await discover<{ end_session_endpoint?: string }>(held.issuer);
      if (discovery.end_session_endpoint) {
        const target = new URL(discovery.end_session_endpoint);
        target.searchParams.set("client_id", held.clientId);
        target.searchParams.set("post_logout_redirect_uri", `${publicOrigin(req).origin}/`);
        const hint = req.cookies.get(HINT_COOKIE)?.value;
        if (hint) target.searchParams.set("id_token_hint", hint);
        url = target.toString();
      }
    } catch {
      url = undefined;
    }
  }
  const res = NextResponse.json({ url, revoked }, { headers: NO_STORE });
  res.cookies.set(HINT_COOKIE, "", { path: "/auth", maxAge: 0 });
  res.cookies.set(SESSION_COOKIE, "", { path: "/auth", maxAge: 0 });
  return res;
}
