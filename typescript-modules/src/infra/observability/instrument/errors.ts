/**
 * Stack-capturing errors, record-once-at-origin tracking, and SHA-256
 * fingerprinting (OB-30..OB-37, H-30, IV.6).
 * Fingerprint matches Go `src/infra/observability/errorcapture.go`:
 * lowercase hex of `sha256("${kind}|${function}|${line}")`.
 * Browser-safe: pure-JS FIPS 180-4 SHA-256 with zero Node built-in imports.
 */

import { extractLocationFromStack, sanitizeStackPaths } from "./location";
import { redactUrls } from "./redact";
import type { CodeLocation, ErrorKind, LogLevel } from "./types";

const SHA256_K = new Uint32Array([
  0x428a2f98, 0x71374491, 0xb5c0fbcf, 0xe9b5dba5, 0x3956c25b, 0x59f111f1, 0x923f82a4, 0xab1c5ed5,
  0xd807aa98, 0x12835b01, 0x243185be, 0x550c7dc3, 0x72be5d74, 0x80deb1fe, 0x9bdc06a7, 0xc19bf174,
  0xe49b69c1, 0xefbe4786, 0x0fc19dc6, 0x240ca1cc, 0x2de92c6f, 0x4a7484aa, 0x5cb0a9dc, 0x76f988da,
  0x983e5152, 0xa831c66d, 0xb00327c8, 0xbf597fc7, 0xc6e00bf3, 0xd5a79147, 0x06ca6351, 0x14292967,
  0x27b70a85, 0x2e1b2138, 0x4d2c6dfc, 0x53380d13, 0x650a7354, 0x766a0abb, 0x81c2c92e, 0x92722c85,
  0xa2bfe8a1, 0xa81a664b, 0xc24b8b70, 0xc76c51a3, 0xd192e819, 0xd6990624, 0xf40e3585, 0x106aa070,
  0x19a4c116, 0x1e376c08, 0x2748774c, 0x34b0bcb5, 0x391c0cb3, 0x4ed8aa4a, 0x5b9cca4f, 0x682e6ff3,
  0x748f82ee, 0x78a5636f, 0x84c87814, 0x8cc70208, 0x90befffa, 0xa4506ceb, 0xbef9a3f7, 0xc67178f2,
]);

function rotr(value: number, bits: number): number {
  return ((value >>> bits) | (value << (32 - bits))) >>> 0;
}

function encodeUtf8(input: string): Uint8Array {
  if (typeof TextEncoder !== "undefined") {
    return new TextEncoder().encode(input);
  }
  const bytes: number[] = [];
  for (let i = 0; i < input.length; i++) {
    let code = input.charCodeAt(i);
    if (code < 0x80) {
      bytes.push(code);
    } else if (code < 0x800) {
      bytes.push(0xc0 | (code >> 6), 0x80 | (code & 0x3f));
    } else if (code < 0xd800 || code >= 0xe000) {
      bytes.push(0xe0 | (code >> 12), 0x80 | ((code >> 6) & 0x3f), 0x80 | (code & 0x3f));
    } else {
      i++;
      const next = input.charCodeAt(i);
      code = 0x10000 + (((code & 0x3ff) << 10) | (next & 0x3ff));
      bytes.push(
        0xf0 | (code >> 18),
        0x80 | ((code >> 12) & 0x3f),
        0x80 | ((code >> 6) & 0x3f),
        0x80 | (code & 0x3f),
      );
    }
  }
  return Uint8Array.from(bytes);
}

/**
 * Pure-JS synchronous SHA-256 hex digest (FIPS 180-4) ensuring identical
 * error fingerprints across Node.js and browser runtimes.
 */
