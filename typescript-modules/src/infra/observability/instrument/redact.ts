/**
 * OB-80 Layer-1 in-process redaction and truncation.
 * - Redacts secrets (bearer, JWT, private keys, GitHub/AWS/Slack/OpenAI tokens, SSN, cards).
 * - Redacts sensitive attribute keys (password, secret, token, api_key, cookie, authorization, etc.).
 * - Strips URL userinfo, query strings, and fragments.
 * - Enforces header allow-list.
 * - Handles data classes: public/internal truncated, personal omitted in browser or
 *   keyed HMAC-SHA256 on server ONLY when configured, secret never emitted.
 * - Tracks truncation via `snapshot.truncated`.
 * Browser-safe: zero Node built-in imports.
 */

import { ALLOWED_HEADERS, ATTRS, DEFAULTS } from "./constants";
import type { DataClass, SnapshotField, TelemetryAttributes, TelemetryAttrValue } from "./types";

const REDACTED = "[REDACTED]";
const REDACTED_SECRET = "[REDACTED_SECRET]";
const REDACTED_PERSONAL = "[REDACTED_PERSONAL]";

const SENSITIVE_KEY_RE =
  /(?:^|[_.\-\s])(password|passwd|pwd|secret|token|api[_-]?key|access[_-]?key|private[_-]?key|client[_-]?secret|cookie|set-cookie|authorization|proxy-authorization|session[_-]?id|credential|bearer|ssn|credit[_-]?card|card[_-]?number|cvv)(?:$|[_.\-\s])/i;

const URL_RE = /(https?:\/\/)(?:[^/\s"@?#]*@)?([^\s"'?#]*)(?:[?#][^\s"']*)?/gi;
const BEARER_RE = /\bBearer\s+[A-Za-z0-9._~+/=-]+/gi;
const JWT_RE = /\beyJ[A-Za-z0-9_-]{8,}\.eyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}/g;
const PRIVATE_KEY_RE = /-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----[\s\S]*?-----END [A-Z0-9 ]*PRIVATE KEY-----/g;
const GITHUB_TOKEN_RE = /\b(?:ghp|gho|ghu|ghs|ghr)_[A-Za-z0-9]{20,}\b/g;
const GITHUB_FINE_GRAINED_RE = /\bgithub_pat_[A-Za-z0-9_]{22,}\b/g;
const AWS_ACCESS_KEY_RE = /\b(?:AKIA|ASIA)[0-9A-Z]{16}\b/g;
const SLACK_TOKEN_RE = /\bxox[baprs]-[A-Za-z0-9-]{10,}\b/g;
const OPENAI_TOKEN_RE = /\bsk-(?:proj-)?[A-Za-z0-9_-]{20,}\b/g;
const SSN_RE = /\b\d{3}-\d{2}-\d{4}\b/g;
const CARD_RE = /\b(?:\d[ -]?){13,19}\b/g;

export type PersonalRedactorFn = (raw: string) => string | undefined;

let serverPersonalRedactor: PersonalRedactorFn | undefined;

/**
 * Registers the server-side keyed HMAC-SHA256 redactor for `DataClass: "personal"`.
 * Called only by `server.ts` when `OBS_PII_HMAC_KEY` is configured.
 * Browser runtime never registers this hook; personal values are always redacted.
 */
export function configurePersonalRedactor(fn: PersonalRedactorFn | undefined): void {
  serverPersonalRedactor = fn;
}

export function isSensitiveKey(key: string): boolean {
  return SENSITIVE_KEY_RE.test(key);
}

/**
 * Strips userinfo, query strings, and fragments from HTTP/HTTPS URLs.
 */
export function redactUrls(text: string): string {
  return text.replace(URL_RE, "$1$2");
}

function luhnCheck(digits: string): boolean {
  let sum = 0;
  let shouldDouble = false;
  for (let i = digits.length - 1; i >= 0; i--) {
    const ch = digits.charCodeAt(i) - 48;
    if (ch < 0 || ch > 9) {
      return false;
    }
    let d = ch;
    if (shouldDouble) {
      d *= 2;
      if (d > 9) {
        d -= 9;
      }
    }
    sum += d;
    shouldDouble = !shouldDouble;
  }
  return sum % 10 === 0;
}

/**
 * Redacts known secret patterns, tokens, credentials, PII patterns, and URL
 * query/fragment/userinfo from arbitrary strings.
 */
export function redactString(input: string, maxLen: number = DEFAULTS.MAX_ATTR_VALUE_LEN): { value: string; truncated: boolean } {
  let out = input;
  out = out.replace(PRIVATE_KEY_RE, "[REDACTED_PRIVATE_KEY]");
  out = out.replace(BEARER_RE, "Bearer [REDACTED]");
  out = out.replace(JWT_RE, "[REDACTED_JWT]");
  out = out.replace(GITHUB_FINE_GRAINED_RE, REDACTED_SECRET);
  out = out.replace(GITHUB_TOKEN_RE, REDACTED_SECRET);
  out = out.replace(AWS_ACCESS_KEY_RE, REDACTED_SECRET);
  out = out.replace(SLACK_TOKEN_RE, REDACTED_SECRET);
  out = out.replace(OPENAI_TOKEN_RE, REDACTED_SECRET);
  out = out.replace(SSN_RE, REDACTED_PERSONAL);
  out = out.replace(CARD_RE, (candidate) => {
    const digits = candidate.replace(/[ -]/g, "");
    if (digits.length >= 13 && digits.length <= 19 && luhnCheck(digits)) {
      return REDACTED_PERSONAL;
    }
    return candidate;
  });
  out = redactUrls(out);

  if (out.length > maxLen) {
    return {
      value: `${out.slice(0, maxLen)}...(truncated)`,
      truncated: true,
    };
  }
  return { value: out, truncated: false };
}

