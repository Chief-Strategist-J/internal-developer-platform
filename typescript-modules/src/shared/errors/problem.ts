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
  readonly retryable?: boolean;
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
  const retryable = record?.["retryable"];
  return {
    ...(title ? { title } : {}),
    detail,
    status: readOptionalNumber(record?.["status"]) ?? status,
    ...(code ? { code } : {}),
    ...(traceId ? { traceId } : {}),
    ...(requestId ? { requestId } : {}),
    ...(typeof retryable === "boolean" ? { retryable } : {}),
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

/** An adapter failure that keeps the problem details (title, code, traceId, retryable) beside its message. */
export function httpError(status: number, payload: unknown, message: string): Error & { status: number; problem: ProblemDetails } {
  return Object.assign(new Error(message), { status, problem: parseProblemPayload(status, payload, message) });
}

const SECRET = /(bearer\s+|(?:password|secret|token|api[_-]?key|credential)["']?\s*[:=]\s*["']?)[^\s"',;}]+|eyJ[\w-]+\.[\w-]+\.[\w-]+/gi;
const NETWORK = /failed to fetch|fetch failed|networkerror|load failed/i;

const GUIDANCE: Readonly<Record<number, readonly [title: string, todo: string]>> = {
  400: ["Request not accepted", "Correct the values and send again."],
  401: ["Sign-in needed", "Sign in again."],
  403: ["Not allowed", "Ask your administrator for the role this needs."],
  404: ["Not found", "Check the ID, or refresh the list."],
  409: ["Change refused", "Finish the step named above, or refresh and check the current state before trying again."],
  422: ["Request not accepted", "Correct the values and send again."],
  429: ["Too many requests", "Wait a moment, then try again."]
};
const SERVER_GUIDANCE = ["The server could not complete this", "Try again in a few minutes. If it repeats, give the trace ID to the platform owner."] as const;

/** What failed, why and what to do, safe to show: no raw server output and no secrets. */
export function explainProblem(problem: ProblemDetails): { title: string; detail: string; todo?: string } {
  if (NETWORK.test(problem.detail)) {
    return { title: "The server could not be reached", detail: "The portal got no answer.", todo: "Check your connection and that the platform is running, then try again." };
  }
  const { status } = problem;
  const guidance = status === undefined ? undefined : GUIDANCE[status] ?? (status >= 500 ? SERVER_GUIDANCE : undefined);
  const raw = status === 500 || problem.code === "INTERNAL_ERROR" || /^\s*[<{[]/.test(problem.detail);
  return {
    title: problem.title ?? guidance?.[0] ?? "Something went wrong",
    detail: raw ? "The server hit an unexpected error." : problem.detail.replace(SECRET, "$1[hidden]"),
    ...(guidance ? { todo: guidance[1] } : {})
  };
}

const RETRY_STATUS: ReadonlySet<number> = new Set([429, 503, 504]);

/** The server's `retryable` wins; without it only a lost connection or a busy server is worth another try. */
export const canRetry = (problem: ProblemDetails) => problem.retryable ?? (problem.status === undefined || RETRY_STATUS.has(problem.status));

/** Problem details of anything thrown, keeping whatever the adapter kept. */
export function problemFrom(error: unknown): ProblemDetails {
  const e = (error ?? {}) as Partial<ProblemDetails> & { problem?: ProblemDetails; message?: string };
  if (e.problem) return e.problem;
  return {
    detail: e.message ?? String(error),
    ...(e.status ? { status: e.status } : {}),
    ...(e.code ? { code: e.code } : {}),
    ...(e.traceId ? { traceId: e.traceId } : {}),
    ...(e.retryable === undefined ? {} : { retryable: e.retryable })
  };
}
