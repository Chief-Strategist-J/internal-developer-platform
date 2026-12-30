/**
 * Role: Local-development-only route returning configured dev tool links from server environment.
 * Blueprint: IF-02 / OB-03 (wrapped in `withServerRequestSpan`).
 * Invariants: Disabled in production; returns `Cache-Control: no-store`.
 */

import { NextResponse, type NextRequest } from "next/server";
import { withServerRequestSpan } from "../../infra/observability/instrument/server";

const TOOLS = ["GRAFANA", "ARGOCD", "TEMPORAL"] as const;
const LABELS: Record<(typeof TOOLS)[number], string> = { GRAFANA: "Grafana", ARGOCD: "Argo CD", TEMPORAL: "Temporal" };

export interface DevTool {
  name: string;
  url: string;
  username: string;
  password: string;
  note: string;
}

export async function GET(req: NextRequest): Promise<NextResponse> {
  return withServerRequestSpan(
    { method: req.method, path: "/dev-tools", headers: req.headers },
    () => {
      if (process.env.NODE_ENV === "production") {
        return new NextResponse(null, { status: 404 });
      }
      const tools: DevTool[] = TOOLS.map((id) => ({
        name: LABELS[id],
        url: process.env[`DEV_TOOL_${id}_URL`] ?? "",
        username: process.env[`DEV_TOOL_${id}_USER`] ?? "",
        password: process.env[`DEV_TOOL_${id}_PASSWORD`] ?? "",
        note: process.env[`DEV_TOOL_${id}_NOTE`] ?? "",
      })).filter((t) => t.url !== "");
      if (tools.length === 0) {
        return new NextResponse(null, { status: 404 });
      }
      return NextResponse.json({ tools }, { headers: { "Cache-Control": "no-store" } });
    },
  );
}
