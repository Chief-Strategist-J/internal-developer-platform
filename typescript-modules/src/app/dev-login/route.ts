import { NextResponse } from "next/server";

// Local development only: the bootstrap secret stays on this server and never reaches the browser.
export async function POST(): Promise<NextResponse> {
  const secret = process.env["DEV_BOOTSTRAP_SECRET"];
  if (!secret || process.env.NODE_ENV === "production") return new NextResponse(null, { status: 404 });
  const res = await fetch(`${process.env["BACKEND_URL"]}/api/v1/auth/token`, {
    method: "POST",
    headers: { "Content-Type": "application/json", "X-Bootstrap-Secret": secret },
    body: JSON.stringify({ subjectId: "local-dev", tenantId: process.env["DEV_TENANT_ID"] ?? "tenant-fintech", roles: ["PlatformAdmin"], ttlSeconds: 3600 })
  });
  return NextResponse.json(await res.json(), { status: res.status });
}
