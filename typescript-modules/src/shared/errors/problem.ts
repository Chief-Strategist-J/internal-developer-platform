/**
 * Pure normalization, trace extraction, and human-readable label formatting
 * for HTTP problem responses and adapter error messages.
 */

export interface ProblemDetails {
  readonly title?: string;
  readonly detail: string;
  readonly status?: number;
  readonly code?: string;
  readonly traceId?: string;
  readonly requestId?: string;
  readonly unauthenticated?: boolean;
}

export interface ParsedErrorMessage {
  readonly message: string;
  readonly status?: number;
  readonly code?: string;
  readonly traceId?: string;
  readonly requestId?: string;
}

const UPPERCASE_ACRONYMS = /\b(id|url|uri|mfa|cpu|dr|rto|rpo|tls|kms|api|jwks|oidc|ci|http|etag|sha)\b/g;

function readNonEmptyString(value: unknown): string | undefined {
  if (typeof value !== "string") return undefined;
  const trimmed = value.trim();
  return trimmed.length > 0 ? trimmed : undefined;
}

function readOptionalNumber(value: unknown): number | undefined {
  return typeof value === "number" && Number.isFinite(value) ? value : undefined;
}

export function formatProblemCode(code: string): string {
  const cleaned = code.trim().replace(/^SCI_/i, "");
  if (!cleaned) return "";
  const words = cleaned
    .replace(/[_-]+/g, " ")
    .replace(/\s+/g, " ")
    .toLowerCase()
    .replace(UPPERCASE_ACRONYMS, (token) => token.toUpperCase());
  return words.charAt(0).toUpperCase() + words.slice(1);
}

/** Maps Problem Details errors[] to { field: detail }, keyed by the first pointer segment. */
export function fieldErrorsOf(payload: unknown): Record<string, string> {
  const errors = (payload as { errors?: unknown } | null)?.errors;
  const fields: Record<string, string> = {};
  for (const item of Array.isArray(errors) ? errors : []) {
    const { pointer, detail } = (item ?? {}) as { pointer?: unknown; detail?: unknown };
    const name = typeof pointer === "string" ? pointer.replace(/^#?\/((query|path)\/)?/, "").split("/")[0] : "";
    if (name && typeof detail === "string") fields[name] ??= detail;
  }
  return fields;
}

/** A failed request that knows which fields were refused. */
export class FieldProblem extends Error {
  constructor(message: string, readonly fields: Record<string, string>) {
    super(message);
  }
}

export function parseProblemPayload(
  status: number,
  payload: unknown,
  fallbackDetail: string
): ProblemDetails {
  const record =
    typeof payload === "object" && payload !== null && !Array.isArray(payload)
      ? (payload as Record<string, unknown>)
      : null;
  const title = readNonEmptyString(record?.["title"]);
  const detail = readNonEmptyString(record?.["detail"]) ?? fallbackDetail;
  const code = readNonEmptyString(record?.["code"]);
  const traceId = readNonEmptyString(record?.["traceId"]);
  const requestId = readNonEmptyString(record?.["requestId"]);
  return {
    ...(title ? { title } : {}),
    detail,
    status: readOptionalNumber(record?.["status"]) ?? status,
    ...(code ? { code } : {}),
    ...(traceId ? { traceId } : {}),
    ...(requestId ? { requestId } : {}),
    unauthenticated: status === 401
  };
}

export function parseErrorMessage(raw: string): ParsedErrorMessage {
  const trimmed = raw.trim();
  const structuredMatch = /^(.*?)\s*\((HTTP\s+\d+(?:\s*·\s*[^)]+)?)\)\s*$/.exec(trimmed);
  if (structuredMatch) {
    const baseMessage = structuredMatch[1]?.trim() || trimmed;
    const segments = (structuredMatch[2] ?? "").split("·").map((s) => s.trim());
    let status: number | undefined;
    let code: string | undefined;
    let traceId: string | undefined;
    let requestId: string | undefined;
    for (const seg of segments) {
      const httpMatch = /^HTTP\s+(\d+)$/i.exec(seg);
      if (httpMatch) {
        status = Number(httpMatch[1]);
        continue;
      }
      const codeMatch = /^Code:\s*(.+)$/i.exec(seg);
      if (codeMatch) {
        code = codeMatch[1]?.trim();
        continue;
      }
      const traceMatch = /^Trace(?:\s+identifier)?:\s*(.+)$/i.exec(seg);
      if (traceMatch) {
        traceId = traceMatch[1]?.trim();
        continue;
      }
      const reqMatch = /^Request(?:\s+identifier)?:\s*(.+)$/i.exec(seg);
      if (reqMatch) {
        requestId = reqMatch[1]?.trim();
      }
    }
    return {
      message: baseMessage,
      ...(status !== undefined ? { status } : {}),
      ...(code ? { code } : {}),
      ...(traceId ? { traceId } : {}),
      ...(requestId ? { requestId } : {})
    };
  }
  const traceMatch = /^(.*?)\s*\(trace\s+([^\s)]+)\)\s*$/i.exec(trimmed);
  if (traceMatch) {
    return {
      message: traceMatch[1]?.trim() || trimmed,
      traceId: traceMatch[2]?.trim()
    };
  }
  return { message: trimmed };
}
