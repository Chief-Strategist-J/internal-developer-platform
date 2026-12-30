/**
 * Role: Portal liveness healthcheck route handler.
 * Blueprint: IF-02 / OB-03 (wrapped in `withServerRequestSpan` and echoes trace headers).
 * Invariants: Returns HTTP 200 JSON `{ status: "ok" }` with no side effects.
 */

import { NextResponse, type NextRequest } from "next/server";
import { withServerRequestSpan } from "../../infra/observability/instrument/server";

export async function GET(req: NextRequest): Promise<NextResponse> {
  return withServerRequestSpan(
    { method: req.method, path: "/healthcheck", headers: req.headers },
    () => NextResponse.json({ status: "ok" }, { status: 200 }),
  );
}
