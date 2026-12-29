/**
 * W3C Trace Context Level 1 parser/formatter, ID generators, and low-cardinality
 * route template normalizer (OB-10).
 * Browser-safe: uses Web Crypto (`globalThis.crypto.getRandomValues`) strictly.
 */

import type { ParsedTraceparent } from "./types";

const TRACE_ID_RE = /^[0-9a-f]{32}$/;
const SPAN_ID_RE = /^[0-9a-f]{16}$/;
const ALL_ZERO_TRACE_ID = "00000000000000000000000000000000";
const ALL_ZERO_SPAN_ID = "0000000000000000";
const TRACEPARENT_RE = /^([0-9a-f]{2})-([0-9a-f]{32})-([0-9a-f]{16})-([0-9a-f]{2})$/;

const UUID_SEGMENT_RE = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const HEX_ID_SEGMENT_RE = /^[0-9a-f]{16,}$/i;
const NUMERIC_SEGMENT_RE = /^\d+$/;
const ULID_SEGMENT_RE = /^[0-9A-HJKMNP-TV-Z]{26}$/;
const OPAQUE_TOKEN_RE = /^(?:[a-zA-Z0-9_-]{24,})$/;

function randomBytes(length: number): Uint8Array {
  const cryptoObj = globalThis.crypto;
  if (!cryptoObj || typeof cryptoObj.getRandomValues !== "function") {
    throw new Error("CSPRNG unavailable: globalThis.crypto.getRandomValues is required for W3C trace IDs");
  }
  const bytes = new Uint8Array(length);
  cryptoObj.getRandomValues(bytes);
  return bytes;
}

function bytesToHex(bytes: Uint8Array): string {
  let out = "";
  for (let i = 0; i < bytes.length; i++) {
    const byte = bytes[i] ?? 0;
    out += byte.toString(16).padStart(2, "0");
  }
  return out;
}

export function isValidTraceId(traceId: string | undefined | null): traceId is string {
  if (!traceId) {
    return false;
  }
  const normalized = traceId.trim().toLowerCase();
  return normalized !== ALL_ZERO_TRACE_ID && TRACE_ID_RE.test(normalized);
}

export function isValidSpanId(spanId: string | undefined | null): spanId is string {
  if (!spanId) {
    return false;
  }
  const normalized = spanId.trim().toLowerCase();
  return normalized !== ALL_ZERO_SPAN_ID && SPAN_ID_RE.test(normalized);
}

export function generateTraceId(): string {
  for (let attempt = 0; attempt < 8; attempt++) {
    const hex = bytesToHex(randomBytes(16));
    if (isValidTraceId(hex)) {
      return hex;
    }
  }
  throw new Error("Failed to generate a non-zero W3C trace ID");
}

export function generateSpanId(): string {
  for (let attempt = 0; attempt < 8; attempt++) {
    const hex = bytesToHex(randomBytes(8));
    if (isValidSpanId(hex)) {
      return hex;
    }
  }
  throw new Error("Failed to generate a non-zero W3C span ID");
}

export function parseTraceparent(header: string | undefined | null): ParsedTraceparent | null {
  if (!header) {
    return null;
  }
  const trimmed = header.trim().toLowerCase();
  const match = TRACEPARENT_RE.exec(trimmed);
  if (!match) {
    return null;
  }
  const version = match[1];
  const traceId = match[2];
  const spanId = match[3];
  const flagsHex = match[4];
  if (!version || !traceId || !spanId || !flagsHex) {
    return null;
  }
  if (version === "ff") {
    return null;
  }
  if (!isValidTraceId(traceId) || !isValidSpanId(spanId)) {
    return null;
  }
  const traceFlags = Number.parseInt(flagsHex, 16);
  if (!Number.isFinite(traceFlags)) {
    return null;
  }
  return {
    version,
    traceId,
    spanId,
    traceFlags,
    sampled: (traceFlags & 0x01) === 0x01,
  };
}

export function formatTraceparent(
  traceId: string,
  spanId: string,
  traceFlags = 1,
): string {
  const normalizedTrace = traceId.trim().toLowerCase();
  const normalizedSpan = spanId.trim().toLowerCase();
  if (!isValidTraceId(normalizedTrace) || !isValidSpanId(normalizedSpan)) {
    return "";
  }
  const flags = (traceFlags & 0xff).toString(16).padStart(2, "0");
  return `00-${normalizedTrace}-${normalizedSpan}-${flags}`;
}

/**
 * Normalizes a URL or path into a low-cardinality route template (OB-10).
 * Strips scheme/origin/userinfo, query strings, fragments, UUIDs, numeric IDs,
 * long hex IDs, ULIDs, and opaque tokens.
 */
export function normalizeRouteTemplate(rawPath: string | undefined | null): string {
  if (!rawPath) {
    return "/";
  }
  let path = rawPath.trim();
  const schemeIdx = path.indexOf("://");
  if (schemeIdx >= 0) {
    const afterScheme = path.slice(schemeIdx + 3);
    const firstSlash = afterScheme.indexOf("/");
    path = firstSlash >= 0 ? afterScheme.slice(firstSlash) : "/";
  }
  const hashIdx = path.indexOf("#");
  if (hashIdx >= 0) {
    path = path.slice(0, hashIdx);
  }
  const queryIdx = path.indexOf("?");
  if (queryIdx >= 0) {
    path = path.slice(0, queryIdx);
  }
  if (!path.startsWith("/")) {
    path = `/${path}`;
  }

  const segments = path.split("/");
  const normalized: string[] = [];
  for (let i = 0; i < segments.length; i++) {
    const seg = segments[i];
    if (seg === undefined || seg === "") {
      continue;
    }
    if (
      NUMERIC_SEGMENT_RE.test(seg) ||
      UUID_SEGMENT_RE.test(seg) ||
      HEX_ID_SEGMENT_RE.test(seg) ||
      ULID_SEGMENT_RE.test(seg)
    ) {
      normalized.push(":id");
      continue;
    }
    if (OPAQUE_TOKEN_RE.test(seg) && /\d/.test(seg)) {
      normalized.push(":id");
      continue;
    }
    normalized.push(seg);
  }
  return normalized.length === 0 ? "/" : `/${normalized.join("/")}`;
}

/**
 * Returns true if the URL/path targets one of the telemetry relay endpoints.
 * Used to guarantee we never recursively trace or log telemetry export traffic.
 */
function extractPathname(value: string): string {
  let pathname = value.trim();
  const schemeIdx = pathname.indexOf("://");
  if (schemeIdx >= 0) {
    const afterScheme = pathname.slice(schemeIdx + 3);
    const slashIdx = afterScheme.indexOf("/");
    pathname = slashIdx >= 0 ? afterScheme.slice(slashIdx) : "/";
  }
  const queryIdx = pathname.indexOf("?");
  if (queryIdx >= 0) {
    pathname = pathname.slice(0, queryIdx);
  }
  const hashIdx = pathname.indexOf("#");
  if (hashIdx >= 0) {
    pathname = pathname.slice(0, hashIdx);
  }
  return pathname;
}

export function isTelemetryRelayPath(
  input: string,
  traceRelayPath = "/telemetry/v1/traces",
  logRelayPath = "/telemetry/v1/logs",
): boolean {
  const pathname = extractPathname(input);
  const tracePath = extractPathname(traceRelayPath);
  const logPath = extractPathname(logRelayPath);
  return (
    pathname === tracePath ||
    pathname.startsWith(`${tracePath}/`) ||
    pathname === logPath ||
    pathname.startsWith(`${logPath}/`)
  );
}
