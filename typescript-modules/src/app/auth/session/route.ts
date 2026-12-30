/**
 * Role: One-time OIDC token handoff route delivering the access token cookie to the portal page.
 * Blueprint: IF-02 / OB-03 / OB-60 (wrapped in `withServerRequestSpan`; never logs token values).
 * Invariants: Returns `cache-control: no-store`; clears the handoff cookie immediately upon read.
 */

import { NextResponse, type NextRequest } from "next/server";
import { log, withServerRequestSpan } from "../../../infra/observability/instrument/server";
import { NO_STORE, TOKEN_COOKIE } from "../oidc";

export async function POST(req: NextRequest): Promise<NextResponse> {
  return withServerRequestSpan(
    { method: req.method, path: "/auth/session", headers: req.headers },
    () => {
      const accessToken = req.cookies.get(TOKEN_COOKIE)?.value;
      if (!accessToken) {
        log("WARN", "oidc_handoff_token_missing", { status: 404 });
        return new NextResponse(null, { status: 404, headers: NO_STORE });
      }
      const res = NextResponse.json({ data: { accessToken } }, { headers: NO_STORE });
      res.cookies.set(TOKEN_COOKIE, "", { path: "/auth", maxAge: 0 });
      return res;
    },
  );
}
