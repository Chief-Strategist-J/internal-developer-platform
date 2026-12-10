import { readFile } from "node:fs/promises";
import path from "node:path";
import { NextRequest, NextResponse } from "next/server";

const DOCS = ["diagrams", "failure-cases", "adr", "business-logic"];

// shortcut: reads ../docs from the source tree, copy docs into the image before shipping the standalone build.
export async function GET(req: NextRequest): Promise<NextResponse> {
  const feature = req.nextUrl.searchParams.get("feature") ?? "";
  const doc = req.nextUrl.searchParams.get("doc") ?? "";
  if (!/^[a-z-]+$/.test(feature) || !DOCS.includes(doc)) return new NextResponse(null, { status: 400 });
  try {
    return new NextResponse(await readFile(path.join(process.cwd(), "..", "docs", "features", feature, `${doc}.md`), "utf-8"));
  } catch {
    return new NextResponse(null, { status: 404 });
  }
}
