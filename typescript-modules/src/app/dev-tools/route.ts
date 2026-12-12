import { NextResponse } from "next/server";

// Local development only: credentials come from this server's environment (scripts/run/portal-dev.sh) and are never bundled into the browser code.
const TOOLS = ["GRAFANA", "ARGOCD", "TEMPORAL"] as const;
const LABELS: Record<(typeof TOOLS)[number], string> = { GRAFANA: "Grafana", ARGOCD: "Argo CD", TEMPORAL: "Temporal" };

export interface DevTool { name: string; url: string; username: string; password: string; note: string }

export async function GET(): Promise<NextResponse> {
  if (process.env.NODE_ENV === "production") return new NextResponse(null, { status: 404 });
  const tools: DevTool[] = TOOLS.map((id) => ({
    name: LABELS[id],
    url: process.env[`DEV_TOOL_${id}_URL`] ?? "",
    username: process.env[`DEV_TOOL_${id}_USER`] ?? "",
    password: process.env[`DEV_TOOL_${id}_PASSWORD`] ?? "",
    note: process.env[`DEV_TOOL_${id}_NOTE`] ?? ""
  })).filter((t) => t.url !== "");
  if (tools.length === 0) return new NextResponse(null, { status: 404 });
  return NextResponse.json({ tools }, { headers: { "Cache-Control": "no-store" } });
}