export function sha256Hex(input: string): string {
  const bytes = encodeUtf8(input);
  const bitLen = bytes.length * 8;
  const paddedLen = Math.ceil((bytes.length + 9) / 64) * 64;
  const padded = new Uint8Array(paddedLen);
  padded.set(bytes);
  padded[bytes.length] = 0x80;

  const highBits = Math.floor(bitLen / 0x100000000);
  const lowBits = bitLen >>> 0;
  const view = new DataView(padded.buffer);
  view.setUint32(paddedLen - 8, highBits, false);
  view.setUint32(paddedLen - 4, lowBits, false);

  let h0 = 0x6a09e667;
  let h1 = 0xbb67ae85;
  let h2 = 0x3c6ef372;
  let h3 = 0xa54ff53a;
  let h4 = 0x510e527f;
  let h5 = 0x9b05688c;
  let h6 = 0x1f83d9ab;
  let h7 = 0x5be0cd19;

  const w = new Uint32Array(64);
  for (let offset = 0; offset < paddedLen; offset += 64) {
    for (let i = 0; i < 16; i++) {
      w[i] = view.getUint32(offset + i * 4, false);
    }
    for (let i = 16; i < 64; i++) {
      const w15 = w[i - 15] ?? 0;
      const w2 = w[i - 2] ?? 0;
      const w16 = w[i - 16] ?? 0;
      const w7 = w[i - 7] ?? 0;
      const s0 = (rotr(w15, 7) ^ rotr(w15, 18) ^ (w15 >>> 3)) >>> 0;
      const s1 = (rotr(w2, 17) ^ rotr(w2, 19) ^ (w2 >>> 10)) >>> 0;
      w[i] = (w16 + s0 + w7 + s1) >>> 0;
    }

    let a = h0;
    let b = h1;
    let c = h2;
    let d = h3;
    let e = h4;
    let f = h5;
    let g = h6;
    let h = h7;

    for (let i = 0; i < 64; i++) {
      const S1 = (rotr(e, 6) ^ rotr(e, 11) ^ rotr(e, 25)) >>> 0;
      const ch = ((e & f) ^ (~e & g)) >>> 0;
      const ki = SHA256_K[i] ?? 0;
      const wi = w[i] ?? 0;
      const temp1 = (h + S1 + ch + ki + wi) >>> 0;
      const S0 = (rotr(a, 2) ^ rotr(a, 13) ^ rotr(a, 22)) >>> 0;
      const maj = ((a & b) ^ (a & c) ^ (b & c)) >>> 0;
      const temp2 = (S0 + maj) >>> 0;

      h = g;
      g = f;
      f = e;
      e = (d + temp1) >>> 0;
      d = c;
      c = b;
      b = a;
      a = (temp1 + temp2) >>> 0;
    }

    h0 = (h0 + a) >>> 0;
    h1 = (h1 + b) >>> 0;
    h2 = (h2 + c) >>> 0;
    h3 = (h3 + d) >>> 0;
    h4 = (h4 + e) >>> 0;
    h5 = (h5 + f) >>> 0;
    h6 = (h6 + g) >>> 0;
    h7 = (h7 + h) >>> 0;
  }

  return [h0, h1, h2, h3, h4, h5, h6, h7]
    .map((word) => word.toString(16).padStart(8, "0"))
    .join("");
}

/**
 * Computes the canonical error fingerprint matching Go `errorcapture.go`:
 * `sha256("${kind}|${fn}|${line}")` as lowercase hex.
 */
export function computeFingerprint(kind: ErrorKind, fn: string, line: number): string {
  return sha256Hex(`${kind}|${fn}|${line}`);
}

const VALID_ERROR_KINDS: ReadonlySet<ErrorKind> = new Set<ErrorKind>([
  "validation",
  "rejected",
  "denied",
  "not_found",
  "conflict",
  "throttled",
  "unavailable",
  "credential",
  "unknown",
  "internal",
  "invalid",
]);

export function normalizeErrorKind(raw: string | undefined | null): ErrorKind {
  if (!raw) {
    return "internal";
  }
  const lower = raw.trim().toLowerCase() as ErrorKind;
  return VALID_ERROR_KINDS.has(lower) ? lower : "unknown";
}

/**
 * Maps HTTP status codes to OB ErrorKind (matches Go `kindForStatus` in `errorcapture.go`).
 */
export function kindForHttpStatus(status: number): ErrorKind {
  switch (status) {
    case 400:
      return "validation";
    case 401:
    case 403:
      return "denied";
    case 404:
      return "not_found";
    case 409:
    case 412:
      return "conflict";
    case 429:
      return "throttled";
    case 502:
    case 503:
    case 504:
      return "unavailable";
    default:
      if (status >= 400 && status < 500) {
        return "rejected";
      }
      return "internal";
  }
}

/**
 * Maps ErrorKind to OB-60 log level.
 */
export function logLevelForErrorKind(kind: ErrorKind): LogLevel {
  switch (kind) {
    case "validation":
    case "rejected":
    case "denied":
    case "not_found":
    case "conflict":
    case "throttled":
    case "invalid":
      return "WARN";
    default:
      return "ERROR";
  }
}

