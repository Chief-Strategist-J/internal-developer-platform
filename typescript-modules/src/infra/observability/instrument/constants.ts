/**
 * Observability constants, env key names, header allow-lists, and config loader.
 * Contract-sourced defaults are documented inline; deployment URLs, ports, and
 * secrets are never hardcoded and are read solely from environment variables.
 * Browser-safe: guards `process` access.
 */

import type { DebugDepth, TelemetryConfig } from "./types";

export const ENV_KEYS = {
  OTEL_SERVICE_NAME: "OTEL_SERVICE_NAME",
  OTEL_EXPORTER_OTLP_ENDPOINT: "OTEL_EXPORTER_OTLP_ENDPOINT",
  APP_BUILD_REVISION: "APP_BUILD_REVISION",
  APP_SERVICE_VERSION: "APP_SERVICE_VERSION",
  DEPLOYMENT_ENV: "NODE_ENV",
  OBS_DEFAULT_DEPTH: "OBS_DEFAULT_DEPTH",
  OBS_DEBUG_DEPTH: "OBS_DEBUG_DEPTH",
  OBS_PII_HMAC_KEY: "OBS_PII_HMAC_KEY",
  OBS_RELAY_TIMEOUT_MS: "OBS_RELAY_TIMEOUT_MS",
  OBS_MAX_RELAY_BYTES: "OBS_MAX_RELAY_BYTES",
  BACKEND_URL: "BACKEND_URL",
  NEXT_PUBLIC_SERVICE_NAME: "NEXT_PUBLIC_OTEL_SERVICE_NAME",
  NEXT_PUBLIC_BUILD_REVISION: "NEXT_PUBLIC_APP_BUILD_REVISION",
  NEXT_PUBLIC_SERVICE_VERSION: "NEXT_PUBLIC_APP_SERVICE_VERSION",
  NEXT_PUBLIC_OBS_DEBUG_DEPTH: "NEXT_PUBLIC_OBS_DEBUG_DEPTH",
} as const;

export const HEADERS = {
  TRACEPARENT: "traceparent",
  TRACESTATE: "tracestate",
  X_TRACE_ID: "x-trace-id",
  X_SPAN_ID: "x-span-id",
  X_REQUEST_ID: "x-request-id",
  X_CORRELATION_ID: "x-correlation-id",
} as const;

export const HEADER_CANONICAL_NAMES = {
  TRACEPARENT: "traceparent",
  TRACESTATE: "tracestate",
  X_TRACE_ID: "X-Trace-Id",
  X_SPAN_ID: "X-Span-Id",
  X_REQUEST_ID: "X-Request-Id",
  X_CORRELATION_ID: "X-Correlation-Id",
} as const;

/**
 * Contract-sourced same-origin relay paths for browser telemetry export.
 */
export const DEFAULT_TRACE_RELAY_PATH = "/telemetry/v1/traces";
export const DEFAULT_LOG_RELAY_PATH = "/telemetry/v1/logs";

/**
 * Contract-sourced attribute names following OpenTelemetry Semantic Conventions.
 */
export const ATTRS = {
  CODE_FUNCTION_NAME: "code.function.name",
  CODE_FILE_PATH: "code.file.path",
  CODE_LINE_NUMBER: "code.line.number",
  ERROR_TYPE: "error.type",
  ERROR_MESSAGE: "error.message",
  APP_ERROR_ORIGIN_SPAN_ID: "app.error.origin_span_id",
  APP_ERROR_FINGERPRINT: "app.error.fingerprint",
  APP_ERROR_RECOVERY_KIND: "app.recovery.kind",
  APP_FEATURE: "app.feature",
  APP_ROLE: "app.role",
  APP_BUILD_REVISION: "app.build.revision",
  APP_BACKEND_TRACE_ID: "app.backend.trace_id",
  APP_BACKEND_SPAN_ID: "app.backend.span_id",
  APP_TENANT_ID: "app.tenant_id",
  APP_STATUS_CODE: "app.status_code",
  APP_ERROR_CLASS: "app.error_class",
  HTTP_REQUEST_METHOD: "http.request.method",
  HTTP_RESPONSE_STATUS_CODE: "http.response.status_code",
  HTTP_ROUTE: "http.route",
  URL_PATH: "url.path",
  SERVER_ADDRESS: "server.address",
  SERVICE_NAME: "service.name",
  SERVICE_VERSION: "service.version",
  DEPLOYMENT_ENVIRONMENT: "deployment.environment.name",
  EXCEPTION_TYPE: "exception.type",
  EXCEPTION_MESSAGE: "exception.message",
  EXCEPTION_STACKTRACE: "exception.stacktrace",
  SNAPSHOT_TRUNCATED: "snapshot.truncated",
} as const;

/**
 * Safe headers allowed in telemetry attributes/logs (OB-80).
 * All other headers (authorization, cookie, set-cookie, x-api-key, etc.) are dropped.
 */
export const ALLOWED_HEADERS: ReadonlySet<string> = new Set([
  "accept",
  "accept-encoding",
  "accept-language",
  "content-length",
  "content-type",
  "traceparent",
  "tracestate",
  "user-agent",
  "x-correlation-id",
  "x-request-id",
  "x-span-id",
  "x-trace-id",
  "x-forwarded-proto",
]);

/**
 * Contract-sourced service identity and operational defaults (OB-05, OB-73, OB-80).
 */
