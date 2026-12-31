/**
 * Role: OIDC handoff route giving the portal page the claims of the access token held in its cookie.
 * Blueprint: IF-02 / OB-03 / OB-60 (wrapped in `withServerRequestSpan`; never logs token values).
 * Invariants: Returns `cache-control: no-store`; the token itself never reaches the page.
 */

import { NextResponse, type NextRequest } from "next/server";
import { log, withServerRequestSpan } from "../../../infra/observability/instrument/server";
import { NO_STORE, pageToken, TOKEN_COOKIE } from "../oidc";

export async function POST(req: NextRequest): Promise<NextResponse> {
  return withServerRequestSpan(
    { method: req.method, path: "/auth/session", headers: req.headers },
    () => {
      const accessToken = req.cookies.get(TOKEN_COOKIE)?.value;
      if (!accessToken) {
        log("WARN", "oidc_handoff_token_missing", { status: 404 });
        return new NextResponse(null, { status: 404, headers: NO_STORE });
      }
      return NextResponse.json({ data: { accessToken: pageToken(accessToken) } }, { headers: NO_STORE });
    },
  );
}