export class OriginError extends Error {
  public readonly errorKind: ErrorKind;
  public readonly codeLocation: CodeLocation;
  public readonly fingerprint: string;
  public readonly details?: Record<string, unknown>;
  public originSpanId?: string;
  public readonly sanitizedStack: string;

  constructor(params: {
    errorKind: ErrorKind;
    message: string;
    cause?: unknown;
    codeLocation?: CodeLocation;
    details?: Record<string, unknown>;
    originStack?: string;
    originSpanId?: string;
  }) {
    const safeMessage = redactUrls(params.message);
    super(safeMessage, params.cause !== undefined ? { cause: params.cause } : undefined);
    this.name = "OriginError";
    this.errorKind = params.errorKind;
    this.details = params.details;
    this.originSpanId = params.originSpanId;

    const rawStack =
      params.originStack ??
      (params.cause instanceof Error && params.cause.stack ? params.cause.stack : this.stack);
    this.sanitizedStack = sanitizeStackPaths(rawStack);
    this.codeLocation = params.codeLocation ?? extractLocationFromStack(rawStack, 0) ?? {};

    this.fingerprint = computeFingerprint(
      this.errorKind,
      this.codeLocation.function ?? "",
      this.codeLocation.line ?? 0,
    );
  }
}

const recordedOriginSpans = new WeakMap<object, string>();

export function markErrorRecorded(err: unknown, spanId: string): string {
  if (!spanId) {
    return "";
  }
  if (err instanceof OriginError) {
    if (err.originSpanId) {
      return err.originSpanId;
    }
    err.originSpanId = spanId;
    recordedOriginSpans.set(err, spanId);
    return spanId;
  }
  if (err !== null && (typeof err === "object" || typeof err === "function")) {
    const existing = recordedOriginSpans.get(err);
    if (existing) {
      return existing;
    }
    recordedOriginSpans.set(err, spanId);
    return spanId;
  }
  return spanId;
}

export function getRecordedOriginSpanId(err: unknown): string | undefined {
  if (err instanceof OriginError && err.originSpanId) {
    return err.originSpanId;
  }
  if (err !== null && (typeof err === "object" || typeof err === "function")) {
    return recordedOriginSpans.get(err);
  }
  return undefined;
}

/**
 * Constructs a new `OriginError` capturing caller location, stack, cause, and fingerprint.
 */
export function newError(
  type: ErrorKind,
  message: string,
  cause?: unknown,
  details?: Record<string, unknown>,
): OriginError {
  const capture = new Error(message);
  const location = extractLocationFromStack(capture.stack, 0);
  const err = new OriginError({
    errorKind: type,
    message,
    cause,
    codeLocation: location,
    details,
    originStack: capture.stack,
  });
  return err;
}

/**
 * Wraps an unknown external error into an `OriginError` without overwriting
 * an existing `OriginError`'s origin stack, cause, or recorded span ID.
 */
export function fromExternal(
  err: unknown,
  fallbackType: ErrorKind = "unknown",
  message?: string,
): OriginError {
  if (err instanceof OriginError) {
    return err;
  }
  const existingOrigin = getRecordedOriginSpanId(err);
  if (err instanceof Error) {
    const resolvedMessage = message ? `${message}: ${err.message}` : err.message;
    const rawStack = err.stack ?? new Error(resolvedMessage).stack;
    const location = extractLocationFromStack(rawStack, 0);
    const wrapped = new OriginError({
      errorKind: fallbackType,
      message: resolvedMessage,
      cause: err,
      codeLocation: location,
      originStack: rawStack,
      originSpanId: existingOrigin,
    });
    if (existingOrigin) {
      recordedOriginSpans.set(wrapped, existingOrigin);
    }
    return wrapped;
  }
  const text = message ?? String(err);
  const capture = new Error(text);
  const wrapped = new OriginError({
    errorKind: fallbackType,
    message: text,
    cause: err,
    codeLocation: extractLocationFromStack(capture.stack, 0),
    originStack: capture.stack,
    originSpanId: existingOrigin,
  });
  if (existingOrigin) {
    recordedOriginSpans.set(wrapped, existingOrigin);
  }
  return wrapped;
}

export function errorKindOf(err: unknown): ErrorKind {
  if (err instanceof OriginError) {
    return err.errorKind;
  }
  return "internal";
}

export function errorFingerprintOf(err: unknown): string {
  if (err instanceof OriginError) {
    return err.fingerprint;
  }
  const origin = fromExternal(err, "internal");
  return origin.fingerprint;
}