export const DEFAULTS = {
  SERVER_SERVICE_NAME: "developer-portal",
  BROWSER_SERVICE_NAME: "developer-portal-web",
  SERVICE_VERSION: "0.1.0",
  BUILD_REVISION: "unknown",
  ENVIRONMENT: "development",
  /** OB-05: default debug depth is D3 when unconfigured. */
  DEBUG_DEPTH: "D3" as DebugDepth,
  /** Relay upstream request timeout in milliseconds (absorbs collector/port-forward spikes). */
  RELAY_TIMEOUT_MS: 10000,
  /** Max accepted browser OTLP relay body size (256 KiB). */
  MAX_RELAY_BYTES: 262144,
  /** Bounded browser export queue capacity (OB-73). */
  MAX_QUEUE_SIZE: 128,
  /** Max spans or log records per OTLP/HTTP export batch. */
  MAX_BATCH_SIZE: 32,
  /** Periodic flush interval in milliseconds for browser batch queues. */
  FLUSH_INTERVAL_MS: 1000,
  /** Matches Go `maxSnapshotValueLen = 256` in `instrument/snapshot.go`. */
  MAX_SNAPSHOT_VALUE_LEN: 256,
  /** Max redacted attribute string length. */
  MAX_ATTR_VALUE_LEN: 1024,
  /** Max attributes retained per span/log record. */
  MAX_ATTR_COUNT: 64,
  /** Max events retained per browser span. */
  MAX_EVENT_COUNT: 64,
} as const;

export const REPO_MODULE_PREFIX = "internal-developer-platform/";

function readEnv(key: string): string | undefined {
  if (typeof process === "undefined" || !process.env) {
    return undefined;
  }
  const value = process.env[key];
  return typeof value === "string" && value.trim().length > 0 ? value.trim() : undefined;
}

function parsePositiveInt(raw: string | undefined, fallback: number): number {
  if (!raw) {
    return fallback;
  }
  const parsed = Number.parseInt(raw, 10);
  return Number.isFinite(parsed) && parsed > 0 ? parsed : fallback;
}

function parseDepthEnv(raw: string | undefined, fallback: DebugDepth): DebugDepth {
  if (raw === "D0" || raw === "D1" || raw === "D2" || raw === "D3") {
    return raw;
  }
  return fallback;
}

export function loadTelemetryConfig(
  overrides: Partial<TelemetryConfig> = {},
  isBrowser = false,
): TelemetryConfig {
  const defaultService = isBrowser
    ? readEnv(ENV_KEYS.NEXT_PUBLIC_SERVICE_NAME) ?? DEFAULTS.BROWSER_SERVICE_NAME
    : readEnv(ENV_KEYS.OTEL_SERVICE_NAME) ?? DEFAULTS.SERVER_SERVICE_NAME;

  const serviceVersion = isBrowser
    ? readEnv(ENV_KEYS.NEXT_PUBLIC_SERVICE_VERSION) ?? DEFAULTS.SERVICE_VERSION
    : readEnv(ENV_KEYS.APP_SERVICE_VERSION) ?? DEFAULTS.SERVICE_VERSION;

  const buildRevision = isBrowser
    ? readEnv(ENV_KEYS.NEXT_PUBLIC_BUILD_REVISION) ?? DEFAULTS.BUILD_REVISION
    : readEnv(ENV_KEYS.APP_BUILD_REVISION) ?? DEFAULTS.BUILD_REVISION;

  const depthRaw = isBrowser
    ? readEnv(ENV_KEYS.NEXT_PUBLIC_OBS_DEBUG_DEPTH) ?? readEnv(ENV_KEYS.OBS_DEFAULT_DEPTH) ?? readEnv(ENV_KEYS.OBS_DEBUG_DEPTH)
    : readEnv(ENV_KEYS.OBS_DEFAULT_DEPTH) ?? readEnv(ENV_KEYS.OBS_DEBUG_DEPTH);

  const base: TelemetryConfig = {
    serviceName: defaultService,
    serviceVersion,
    buildRevision,
    environment: readEnv(ENV_KEYS.DEPLOYMENT_ENV) ?? DEFAULTS.ENVIRONMENT,
    defaultDepth: parseDepthEnv(depthRaw, DEFAULTS.DEBUG_DEPTH),
    otlpEndpoint: isBrowser ? "" : (readEnv(ENV_KEYS.OTEL_EXPORTER_OTLP_ENDPOINT) ?? ""),
    traceRelayPath: DEFAULT_TRACE_RELAY_PATH,
    logRelayPath: DEFAULT_LOG_RELAY_PATH,
    relayTimeoutMs: parsePositiveInt(readEnv(ENV_KEYS.OBS_RELAY_TIMEOUT_MS), DEFAULTS.RELAY_TIMEOUT_MS),
    maxRelayBytes: parsePositiveInt(readEnv(ENV_KEYS.OBS_MAX_RELAY_BYTES), DEFAULTS.MAX_RELAY_BYTES),
    maxQueueSize: DEFAULTS.MAX_QUEUE_SIZE,
    maxBatchSize: DEFAULTS.MAX_BATCH_SIZE,
    flushIntervalMs: DEFAULTS.FLUSH_INTERVAL_MS,
    maxSnapshotValueLen: DEFAULTS.MAX_SNAPSHOT_VALUE_LEN,
    maxAttrValueLen: DEFAULTS.MAX_ATTR_VALUE_LEN,
    maxAttrCount: DEFAULTS.MAX_ATTR_COUNT,
    maxEventCount: DEFAULTS.MAX_EVENT_COUNT,
  };

  return { ...base, ...overrides };
}
