import { NextResponse, type NextRequest } from "next/server";
import { NO_STORE, TOKEN_COOKIE } from "../oidc";

// Hands the token to the page once, in the shape nextSession reads.
export async function POST(req: NextRequest): Promise<NextResponse> {
  const accessToken = req.cookies.get(TOKEN_COOKIE)?.value;
  if (!accessToken) return new NextResponse(null, { status: 404, headers: NO_STORE });
  const res = NextResponse.json({ data: { accessToken } }, { headers: NO_STORE });
  res.cookies.set(TOKEN_COOKIE, "", { path: "/auth", maxAge: 0 });
  return res;
}
