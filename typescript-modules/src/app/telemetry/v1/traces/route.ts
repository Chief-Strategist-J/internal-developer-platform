/**
 * Role: Same-origin OTLP/HTTP JSON relay route for browser trace batches.
 * Blueprint: IF-02 / OB-73 / OB-80 (enforces same-origin, content-type, and streaming byte cap before forwarding).
 * Invariants: POST only; never recursively traced or logged; `cache-control: no-store`; reads config via `infra/observability/instrument/constants`.
 */

import { NextResponse, type NextRequest } from "next/server";
import { NO_STORE, publicOrigin } from "../../../auth/oidc";
import { loadTelemetryConfig } from "../../../../infra/observability/instrument/constants";
import { forwardOtlpPayload } from "../../../../infra/observability/instrument/server";

export const dynamic = "force-dynamic";

async function readBodyWithinLimit(
  req: NextRequest,
  maxBytes: number,
): Promise<{ ok: true; body: string } | { ok: false; status: 400 | 413; reason: string }> {
  const contentLengthRaw = req.headers.get("content-length");
  if (contentLengthRaw !== null) {
    const contentLength = Number.parseInt(contentLengthRaw, 10);
    if (Number.isFinite(contentLength) && contentLength > maxBytes) {
      return { ok: false, status: 413, reason: "payload_too_large" };
    }
  }

  if (!req.body) {
    return { ok: false, status: 400, reason: "empty_body" };
  }

  const reader = req.body.getReader();
  const chunks: Uint8Array[] = [];
  let totalBytes = 0;

  try {
    while (true) {
      const { done, value } = await reader.read();
      if (done) {
        break;
      }
      totalBytes += value.byteLength;
      if (totalBytes > maxBytes) {
        await reader.cancel("payload_too_large");
        return { ok: false, status: 413, reason: "payload_too_large" };
      }
      chunks.push(value);
    }
  } finally {
    reader.releaseLock();
  }

  const merged = new Uint8Array(totalBytes);
  let offset = 0;
  for (const chunk of chunks) {
    merged.set(chunk, offset);
    offset += chunk.byteLength;
  }

  return { ok: true, body: new TextDecoder("utf-8").decode(merged) };
}

function isSameOriginRequest(req: NextRequest): boolean {
  const secFetchSite = req.headers.get("sec-fetch-site");
  if (secFetchSite === "cross-site") {
    return false;
  }
  const originHeader = req.headers.get("origin");
  if (originHeader === null) {
    return true;
  }
  return originHeader === publicOrigin(req).origin;
}

export async function POST(req: NextRequest): Promise<NextResponse> {
  if (!isSameOriginRequest(req)) {
    return NextResponse.json(
      { accepted: false, dropped: true, reason: "cross_origin_rejected" },
      { status: 403, headers: NO_STORE },
    );
  }

  const mediaType = (req.headers.get("content-type") ?? "").split(";")[0]?.trim().toLowerCase() ?? "";
  if (mediaType !== "application/json") {
    return NextResponse.json(
      { accepted: false, dropped: true, reason: "unsupported_media_type" },
      { status: 415, headers: NO_STORE },
    );
  }

  const readResult = await readBodyWithinLimit(req, loadTelemetryConfig().maxRelayBytes);
  if (!readResult.ok) {
    return NextResponse.json(
      { accepted: false, dropped: true, reason: readResult.reason },
      { status: readResult.status, headers: NO_STORE },
    );
  }

  const result = await forwardOtlpPayload("traces", readResult.body);
  return NextResponse.json(
    {
      accepted: result.forwarded,
      dropped: result.dropped,
      ...(result.reason ? { reason: result.reason } : {}),
    },
    { status: result.status, headers: NO_STORE },
  );
}