export function sanitizeHeaderMap(headers: Record<string, string | undefined>): Record<string, string> {
  const safe: Record<string, string> = {};
  for (const [key, value] of Object.entries(headers)) {
    if (value === undefined) {
      continue;
    }
    const lower = key.toLowerCase();
    if (!ALLOWED_HEADERS.has(lower)) {
      continue;
    }
    safe[lower] = redactString(value).value;
  }
  return safe;
}

export function redactSnapshotValue(
  value: unknown,
  dataClass: DataClass,
  maxLen: number = DEFAULTS.MAX_SNAPSHOT_VALUE_LEN,
): { value: string; include: boolean; truncated: boolean } {
  if (dataClass === "secret") {
    return { value: "", include: false, truncated: false };
  }
  let raw: string;
  if (typeof value === "string") {
    raw = value;
  } else {
    try {
      raw = JSON.stringify(value) ?? String(value);
    } catch {
      raw = String(value);
    }
  }
  if (dataClass === "personal") {
    if (serverPersonalRedactor) {
      const hashed = serverPersonalRedactor(raw);
      if (hashed) {
        return { value: hashed, include: true, truncated: false };
      }
    }
    return { value: REDACTED_PERSONAL, include: true, truncated: false };
  }
  const redacted = redactString(raw, maxLen);
  return { value: redacted.value, include: true, truncated: redacted.truncated };
}

export function redactSnapshotFields(
  fields: readonly SnapshotField[],
  maxLen: number = DEFAULTS.MAX_SNAPSHOT_VALUE_LEN,
  maxCount: number = DEFAULTS.MAX_ATTR_COUNT,
): TelemetryAttributes {
  const attrs: TelemetryAttributes = {};
  let truncated = false;
  let count = 0;

  for (const field of fields) {
    if (count >= maxCount) {
      truncated = true;
      break;
    }
    if (field.dataClass === "secret" || isSensitiveKey(field.key)) {
      continue;
    }
    const res = redactSnapshotValue(field.value, field.dataClass, maxLen);
    if (!res.include) {
      continue;
    }
    if (res.truncated) {
      truncated = true;
    }
    attrs[field.key] = res.value;
    count++;
  }

  if (truncated) {
    attrs[ATTRS.SNAPSHOT_TRUNCATED] = true;
  }
  return attrs;
}

export function redactAttributes(
  input: Record<string, unknown> | undefined,
  maxLen: number = DEFAULTS.MAX_ATTR_VALUE_LEN,
  maxCount: number = DEFAULTS.MAX_ATTR_COUNT,
): TelemetryAttributes {
  if (!input) {
    return {};
  }
  const attrs: TelemetryAttributes = {};
  let truncated = false;
  let count = 0;

  for (const [key, value] of Object.entries(input)) {
    if (value === undefined || value === null) {
      continue;
    }
    if (count >= maxCount) {
      truncated = true;
      break;
    }
    if (isSensitiveKey(key)) {
      attrs[key] = REDACTED;
      count++;
      continue;
    }
    if (typeof value === "string") {
      const res = redactString(value, maxLen);
      attrs[key] = res.value;
      if (res.truncated) {
        truncated = true;
      }
      count++;
      continue;
    }
    if (typeof value === "number" || typeof value === "boolean") {
      attrs[key] = value;
      count++;
      continue;
    }
    let serialized: string;
    try {
      serialized = JSON.stringify(value);
    } catch {
      serialized = String(value);
    }
    const res = redactString(serialized, maxLen);
    attrs[key] = res.value;
    if (res.truncated) {
      truncated = true;
    }
    count++;
  }

  if (truncated) {
    attrs[ATTRS.SNAPSHOT_TRUNCATED] = true;
  }
  return attrs;
}

export function redactOtlpJsonValue(value: unknown, key = "", depth = 0): unknown {
  if (depth > 16 || value === null || value === undefined) {
    return value;
  }
  if (key && isSensitiveKey(key)) {
    return REDACTED;
  }
  if (typeof value === "string") {
    // Trace ids and nanosecond times can look like card numbers; redacting one makes the collector reject the batch.
    if (/^(traceId|spanId|parentSpanId)$|UnixNano$/.test(key) && /^[0-9a-f]+$/i.test(value)) return value;
    return redactString(value).value;
  }
  if (typeof value === "number" || typeof value === "boolean") {
    return value;
  }
  if (Array.isArray(value)) {
    return value.map((item) => {
      if (
        item &&
        typeof item === "object" &&
        "key" in item &&
        typeof (item as { key?: unknown }).key === "string" &&
        "value" in item
      ) {
        const entry = item as { key: string; value: unknown };
        if (isSensitiveKey(entry.key)) {
          return { key: entry.key, value: { stringValue: REDACTED } };
        }
        return {
          key: entry.key,
          value: redactOtlpJsonValue(entry.value, entry.key, depth + 1),
        };
      }
      return redactOtlpJsonValue(item, "", depth + 1);
    });
  }
  if (typeof value === "object") {
    const out: Record<string, unknown> = {};
    for (const [k, v] of Object.entries(value as Record<string, unknown>)) {
      if (k === "stringValue" && typeof v === "string") {
        out[k] = key && isSensitiveKey(key) ? REDACTED : redactString(v).value;
      } else {
        out[k] = redactOtlpJsonValue(v, k, depth + 1);
      }
    }
    return out;
  }
  return value;
}

export function sanitizeAttributeValue(value: TelemetryAttrValue): TelemetryAttrValue {
  if (typeof value === "string") {
    return redactString(value).value;
  }
  return value;
}
